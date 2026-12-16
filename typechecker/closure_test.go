package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClosuresAndAnonymousFnTypechecking(t *testing.T) {
	t.Run("bidirectional fn inference in defn return, curried fn, if, and match", func(t *testing.T) {
		code := `
anno make_adder [Int] (Fn [Int] Int)
defn make_adder [n]
    fn [x] (x.+ n)

anno make_adder3 [Int] (Fn [Int] (Fn [Int] Int))
defn make_adder3 [a]
    fn [b]
        fn [c] ((a.+ b).+ c)

anno pick_op [Bool] (Fn [Int] Int)
defn pick_op [inc_one]
    if inc_one
        fn [x] (x.+ 1)
        fn [x] (x.+ 2)

anno from_option [(Option Int)] (Fn [Int] Int)
defn from_option [m]
    match m
        None
            fn [x] x
        (Some n)
            fn [x] (x.+ n)

def f1 (make_adder 5)
def f2 ((make_adder3 1) 2)
def f3 (pick_op true)
def f4 (from_option (Some 10))
(((f1 1).+ (f2 3)).+ (f3 4)).+ (f4 5)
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
        None
            '()
        (Some head)
            cons (f head) (map f (cdr xs))

anno reduce [(Fn [b a] b) b (List a)] b
defn reduce [f acc xs]
    match (car xs)
        None
            acc
        (Some head)
            reduce f (f acc head) (cdr xs)

type IntList (List Int)
protocol Foldable [c a]
    anno fold [c b (Fn [b a] b)] b

impl Foldable IntList Int
    defn fold [xs acc f]
        def items (unwrap xs)
        match (car items)
            None
                acc
            (Some head)
                (IntList (cdr items)).fold (f acc head) f

def doubled (map (fn [x] (x.+ x)) (list 1 2 3))
def total (reduce (fn [acc x] (acc.+ x)) 0 doubled)
def folded ((IntList doubled).fold 0 (fn [acc x] (acc.+ x)))
total.+ folded
`
		typ, err := checkGenericsCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))
	})

	t.Run("0-arg fn, IIFE fn, and contextual variadic fn", func(t *testing.T) {
		code := `
anno make_add [] (Fn [Int Int] Int)
defn make_add []
    fn [x y] (x.+ y)

anno make_first_int [] (Fn [..Int] (Option Int))
defn make_first_int []
    fn [..xs] (car xs)

def add (make_add)
def answer (fn [] 42)
def first_int (make_first_int)
def iife ((fn [a b] (a.+ b)) 1 2)

def r1 (add 10 20)
def r2 (answer)
match (first_int 1 2 3)
    None
        (r1.+ r2).+ iife
    (Some n)
        ((r1.+ r2).+ iife).+ n
`
		typ, err := checkGenericsCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))
	})

	t.Run("rejects unannotated standalone fn, inline type annotation, arity mismatch, and wrong body types", func(t *testing.T) {
		_, err := checkGenericsCode(t, `def f (fn [x] (x.+ 1))`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot infer parameter type for 'x' in anonymous fn")

		wrongArity := `
anno apply_int [(Fn [Int] Int) Int] Int
defn apply_int [f x]
    f x
apply_int (fn [x y] (x.+ y)) 1
`
		_, err = checkGenericsCode(t, wrongArity)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "fn has 2 parameter(s)")

		inlineAnnotRejected := `
anno apply_int [(Fn [Int] Int) Int] Int
defn apply_int [f x]
    f x
apply_int (fn [(Str s)] 1) 1
`
		_, err = checkGenericsCode(t, inlineAnnotRejected)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot destructure nominal pattern Str against Int")

		badBodyInGeneric := `
anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match (car xs)
        None
            '()
        (Some head)
            cons (f head) (map f (cdr xs))

map (fn [x] ("!".concat x)) (list 1 2 3)
`
		_, err = checkGenericsCode(t, badBodyInGeneric)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected Str, got Int")
	})
}
