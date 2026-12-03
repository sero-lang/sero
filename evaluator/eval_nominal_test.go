package evaluator

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNominalStructTypeAliasAndAnyRuntime(t *testing.T) {
	t.Run("generic struct Box construction, field get/set, and match binding", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
struct Box [t] {
    :value t
}

anno unbox [(Box a)] a
defn unbox [b]
    b :value

let b1 (Box {:value 41})
let b1_updated (b1 :value (+ (b1 :value) 1))
let b2 ((Box Int) {})

anno inspect_box [(Maybe (Box Int))] Int
defn inspect_box [m]
    match m
        Nil
            0
        (Box b)
            b :value

+ (unbox b1) (unbox b1_updated) (unbox b2) (inspect_box b1_updated) (inspect_box nil)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "125", val.String())
	})

	t.Run("recursive generic struct Node with Maybe next", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
struct Node [a] {
    :val a
    :next (Maybe (Node a))
}

anno sum_nodes [(Maybe (Node Int))] Int
defn sum_nodes [n]
    match n
        Nil
            0
        (Node node)
            + (node :val) (sum_nodes (node :next))

let n3 (Node {:val 30})
let n2 (Node {:val 10 :next n3})
let n1 (Node {:val 2 :next n2})
sum_nodes n1
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "42", val.String())
	})

	t.Run("nested nominal wrappers preserve every layer without mutating inner values", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
struct User {:name Str :age Int}
type MyInt Int
type YourInt Int

impl Eq MyInt
    msg = [a b]
        (unwrap a).= (unwrap b)

anno as_result_ok [Int] (Result Int Int)
defn as_result_ok [n]
    n

anno as_result_err [Int] (Result Int Int)
defn as_result_err [n]
    Err n

let raw {:name "alice"}
let u (User raw)
let err_user (Err u)
let err_myint (Err (MyInt 7))

let eq1 (= (MyInt 1) (MyInt 1))
let eq2 (= (MyInt 1) (MyInt 2))
let eq3 (= (as_result_ok 1) (as_result_err 1))
let eq4 (= (Err 1) (Err 1))

let name
    match err_user
        (Err usr)
            usr :name
let num
    match err_myint
        (Err m)
            unwrap m

concat name ":" (str (u :age)) ":" (str num) ":" (str eq1) ":" (str eq2) ":" (str eq3) ":" (str eq4)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "alice:0:7:true:false:false:true", val.String())

		// Verify raw unnamed struct was never mutated by (User raw)
		rawVal, ok := env.Get("raw")
		require.True(t, ok)
		rawStruct, ok := rawVal.(*ast.Struct)
		require.True(t, ok)
		_, hasAge := rawStruct.Entries[":age"]
		assert.False(t, hasAge, "constructing nominal User must not mutate raw unnamed struct")

		// Cross-type nominal equality and unimplemented nominal equality are rejected statically.
		_, err = evalTestCode(t, setupTestEnv(t), nil, "type MyInt Int\ntype YourInt Int\n= (MyInt 1) (YourInt 1)\n")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected MyInt, got YourInt")

		_, err = evalTestCode(t, setupTestEnv(t), nil, "type Secret Int\n= (Secret 1) (Secret 1)\n")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not satisfy constraint (Eq Secret)")
	})

	t.Run("Result Str Str disambiguates success Str and Err Str in both match orders and accumulates errors in and_then", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
anno map_ok [(Fn [a] b) (Result e a)] (Result e b)
defn map_ok [f r]
    match r
        (Err e)
            Err e
        v
            f v

anno and_then [(Fn [a] (Result e2 b)) (Result e1 a)] (Result (Union e1 e2) b)
defn and_then [f r]
    match r
        (Err e)
            Err e
        v
            f v

anno shout [Str] Str
defn shout [s]
    concat s "!"

anno check [Bool] (Result Str Str)
defn check [flag]
    if flag "yay" (Err "nay")

anno render [(Result Str Str)] Str
defn render [r]
    match r
        (Err e)
            concat "ERR:" e
        s
            concat "OK:" s

anno render_str_first [(Result Str Str)] Str
defn render_str_first [r]
    match r
        (Str s)
            concat "OK:" s
        (Err e)
            concat "ERR:" e

struct IoErr {:path Str}
struct ParseErr {:line Int}

anno step1 [Bool] (Result IoErr Str)
defn step1 [ok]
    if ok "42" (Err (IoErr {:path "a.txt"}))

anno step2 [Str] (Result ParseErr Int)
defn step2 [s]
    if (= s "42") 42 (Err (ParseErr {:line 9}))

anno show_chain [(Result (Union IoErr ParseErr) Int)] Str
defn show_chain [r]
    match r
        (Err e)
            match e
                (IoErr ie)
                    concat "IO:" (ie :path)
                (ParseErr pe)
                    concat "PARSE:" (str (pe :line))
        n
            concat "NUM:" (str n)

concat (render (map_ok shout (check true))) " | " (render (map_ok shout (check false))) " | " (render_str_first (check true)) " | " (render_str_first (check false)) " | " (show_chain (and_then step2 (step1 true))) " | " (show_chain (and_then step2 (step1 false)))
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "OK:yay! | ERR:nay | OK:yay | ERR:nay | NUM:42 | IO:a.txt", val.String())
	})

	t.Run("Result with an unnamed struct narrows cleanly in match", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
anno get_cfg [Bool] (Result Str {:host Str :port Int})
defn get_cfg [ok]
    if ok {:host "localhost" :port 8080} (Err "offline")

match (get_cfg true)
    (Err msg)
        msg
    cfg
        concat (cfg :host) ":" (str (cfg :port))
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "localhost:8080", val.String())
	})

	t.Run("recursive parameterized alias Tree [a] at runtime", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
alias Tree [a]
    Union a (List (Tree a))

anno sum_list [(List (Tree Int))] Int
defn sum_list [xs]
    match (car xs)
        Nil
            0
        head
            + (sum_tree head) (sum_list (cdr xs))

anno sum_tree [(Tree Int)] Int
defn sum_tree [t]
    match t
        (Int n)
            n
        (List xs)
            sum_list xs

sum_tree (list 1 (list 2 3) (list 4 (list 5)))
`
		// Wait: sum_list references sum_tree before sum_tree is declared; define mutually/single-fn below:
		_ = code
		singleFn := `
alias Tree [a]
    Union a (List (Tree a))

anno sum_tree [(Tree Int)] Int
defn sum_tree [t]
    match t
        (Int n)
            n
        (List xs)
            match (car xs)
                Nil
                    0
                head
                    + (sum_tree head) (sum_tree (cdr xs))

sum_tree (list 1 (list 2 3) (list 4 (list 5)))
`
		val, err := evalTestCode(t, env, nil, singleFn)
		require.NoError(t, err)
		assert.Equal(t, "15", val.String())
	})

	t.Run("inferred generic nominal values persist type across separate Eval calls", func(t *testing.T) {
		env := setupTestEnv(t)
		_, err := evalTestCode(t, env, nil, `
struct Box [t] {:value t}
let b (Box {:value 41})
let err_val (Err "hi")
`)
		require.NoError(t, err)

		val, err := evalTestCode(t, env, nil, `concat (unwrap err_val) ":" (str (+ (b :value) 1))`)
		require.NoError(t, err)
		assert.Equal(t, "hi:42", val.String())
	})
}
