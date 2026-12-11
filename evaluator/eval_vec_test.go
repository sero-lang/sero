package evaluator

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVecCoreMessages(t *testing.T) {
	t.Run("count, nth, assoc, conj, and core Empty.empty? semantics and immutability", func(t *testing.T) {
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
let pushed (orig.conj 40)
let pushed2 (orig.conj 99)
let updated
    match (orig.assoc 1 200)
        None
            []
        (Some v)
            v
let oob_neg (orig.assoc neg_one 99)
let oob_hi (orig.assoc 10 99)

; Verify orig was never mutated by conj or assoc, and branching conjs do not alias
let immut (concat (orig.to_str) "|" (pushed.to_str) "|" (pushed2.to_str) "|" (updated.to_str) "|" (oob_neg.to_str) "|" (oob_hi.to_str))

; count, nth, empty? across empty and non-empty vectors
let empty_vec []
let checks (concat
    ((orig.count).to_str) ":"
    ((empty_vec.count).to_str) ":"
    ((orig.empty?).to_str) ":"
    ((empty_vec.empty?).to_str) ":"
    ((orig.nth 0).to_str) ":"
    ((orig.nth 2).to_str) ":"
    ((orig.nth neg_one).to_str) ":"
    ((orig.nth 3).to_str) ":"
    ((empty_vec.nth 0).to_str))

; Unbound, bound, pipeline, and bare 0-arg invocations
let conj_orig orig.conj
let count_orig orig.count
let empty_orig orig.empty?
let bare_count
    orig.count
let bare_bound_count
    count_orig
let bare_empty
    empty_vec.empty?
let bare_bound_empty
    empty_orig
let piped (-> [1 2] (Vec.conj 3) (Vec.conj 4) Vec.count)
let piped2 (-> [1 2] (Vec.conj 3) (Vec.empty?))

concat immut " || " checks " || " ((conj_orig 50).to_str) ":" (bare_count.to_str) ":" (bare_bound_count.to_str) ":" (bare_empty.to_str) ":" (bare_bound_empty.to_str) ":" (piped.to_str) ":" (piped2.to_str)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t,
			"[ 10 20 30 ]|[ 10 20 30 40 ]|[ 10 20 30 99 ]|[ 10 200 30 ]|None|None || 3:0:false:true:(Some 10):(Some 30):None:None:None || [ 10 20 30 50 ]:3:3:true:false:4:false",
			val.String())
	})

	t.Run("first, rest, last, peek, pop, concat, reverse, take, drop, subvec, to_list", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
let v [1 2 3 4]
let empty_v []
list
    v.first
    empty_v.first
    v.rest
    [9].rest
    empty_v.rest
    v.last
    empty_v.last
    v.peek
    empty_v.peek
    v.pop
    [9].pop
    empty_v.pop
    [1 2].concat [3 4]
    [].concat [1 2]
    v.reverse
    v.take 2
    v.take (1.neg)
    v.take 9
    v.drop 2
    v.drop (1.neg)
    v.drop 9
    v.subvec 1 3
    v.subvec 3 1
    v.subvec 0 9
    v.to_list
    empty_v.to_list
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t,
			"( (Some 1) None [ 2 3 4 ] [ ] [ ] (Some 4) None (Some 4) None (Some [ 1 2 3 ]) (Some [ ]) None [ 1 2 3 4 ] [ 1 2 ] [ 4 3 2 1 ] [ 1 2 ] [ ] [ 1 2 3 4 ] [ 3 4 ] [ 1 2 3 4 ] [ ] (Some [ 2 3 ]) None None ( 1 2 3 4 ) ( ) )",
			val.String())
	})

	t.Run("higher-order Vec.count, Empty.empty?, unbound aliases, and generic Empty usage", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match (xs.first)
        None
            '()
        (Some head)
            (map f (xs.rest)).conj (f head)

anno is_empty_any [a] Bool
    where (Empty a)
defn is_empty_any [x]
    x.empty?

struct Box {:items (Vec Int)}
impl Empty Box
    msg empty? [b]
        (b :items).empty?

alias Ints (Vec Int)

let counts (map Vec.count (list [1] [2 3] []))
let empties (map Empty.empty? (list [] [1]))
let vec_empties (map Vec.empty? (list [] [1]))
let b_empty (Box {:items []})
let b_full (Box {:items [1 2]})
let xs (Ints [5 6])
let xs2 (Ints.conj xs 7)

concat (counts.to_str) "|" (empties.to_str) "|" (vec_empties.to_str) "|" ((is_empty_any []).to_str) "|" ((is_empty_any [1]).to_str) "|" ((is_empty_any b_empty).to_str) "|" ((is_empty_any b_full).to_str) "|" ((Ints.count xs2).to_str) ":" (xs2.to_str)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( 1 2 0 )|( true false )|( true false )|true|false|true|false|3:[ 5 6 7 ]", val.String())
	})

	t.Run("bidirectional fn inside Vec.conj and Vec.assoc", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
anno id_int [Int] Int
defn id_int [x] x

alias FnVec (Vec (Fn [Int] Int))
let fs (FnVec [])
let fs2 (fs.conj (fn [x] (+ x 1)))
let fs3
    match (fs2.assoc 0 (fn [x] (+ x 10)))
        None
            fs2
        (Some v)
            v
let f1
    match (fs2.nth 0)
        None
            id_int
        (Some f)
            f
let f2
    match (fs3.nth 0)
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

	t.Run("HOFs: map, filter, reduce, and each", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
import core [->]
import core/conc [Chan]

protocol Printable [a]
    anno show [a] Str
impl Printable Int
    msg show [n]
        concat "#" (n.to_str)

anno inc [Int] Int
defn inc [x] (+ x 1)

anno even? [Int] Bool
defn even? [x]
    match (x.rem 2)
        (Some r)
            = r 0
        None
            false

let xs [1 2 3 4]
let mapped (xs.map (fn [x] (x.* 2)))
let mapped_str (xs.map Printable.show)
let mapped_bound (xs.map 10.+)
let mapped_some ([1 2].map Some)
let mapped_empty (Vec.map [] inc)
let filtered (xs.filter even?)
let filtered_empty (Vec.filter [] even?)
let sum (xs.reduce 0 +)
let sum_empty ([].reduce 42 +)
let built (xs.reduce [] (fn [acc x] (acc.conj (+ x 10))))
let last_opt (xs.reduce None (fn [_ x] (Some x)))
let piped
    -> [1 2 3 4 5]
        .filter (fn [x] (x.> 1))
        .map (fn [x] (x.* 10))
        .reduce 0 +

let ch ((Chan Int) 4)
anno send_one [Int] Nil
defn send_one [x]
    let _ (ch.send x)
    Nil
let each_res
    [10 20 30].each
        fn [x]
            let _ (ch.send x)
            Nil
let empty_each (Vec.each [] send_one)
let _ (ch.close)
let seen [(ch.recv) (ch.recv) (ch.recv) (ch.recv)]

list mapped mapped_str mapped_bound mapped_some mapped_empty filtered filtered_empty sum sum_empty built last_opt piped each_res empty_each seen xs
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t,
			`( [ 2 4 6 8 ] [ #1 #2 #3 #4 ] [ 11 12 13 14 ] [ (Some 1) (Some 2) ] [ ] [ 2 4 ] [ ] 10 42 [ 11 12 13 14 ] (Some 4) 140 Nil Nil [ (Some 10) (Some 20) (Some 30) None ] [ 1 2 3 4 ] )`,
			val.String())
	})

	t.Run("HOFs respect task cancellation inside core/conc scope", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
import core/conc [scope spawn sleep]

let res
    scope {:timeout_ms 25}
        let t
            spawn
                let _
                    [1 2 3 4 5 6 7 8 9 10].map
                        fn [x]
                            sleep 20
                            x
                Ok 1
        Ok (t.await)

match res
    (Error _)
        "cancelled"
    (Ok _)
        "completed"
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "cancelled", val.String())
	})
}
