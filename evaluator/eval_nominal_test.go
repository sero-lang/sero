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

anno inspect_box [(Option (Box Int))] Int
defn inspect_box [m]
    match m
        None
            0
        (Some (Box b))
            b :value

+ (unbox b1) (unbox b1_updated) (unbox b2) (inspect_box (Some b1_updated)) (inspect_box None)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "125", val.String())
	})

	t.Run("recursive generic struct Node with Option next", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
struct Node [a] {
    :val a
    :next (Option (Node a))
}

anno sum_nodes [(Option (Node Int))] Int
defn sum_nodes [n]
    match n
        None
            0
        (Some (Node node))
            + (node :val) (sum_nodes (node :next))

let n3 (Node {:val 30 :next None})
let n2 (Node {:val 10 :next (Some n3)})
let n1 (Node {:val 2 :next (Some n2)})
sum_nodes (Some n1)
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
    Ok n

anno as_result_err [Int] (Result Int Int)
defn as_result_err [n]
    Error n

let raw {:name "alice"}
let u (User raw)
let err_user (Error u)
let err_myint (Error (MyInt 7))

let eq1 (= (MyInt 1) (MyInt 1))
let eq2 (= (MyInt 1) (MyInt 2))
let eq3 (= (as_result_ok 1) (as_result_err 1))
let eq4 (= (Error 1) (Error 1))

let name
    match err_user
        (Error usr)
            usr :name
        (Ok _)
            ""
let num
    match err_myint
        (Error m)
            unwrap m
        (Ok _)
            0

concat name ":" ((u :age).to_str) ":" (num.to_str) ":" (eq1.to_str) ":" (eq2.to_str) ":" (eq3.to_str) ":" (eq4.to_str)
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

	t.Run("Result Str Str disambiguates Ok Str and Error Str in both match orders and accumulates errors in and_then", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
anno map_ok [(Fn [a] b) (Result a e)] (Result b e)
defn map_ok [f r]
    match r
        (Error e)
            Error e
        (Ok v)
            Ok (f v)

anno and_then [(Fn [a] (Result b e2)) (Result a e1)] (Result b (Union e1 e2))
defn and_then [f r]
    match r
        (Error e)
            Error e
        (Ok v)
            f v

anno shout [Str] Str
defn shout [s]
    concat s "!"

anno check [Bool] (Result Str Str)
defn check [flag]
    if flag (Ok "yay") (Error "nay")

anno render [(Result Str Str)] Str
defn render [r]
    match r
        (Error e)
            concat "ERR:" e
        (Ok s)
            concat "OK:" s

anno render_ok_first [(Result Str Str)] Str
defn render_ok_first [r]
    match r
        (Ok s)
            concat "OK:" s
        (Error e)
            concat "ERR:" e

struct IoErr {:path Str}
struct ParseErr {:line Int}

anno step1 [Bool] (Result Str IoErr)
defn step1 [ok]
    if ok (Ok "42") (Error (IoErr {:path "a.txt"}))

anno step2 [Str] (Result Int ParseErr)
defn step2 [s]
    if (= s "42") (Ok 42) (Error (ParseErr {:line 9}))

anno show_chain [(Result Int (Union IoErr ParseErr))] Str
defn show_chain [r]
    match r
        (Error e)
            match e
                (IoErr ie)
                    concat "IO:" (ie :path)
                (ParseErr pe)
                    concat "PARSE:" ((pe :line).to_str)
        (Ok n)
            concat "NUM:" (n.to_str)

concat (render (map_ok shout (check true))) " | " (render (map_ok shout (check false))) " | " (render_ok_first (check true)) " | " (render_ok_first (check false)) " | " (show_chain (and_then step2 (step1 true))) " | " (show_chain (and_then step2 (step1 false)))
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "OK:yay! | ERR:nay | OK:yay | ERR:nay | NUM:42 | IO:a.txt", val.String())
	})

	t.Run("Result with an unnamed struct narrows cleanly in match", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
anno get_cfg [Bool] (Result {:host Str :port Int} Str)
defn get_cfg [ok]
    if ok (Ok {:host "localhost" :port 8080}) (Error "offline")

match (get_cfg true)
    (Error msg)
        msg
    (Ok cfg)
        concat (cfg :host) ":" ((cfg :port).to_str)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "localhost:8080", val.String())
	})

	t.Run("recursive parameterized alias Tree [a] at runtime", func(t *testing.T) {
		env := setupTestEnv(t)
		singleFn := `
alias Tree [a]
    Union a (List (Tree a))

anno sum_tree [(Tree Int)] Int
defn sum_tree [t]
    match t
        (Int n)
            n
        (List xs)
            match (xs.first)
                None
                    0
                (Some head)
                    + (sum_tree head) (sum_tree (xs.rest))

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
type Tag [t] t
let b (Box {:value 41})
let tag_val (Tag "hi")
`)
		require.NoError(t, err)

		val, err := evalTestCode(t, env, nil, `concat (unwrap tag_val) ":" ((+ (b :value) 1).to_str)`)
		require.NoError(t, err)
		assert.Equal(t, "hi:42", val.String())
	})
}
