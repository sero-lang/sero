package evaluator

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func evalMatchListCode(t *testing.T, code string) ast.Node {
	t.Helper()
	env := ast.NewEnvironment()
	mustLoadBuiltins(t, env)
	p := parser.NewParser(code)
	p.Parse()
	require.Empty(t, p.Errors)
	val, err := Eval(p.Program, env, nil)
	require.NoError(t, err)
	return val
}

func TestEvalMatchList(t *testing.T) {
	t.Run("empty, exact, and trailing spread patterns", func(t *testing.T) {
		code := `
anno classify [(List Int)] Str
defn classify [xs]
    match xs
        (list)
            "empty"
        (list x)
            "one:".concat (x.to_str)
        (list x y)
            "".join ["two:" (x.to_str) "," (y.to_str)]
        (list x y ..rest)
            "".join ["many:" (x.to_str) "," (y.to_str) ":" (rest.to_str)]

[ (classify '())
, (classify (list 7))
, (classify (list 1 2))
, (classify (list 1 2 3 4))
]
`
		val := evalMatchListCode(t, code)
		assert.Equal(t, `[ empty one:7 two:1,2 many:1,2:( 3 4 ) ]`, val.String())
	})

	t.Run("empty list quoted aliases and empty tail slice", func(t *testing.T) {
		code := `
anno is_empty_q [(List Int)] Bool
defn is_empty_q [xs]
    match xs
        '()
            true
        (list _ .._)
            false

anno is_empty_long [(List Int)] Bool
defn is_empty_long [xs]
    match xs
        (quote ())
            true
        (list _ .._)
            false

anno tail_of [(List Int)] (List Int)
defn tail_of [xs]
    match xs
        (list)
            '()
        (list _ ..t)
            t

anno copy_all [(List Int)] (List Int)
defn copy_all [xs]
    match xs
        (list ..all)
            all

[ (is_empty_q '())
, (is_empty_q (list 1))
, (is_empty_long '())
, (tail_of (list 9))
, (tail_of (list 9 10 11))
, (copy_all (list 4 5))
]
`
		val := evalMatchListCode(t, code)
		assert.Equal(t, `[ true false true ( ) ( 10 11 ) ( 4 5 ) ]`, val.String())
	})

	t.Run("recursive sum, map, zip_sum, and recursive Tree alias", func(t *testing.T) {
		code := `
anno sum [(List Int)] Int
defn sum [xs]
    match xs
        (list)
            0
        (list h ..t)
            h.+ (sum t)

anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match xs
        (list)
            '()
        (list h ..t)
            (map f t).conj (f h)

anno zip_sum [(List Int) (List Int)] (List Int)
defn zip_sum [xs ys]
    match [xs ys]
        [(list x ..rx) (list y ..ry)]
            (zip_sum rx ry).conj (x.+ y)
        _
            '()

alias Tree [a] (Union a (List (Tree a)))

anno sum_tree [(Tree Int)] Int
defn sum_tree [t]
    match t
        (Int n)
            n
        (list)
            0
        (list head ..rest)
            (sum_tree head).+ (sum_tree rest)

def doubled (map (fn [n] (n.+ n)) (list 1 2 3))
def zipped (zip_sum (list 10 20 30) (list 1 2))
def tree_total (sum_tree (list 1 (list 2 3) (list 4 (list 5))))
[ (sum doubled) zipped tree_total ]
`
		val := evalMatchListCode(t, code)
		assert.Equal(t, `[ 12 ( 11 22 ) 15 ]`, val.String())
	})

	t.Run("List and Vec stay strictly distinct on Expr", func(t *testing.T) {
		code := `
anno tag [Expr] Str
defn tag [e]
    match e
        [a b]
            "".join ["vec:" (a.to_str) "," (b.to_str)]
        (list a b)
            "".join ["list:" (a.to_str) "," (b.to_str)]
        []
            "empty-vec"
        (list)
            "empty-list"
        _
            "other"

[ (tag [1 2]) (tag '(1 2)) (tag []) (tag '()) ]
`
		val := evalMatchListCode(t, code)
		assert.Equal(t, `[ vec:1,2 list:1,2 empty-vec empty-list ]`, val.String())
	})

	t.Run("first element can be type pattern, enum variant, struct, vec, or nested list", func(t *testing.T) {
		code := `
struct User {:name Str}

anno first_opt [(List (Option Int))] Str
defn first_opt [xs]
    match xs
        (list)
            "empty"
        (list None .._)
            "none"
        (list (Some v) .._)
            "some:".concat (v.to_str)
        _
            "unreachable"

anno head_kind [Expr] Str
defn head_kind [e]
    match e
        (list (Keyword kw) .._)
            "kw:".concat (kw.to_str)
        (list (list '. m) ..args)
            ":".join ["dot" (m.to_str) (args.to_str)]
        (list [k v] .._)
            "".join ["pair:" (k.to_str) "=" (v.to_str)]
        _
            "other"

anno first_user [(List User)] Str
defn first_user [us]
    match us
        (list {:name n} .._)
            n
        (list)
            "none"

[ (first_opt (list None (Some 1)))
, (first_opt (list (Some 42)))
, (head_kind '(:port 8080))
, (head_kind '((. push) 1 2))
, (head_kind '([:a 1] [:b 2]))
, (first_user (list (User {:name "ada"})))
]
`
		val := evalMatchListCode(t, code)
		assert.Equal(t, `[ none some:42 kw::port dot:push:( 1 2 ) pair::a=1 ada ]`, val.String())
	})

	t.Run("quoted symbols and spread literals inside defmacro", func(t *testing.T) {
		code := `
defmacro mini_dispatch [..form]
    match form
        (list 'add a b)
            list (list '. a '+) b
        (list (quote sub) a b)
            list (list '. a '-) b
        (list '~ '.. xs)
            xs
        (list (list '. msg))
            msg.to_str
        (list)
            0
        _
            999

[ (mini_dispatch add 3 4)
, (mini_dispatch sub 10 3)
, (mini_dispatch ~..42)
, (mini_dispatch .greet)
, (mini_dispatch)
]
`
		val := evalMatchListCode(t, code)
		assert.Equal(t, `[ 7 7 42 greet 0 ]`, val.String())
	})

	t.Run("whole-list (List xs) pattern keeps original meaning", func(t *testing.T) {
		code := `
anno check [(Union Int (List Int))] Str
defn check [v]
    match v
        (Int n)
            "int:".concat (n.to_str)
        (List xs)
            "list:".concat (xs.to_str)

[ (check 5) (check (list 1 2 3)) ]
`
		val := evalMatchListCode(t, code)
		assert.Equal(t, `[ int:5 list:( 1 2 3 ) ]`, val.String())
	})

	t.Run("union narrowing after exhaustive list patterns", func(t *testing.T) {
		code := `
anno score [(Union Int (List Int))] Int
defn score [x]
    match x
        (list)
            0
        (list h .._)
            h
        n
            n.+ 100

[ (score '()) (score (list 7 8)) (score 5) ]
`
		val := evalMatchListCode(t, code)
		assert.Equal(t, `[ 0 7 105 ]`, val.String())
	})

	t.Run("rejects non-exhaustive list match on Expr at compile time", func(t *testing.T) {
		code := `
anno only_pair [Expr] [Expr Expr]
defn only_pair [x]
    match x
        (list a b)
            [a b]

only_pair (list 1)
`
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		p := parser.NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)
		_, err := Eval(p.Program, env, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "non-exhaustive match on Expr")
	})

	t.Run("EvalExpanded still panics defensively when no list clause matches", func(t *testing.T) {
		code := `
anno only_pair [Expr] [Expr Expr]
defn only_pair [x]
    match x
        (list a b)
            [a b]

only_pair (list 1)
`
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		p := parser.NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)
		assert.Panics(t, func() {
			_, _ = EvalExpanded(p.Program, env, nil)
		})
	})
}
