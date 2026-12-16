package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMatchListPatterns(t *testing.T) {
	t.Run("typed list head/tail, empty list alias, and longhand quote", func(t *testing.T) {
		code := `
anno sum [(List Int)] Int
defn sum [xs]
    match xs
        (list)
            0
        (list h ..t)
            h.+ (sum t)

anno sum_quoted_empty [(List Int)] Int
defn sum_quoted_empty [xs]
    match xs
        '()
            0
        (list h ..t)
            h.+ (sum_quoted_empty t)

anno sum_long_quote [(List Int)] Int
defn sum_long_quote [xs]
    match xs
        (quote ())
            0
        (list h ..t)
            h.+ (sum_long_quote t)

anno exact_plus_spread [(List Int)] Int
defn exact_plus_spread [xs]
    match xs
        (list)
            0
        (list a)
            a
        (list a b ..rest)
            (a.+ b).+ (sum rest)

anno spread_only [(List Int)] (List Int)
defn spread_only [xs]
    match xs
        (list ..all)
            all

anno empty_then_list_type [(List Int)] (List Int)
defn empty_then_list_type [xs]
    match xs
        (list)
            '()
        (List rest)
            rest

anno typed_int_elem [(List Int)] Int
defn typed_int_elem [xs]
    match xs
        (list)
            0
        (list (Int n) ..rest)
            n.+ (typed_int_elem rest)

((((sum (list 1 2)).+ (sum_quoted_empty (list 3))).+ (sum_long_quote (list 4))).+ (exact_plus_spread (list 5 6 7))).+ (typed_int_elem (list 8))
`
		typ, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))
	})

	t.Run("single-variant enum element counts as exhaustive", func(t *testing.T) {
		code := `
enum Wrapper [a]
    MkWrap a

anno sum_wrapped [(List (Wrapper Int))] Int
defn sum_wrapped [xs]
    match xs
        (list)
            0
        (list (MkWrap n) ..rest)
            n.+ (sum_wrapped rest)

sum_wrapped (list (MkWrap 1) (MkWrap 2))
`
		typ, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))
	})

	t.Run("quoted atom patterns and nested Expr list patterns", func(t *testing.T) {
		code := `
anno inspect_sym [Symbol] Int
defn inspect_sym [s]
    match s
        'else
            1
        '.
            2
        '~
            3
        (quote fn)
            4
        _
            0

anno inspect_expr [Expr] (List Expr)
defn inspect_expr [e]
    match e
        (list '~ '.. _ ..more)
            more
        (list (quote ..) ..more)
            more
        (list (list '. _) ..args)
            args
        (list (Keyword _) ..rest)
            rest
        (list ..xs)
            xs
        _
            '()

anno inspect_expr_spread [Expr] (List Expr)
defn inspect_expr_spread [x]
    match x
        (list '.. ..rest)
            rest
        (list 'foo ..rest)
            rest
        _
            '()

inspect_sym 'else
`
		typ, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))
	})

	t.Run("nested enum, struct, and vector sub-patterns in list", func(t *testing.T) {
		code := `
struct Item {:name Str :count Int}

anno first_opt [(List (Option Int))] Int
defn first_opt [xs]
    match xs
        (list None .._)
            0
        (list (Some n) .._)
            n
        _
            0

anno first_entry [(List [Keyword Int])] Int
defn first_entry [xs]
    match xs
        (list [:ok n] .._)
            n
        _
            0

anno first_item [(List Item)] Str
defn first_item [xs]
    match xs
        (list {:name n :count _} .._)
            n
        (list)
            ""

first_item (list (Item {:name "a" :count 1}))
`
		typ, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))
	})

	t.Run("matching literal empty list AEmptyListType", func(t *testing.T) {
		code := `
match '()
    (list)
        0
    (list _ ..rest)
        match rest
            (list)
                1
            (list _ .._)
                2
`
		typ, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))
	})

	t.Run("recursive Tree union is exhaustive without catch-all", func(t *testing.T) {
		code := `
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

sum_tree (list 1 (list 2 3))
`
		typ, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))
	})

	t.Run("union narrowing subtracts List once lengths are covered", func(t *testing.T) {
		code := `
anno describe [(Union Int (List Int))] Int
defn describe [x]
    match x
        (list)
            0
        (list h .._)
            h
        n
            n.+ 1

anno describe_spread [(Union Int (List Int))] Int
defn describe_spread [x]
    match x
        (list .._)
            0
        n
            n.+ 1

anno describe_multi_list [(Union (List Int) (List Str) Bool)] Int
defn describe_multi_list [x]
    match x
        (list)
            0
        (list _ .._)
            1
        b
            if b 2 3

((describe 10).+ (describe_spread 20)).+ (describe_multi_list true)
`
		typ, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))
	})

	t.Run("Option of List with (list ..xs) is exhaustive", func(t *testing.T) {
		code := `
anno unwrap_list [(Option (List Int))] (List Int)
defn unwrap_list [opt]
    match opt
        None
            '()
        (Some (list ..xs))
            xs

unwrap_list None
`
		typ, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "(List Int)", ast.TypeName(typ))
	})
}

func TestMatchListErrors(t *testing.T) {
	cases := []struct {
		name    string
		code    string
		wantErr string
	}{
		{
			name: "missing empty list on bare List",
			code: `
anno f [(List Int)] Int
defn f [xs]
    match xs
        (list h .._)
            h
`,
			wantErr: "non-exhaustive match on (List Int): missing (list)",
		},
		{
			name: "missing non-empty list on bare List",
			code: `
anno f [(List Int)] Int
defn f [xs]
    match xs
        (list)
            0
`,
			wantErr: "non-exhaustive match on (List Int): missing (list _ .._)",
		},
		{
			name: "missing length >= 2 on bare List",
			code: `
anno f [(List Int)] Int
defn f [xs]
    match xs
        (list)
            0
        (list a)
            a
`,
			wantErr: "non-exhaustive match on (List Int): missing (list _ _ .._)",
		},
		{
			name: "missing gap length 1 between 0 and >= 2",
			code: `
anno f [(List Int)] Int
defn f [xs]
    match xs
        (list)
            0
        (list a b .._)
            a.+ b
`,
			wantErr: "non-exhaustive match on (List Int): missing (list _)",
		},
		{
			name: "refutable literal element does not cover length",
			code: `
anno f [(List Int)] Int
defn f [xs]
    match xs
        (list 1)
            1
`,
			wantErr: "non-exhaustive match on (List Int): missing (list), (list _ .._)",
		},
		{
			name: "partial union element does not cover len >= 1",
			code: `
anno f [(List (Union Int Str))] Int
defn f [xs]
    match xs
        (list)
            0
        (list (Int n) .._)
            n
`,
			wantErr: "non-exhaustive match on (List (Union Int Str)): missing (list _ .._)",
		},
		{
			name: "partial enum element does not cover len >= 1",
			code: `
anno f [(List (Option Int))] Int
defn f [xs]
    match xs
        (list)
            0
        (list (Some n) .._)
            n
`,
			wantErr: "non-exhaustive match on (List (Option Int)): missing (list _ .._)",
		},
		{
			name: "split bool elements across clauses still require fallback",
			code: `
anno f [(List Bool)] Int
defn f [xs]
    match xs
        (list)
            0
        (list true .._)
            1
        (list false .._)
            2
`,
			wantErr: "non-exhaustive match on (List Bool): missing (list _ .._)",
		},
		{
			name: "spread-only list does not mark Expr exhaustive",
			code: `
anno f [Expr] Int
defn f [e]
    match e
        (list .._)
            1
`,
			wantErr: "non-exhaustive match on Expr",
		},
		{
			name: "union missing partial list reports missing list pattern",
			code: `
anno f [(Union Int (List Int))] Int
defn f [x]
    match x
        (Int n)
            n
        (list)
            0
`,
			wantErr: "non-exhaustive match on (Union Int (List Int)): missing (list _ .._)",
		},
		{
			name: "union with untouched list keeps type name in missing error",
			code: `
anno f [(Union Int (List Int))] Int
defn f [x]
    match x
        (Int n)
            n
`,
			wantErr: "non-exhaustive match on (Union Int (List Int)): missing (List Int)",
		},
		{
			name: "Option of List with partial (list h ..t) is non-exhaustive",
			code: `
anno f [(Option (List Int))] Int
defn f [opt]
    match opt
        None
            0
        (Some (list h .._))
            h
`,
			wantErr: "non-exhaustive match on (Option (List Int)): missing Some",
		},
		{
			name: "Option of Union with (list ..xs) is non-exhaustive",
			code: `
anno f [(Option (Union Int (List Int)))] Int
defn f [opt]
    match opt
        None
            0
        (Some (list .._))
            1
`,
			wantErr: "non-exhaustive match on (Option (Union Int (List Int))): missing Some",
		},
		{
			name: "list pattern cannot match Int",
			code: `
match 42
    (list a)
        a
    _
        0
`,
			wantErr: "list pattern cannot match type Int",
		},
		{
			name: "list pattern cannot match Vec",
			code: `
match [1 2]
    (list a b)
        a.+ b
    _
        0
`,
			wantErr: "list pattern cannot match type [Int Int]",
		},
		{
			name: "quoted empty list cannot match Vec",
			code: `
match [1 2]
    '()
        0
    _
        1
`,
			wantErr: "list pattern cannot match type [Int Int]",
		},
		{
			name: "quoted symbol cannot match Int",
			code: `
match 1
    'foo
        0
    _
        1
`,
			wantErr: "match literal of type Symbol cannot match target of type Int",
		},
		{
			name: "quoted spread cannot match Symbol",
			code: `
match 'foo
    '..
        0
    _
        1
`,
			wantErr: "match literal '..' cannot match target of type Symbol",
		},
		{
			name: "quoted non-empty list rejected with hint",
			code: `
match '(1 2)
    '(1 2)
        1
    _
        0
`,
			wantErr: "quoted list patterns are not supported; use (list ...)",
		},
		{
			name: "quoted int rejected",
			code: `
match 1
    '1
        1
    _
        0
`,
			wantErr: "unsupported quote pattern: expected a quoted symbol, '..', or '()",
		},
		{
			name: "empty quote form rejected",
			code: `
match 'a
    (quote)
        1
    _
        0
`,
			wantErr: "invalid quote pattern: expected a single quoted symbol, '..', or '()",
		},
		{
			name: "multi-arg quote form rejected",
			code: `
match 'a
    (quote a b)
        1
    _
        0
`,
			wantErr: "invalid quote pattern: expected a single quoted symbol, '..', or '()",
		},
		{
			name: "bare trailing spread rejected",
			code: `
match '(1 2)
    (list a ..)
        a
    _
        0
`,
			wantErr: "expected a binding name or '_' after '..'",
		},
		{
			name: "non-trailing spread rejected",
			code: `
match '(1 2 3)
    (list ..init last)
        last
    _
        0
`,
			wantErr: "spread pattern '..' must be the last element in list pattern",
		},
		{
			name: "multiple spreads rejected",
			code: `
match '(1 2 3)
    (list ..a ..b)
        0
    _
        1
`,
			wantErr: "spread pattern '..' must be the last element in list pattern",
		},
		{
			name: "capitalized spread target rejected",
			code: `
match '(1 2)
    (list ..Int)
        0
    _
        1
`,
			wantErr: "spread pattern '..' requires a lowercase binding name or '_'",
		},
		{
			name: "module-qualified spread target rejected",
			code: `
match '(1 2)
    (list ..m/xs)
        0
    _
        1
`,
			wantErr: "spread pattern '..' requires a lowercase binding name or '_'",
		},
		{
			name: "nested list pattern after spread rejected",
			code: `
match '(1 2)
    (list ..(list a))
        0
    _
        1
`,
			wantErr: "spread pattern '..' requires a lowercase binding name or '_'",
		},
		{
			name: "duplicate binding in list elements",
			code: `
match (list 1 2)
    (list x x)
        x
    _
        0
`,
			wantErr: "duplicate binding 'x' in pattern",
		},
		{
			name: "duplicate binding between element and spread",
			code: `
match (list 1 2)
    (list x ..x)
        x
    _
        0
`,
			wantErr: "duplicate binding 'x' in pattern",
		},
		{
			name: "list pattern rejected in def",
			code: `
def (list h ..t) (list 1 2)
h
`,
			wantErr: "cannot destructure dynamic List in def/let; use match to handle length safely",
		},
		{
			name: "list pattern rejected in defn parameter",
			code: `
anno f [(List Int)] Int
defn f [(list h .._)]
    h
`,
			wantErr: "cannot destructure dynamic List in def/let; use match to handle length safely",
		},
		{
			name: "quote pattern rejected in def",
			code: `
def 'foo 'foo
1
`,
			wantErr: "cannot use refutable pattern",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := checkCode(t, tc.code)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}
