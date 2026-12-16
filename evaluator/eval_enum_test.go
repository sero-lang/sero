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
import core [derive]

derive [ToStr]
    enum Shape
        Point
        Circle Int
        Rect Int Int

anno area [Shape] Int
defn area [s]
    match s
        Point
            0
        (Circle r)
            r.+ r
        (Rect w h)
            w.+ h

list (Point.to_str) ((Circle 5).to_str) ((Rect 3 4).to_str) (area Point) (area (Circle 5)) (area (Rect 3 4))
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, `( Point (Circle 5) (Rect 3 4) 0 10 7 )`, val.String())
	})

	t.Run("first-class unqualified enum constructors", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
enum Opt [a]
    Nothing
    Just a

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
    Vacant
    Full a

impl (Opt a)
    anno unwrap_or [(Opt a) a] a
    defn unwrap_or [o d]
        match o
            Vacant
                d
            (Full v)
                v

protocol Show [a]
    anno show [a] Str

impl Show Int
    defn show [n]
        n.to_str

impl Show (Opt a)
    where (Show a)
    defn show [o]
        match o
            Vacant
                "Vacant"
            (Full v)
                "".join ["Full(" (v.show) ")"]

def a (Vacant.unwrap_or 5)
def b ((Full 12).unwrap_or 0)
def s ((Full 12).show)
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
        Vacant
        Full a

list (Point.= Point) (Point.= (Circle 1)) ((Rect 2 3).= (Rect 2 3)) ((Rect 2 3).= (Rect 2 4)) (Vacant.= Vacant) (Vacant.= (Full 1)) ((Full 42).= (Full 42)) ((Full 42).= (Full 99))
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, `( true false true false true false true false )`, val.String())
	})
}
