package typechecker

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClosuresAndAnonymousFnTypechecking(t *testing.T) {
	t.Run("bidirectional fn inference in defn return, curried fn, if, and match", func(t *testing.T) {
		code := `
anno make_adder [Int] (Fn [Int] Int)
defn make_adder [n]
    fn [x] (+ x n)

anno make_adder3 [Int] (Fn [Int] (Fn [Int] Int))
defn make_adder3 [a]
    fn [b]
        fn [c] (+ a b c)

anno pick_op [Bool] (Fn [Int] Int)
defn pick_op [inc_one]
    if inc_one
        fn [x] (+ x 1)
        fn [x] (+ x 2)

anno from_maybe [(Maybe Int)] (Fn [Int] Int)
defn from_maybe [m]
    match m
        Nil
            fn [x] x
        n
            fn [x] (+ x n)

let f1 (make_adder 5)
let f2 ((make_adder3 1) 2)
let f3 (pick_op true)
let f4 (from_maybe 10)
+ (f1 1) (f2 3) (f3 4) (f4 5)
`
		typ, err := checkGenericsCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))
	})

	t.Run("contextual fn deferred in Pass 2 of generic map, reduce, compose, and protocol fold", func(t *testing.T) {
		code := `
anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match (car xs)
        Nil
            '()
        head
            cons (f head) (map f (cdr xs))

anno reduce [(Fn [b a] b) b (List a)] b
defn reduce [f acc xs]
    match (car xs)
        Nil
            acc
        head
            reduce f (f acc head) (cdr xs)

type IntList (List Int)
protocol Foldable [c a]
    anno fold [(Fn [b a] b) b c] b

impl Foldable IntList Int
    defn fold [f acc xs]
        let items (unwrap xs)
        match (car items)
            Nil
                acc
            head
                fold f (f acc head) (IntList (cdr items))

let doubled (map (fn [x] (+ x x)) (list 1 2 3))
let total (reduce (fn [acc x] (+ acc x)) 0 doubled)
let folded (fold (fn [acc x] (+ acc x)) 0 (IntList doubled))
+ total folded
`
		typ, err := checkGenericsCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))
	})

	t.Run("explicitly typed standalone fn and 0-arg / variadic fn", func(t *testing.T) {
		code := `
let add (fn [(Int x) (Int y)] (+ x y))
let answer (fn [] 42)
let first_int (fn [..(Int xs)] (car xs))

let r1 (add 10 20)
let r2 (answer)
match (first_int 1 2 3)
    Nil
        + r1 r2
    n
        + r1 r2 n
`
		typ, err := checkGenericsCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))
	})

	t.Run("rejects unannotated standalone fn, arity mismatch, and wrong param/body types", func(t *testing.T) {
		_, err := checkGenericsCode(t, `let f (fn [x] (+ x 1))`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot infer parameter type for 'x' in anonymous fn")

		wrongArity := `
anno apply_int [(Fn [Int] Int) Int] Int
defn apply_int [f x]
    f x
apply_int (fn [x y] (+ x y)) 1
`
		_, err = checkGenericsCode(t, wrongArity)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "fn has 2 parameter(s)")

		wrongParamAnnot := `
anno apply_int [(Fn [Int] Int) Int] Int
defn apply_int [f x]
    f x
apply_int (fn [(Str s)] 1) 1
`
		_, err = checkGenericsCode(t, wrongParamAnnot)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "fn parameter 's': expected Int, got Str")

		badBodyInGeneric := `
anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match (car xs)
        Nil
            '()
        head
            cons (f head) (map f (cdr xs))

map (fn [x] (concat x "!")) (list 1 2 3)
`
		_, err = checkGenericsCode(t, badBodyInGeneric)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected Str, got Int")
	})
}
