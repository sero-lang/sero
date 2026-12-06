package evaluator

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnumEval(t *testing.T) {
	t.Run("0/1/N payload variants, pattern matching, and printing", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
enum Shape
    Point
    Circle Int
    Rect Int Int

anno area [Shape] Int
defn area [s]
    match s
        Shape.Point
            0
        (Shape.Circle r)
            + r r
        (Shape.Rect w h)
            + w h

list (str Shape.Point) (str (Shape.Circle 5)) (str (Shape.Rect 3 4)) (area Shape.Point) (area (Shape.Circle 5)) (area (Shape.Rect 3 4))
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, `( Point (Circle 5) (Rect 3 4) 0 10 7 )`, val.String())
	})

	t.Run("bare variant aliases and first-class constructors", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
enum Opt [a]
    Nothing
    Just a

let Nothing Opt.Nothing
let Just Opt.Just

anno unwrap_or [(Opt a) a] a
defn unwrap_or [o fallback]
    match o
        Nothing
            fallback
        (Just v)
            v

anno apply_wrap [(Fn [Int] (Opt Int)) Int] (Opt Int)
defn apply_wrap [f n]
    f n

list (unwrap_or Nothing 99) (unwrap_or (Just 42) 0) (unwrap_or (apply_wrap Just 7) 0)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, `( 99 42 7 )`, val.String())
	})

	t.Run("inherent and protocol impls on enums", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
enum Opt [a]
    Empty
    Full a

impl (Opt a)
    anno unwrap_or [(Opt a) a] a
    msg unwrap_or [o d]
        match o
            Opt.Empty
                d
            (Opt.Full v)
                v

protocol Show [a]
    anno show [a] Str

impl Show Int
    msg show [n]
        str n

impl Show (Opt a)
    where (Show a)
    msg show [o]
        match o
            Opt.Empty
                "Empty"
            (Opt.Full v)
                concat "Full(" (v.show) ")"

let a (Opt.Empty.unwrap_or 5)
let b ((Opt.Full 12).unwrap_or 0)
let s ((Opt.Full 12).show)
list a b s
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, `( 5 12 Full(12) )`, val.String())
	})

	t.Run("derive [Eq] works on concrete and generic enums", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
import core [derive]

derive [Eq]
    enum Shape
        Point
        Circle Int
        Rect Int Int

derive [Eq]
    enum Opt [a]
        Empty
        Full a

list (= Shape.Point Shape.Point) (= Shape.Point (Shape.Circle 1)) (= (Shape.Rect 2 3) (Shape.Rect 2 3)) (= (Shape.Rect 2 3) (Shape.Rect 2 4)) (= Opt.Empty Opt.Empty) (= Opt.Empty (Opt.Full 1)) (= (Opt.Full 42) (Opt.Full 42)) (= (Opt.Full 42) (Opt.Full 99))
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, `( true false true false true false true false )`, val.String())
	})
}
