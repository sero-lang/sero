package evaluator

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVecCoreMessages(t *testing.T) {
	t.Run("len, get, set, push, and core Empty.empty? semantics and immutability", func(t *testing.T) {
		env := setupTestEnv(t)
		coreMod, err := LoadModule("core")
		require.NoError(t, err)
		for _, name := range []string{"->", "->>"} {
			if exp, ok := coreMod.Exports[name]; ok {
				env.Set(name, exp)
			}
		}

		env.Set("neg_one", &ast.Number{Value: -1, Type: ast.AIntType})

		code := `
let orig [10 20 30]
let pushed (orig.push 40)
let pushed2 (orig.push 99)
let updated
    match (orig.set 1 200)
        None
            []
        (Some v)
            v
let oob_neg (orig.set neg_one 99)
let oob_hi (orig.set 10 99)

; Verify orig was never mutated by push or set, and branching pushes do not alias
let immut (concat (str orig) "|" (str pushed) "|" (str pushed2) "|" (str updated) "|" (str oob_neg) "|" (str oob_hi))

; len, get, empty? across empty and non-empty vectors
let empty_vec []
let checks (concat
    (str (orig.len)) ":"
    (str (empty_vec.len)) ":"
    (str (orig.empty?)) ":"
    (str (empty_vec.empty?)) ":"
    (str (orig.get 0)) ":"
    (str (orig.get 2)) ":"
    (str (orig.get neg_one)) ":"
    (str (orig.get 3)) ":"
    (str (empty_vec.get 0)))

; Unbound, bound, pipeline, and bare 0-arg invocations
let push_orig orig.push
let len_orig orig.len
let empty_orig orig.empty?
let bare_len
    orig.len
let bare_bound_len
    len_orig
let bare_empty
    empty_vec.empty?
let bare_bound_empty
    empty_orig
let piped (-> [1 2] (Vec.push 3) (Vec.push 4) Vec.len)
let piped2 (-> [1 2] (Vec.push 3) (Vec.empty?))

concat immut " || " checks " || " (str (push_orig 50)) ":" (str bare_len) ":" (str bare_bound_len) ":" (str bare_empty) ":" (str bare_bound_empty) ":" (str piped) ":" (str piped2)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t,
			"[ 10 20 30 ]|[ 10 20 30 40 ]|[ 10 20 30 99 ]|[ 10 200 30 ]|None|None || 3:0:false:true:(Some 10):(Some 30):None:None:None || [ 10 20 30 50 ]:3:3:true:false:4:false",
			val.String())
	})

	t.Run("higher-order Vec.len, Empty.empty?, unbound aliases, and generic Empty usage", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match (car xs)
        None
            '()
        (Some head)
            cons (f head) (map f (cdr xs))

anno is_empty_any [a] Bool
    where (Empty a)
defn is_empty_any [x]
    x.empty?

struct Box {:items (Vec Int)}
impl Empty Box
    msg empty? [b]
        (b :items).empty?

alias Ints (Vec Int)

let lens (map Vec.len (list [1] [2 3] []))
let empties (map Empty.empty? (list [] [1]))
let vec_empties (map Vec.empty? (list [] [1]))
let b_empty (Box {:items []})
let b_full (Box {:items [1 2]})
let xs (Ints [5 6])
let xs2 (Ints.push xs 7)

concat (str lens) "|" (str empties) "|" (str vec_empties) "|" (str (is_empty_any [])) "|" (str (is_empty_any [1])) "|" (str (is_empty_any b_empty)) "|" (str (is_empty_any b_full)) "|" (str (Ints.len xs2)) ":" (str xs2)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( 1 2 0 )|( true false )|( true false )|true|false|true|false|3:[ 5 6 7 ]", val.String())
	})

	t.Run("bidirectional fn inside Vec.push and Vec.set", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
anno id_int [Int] Int
defn id_int [x] x

alias FnVec (Vec (Fn [Int] Int))
let fs (FnVec [])
let fs2 (fs.push (fn [x] (+ x 1)))
let fs3
    match (fs2.set 0 (fn [x] (+ x 10)))
        None
            fs2
        (Some v)
            v
let f1
    match (fs2.get 0)
        None
            id_int
        (Some f)
            f
let f2
    match (fs3.get 0)
        None
            id_int
        (Some f)
            f
+ (f1 5) (f2 5)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "21", val.String())
	})

	t.Run("core Empty protocol stays isolated across test environments", func(t *testing.T) {
		// Previous subtest added `impl Empty Box`; a fresh test env must not retain `Box` on core's Empty.
		coreMod, err := LoadModule("core")
		require.NoError(t, err)
		emptyProto := coreMod.Exports["Empty"].(*ast.Protocol)
		assert.False(t, emptyProto.ExactTypes["Nominal:Box"], "test impl Empty Box must not leak into core module")
	})
}
