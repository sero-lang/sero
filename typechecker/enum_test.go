package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnumTypeChecking(t *testing.T) {
	t.Run("concrete 0/1/N payload enum and exhaustive match", func(t *testing.T) {
		code := `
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

area (Rect 3 4)
`
		got, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, ast.AIntType, got)
	})

	t.Run("generic enum wildcard inference and if-branch merging", func(t *testing.T) {
		code := `
enum Opt [a]
    Vacant
    Full a

enum Either [e t]
    Left e
    Right t

def e Vacant
def m (if true Vacant (Full 42))
def r (if true (Left "err") (Right 10))

anno unwrap_opt [(Opt Int) Int] Int
defn unwrap_opt [x d]
    match x
        Vacant
            d
        (Full v)
            v

anno from_either [(Either Str Int)] Int
defn from_either [res]
    match res
        (Left _)
            0
        (Right n)
            n

((unwrap_opt e 1).+ (unwrap_opt m 2)).+ (from_either r)
`
		got, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, ast.AIntType, got)
	})

	t.Run("recursive generic enum", func(t *testing.T) {
		code := `
enum Tree [a]
    Leaf
    Node (Tree a) a (Tree a)

anno sum_tree [(Tree Int)] Int
defn sum_tree [t]
    match t
        Leaf
            0
        (Node l v r)
            ((sum_tree l).+ v).+ (sum_tree r)

sum_tree (Node Leaf 5 (Node Leaf 7 Leaf))
`
		got, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, ast.AIntType, got)
	})

	t.Run("inherent impl on concrete and generic enum including wildcard receiver", func(t *testing.T) {
		code := `
enum Opt [a]
    Vacant
    Full a

impl (Opt a)
    anno unwrap_or [(Opt a) a] a
    defn unwrap_or [o fallback]
        match o
            Vacant
                fallback
            (Full v)
                v

def a (Vacant.unwrap_or 42)
def b ((Full 10).unwrap_or 0)
a.+ b
`
		got, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, ast.AIntType, got)
	})

	t.Run("rejects unwrap on enum", func(t *testing.T) {
		code := `
enum Color
    Red
    Blue

unwrap Red
`
		_, err := checkCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unwrap cannot be used on enum Color")
	})

	t.Run("rejects qualified Enum.Variant, duplicate variant in same module, and variant colliding with enum name", func(t *testing.T) {
		_, err := checkCode(t, "enum Color\n    Red\n    Blue\nColor.Red\n")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "type Color has no function 'Red'")

		_, err = checkCode(t, "enum A\n    Same\nenum B\n    Same\n")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "redefinition of 'Same'")

		_, err = checkCode(t, "enum Box\n    Box Int\n")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "variant name 'Box' conflicts with enum name")
	})

	t.Run("rejects direct enum constructor call", func(t *testing.T) {
		code := `
enum Color
    Red
    Blue

Color 1
`
		_, err := checkCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "enum Color cannot be called directly")
	})

	t.Run("struct with enum field requires explicit field initialization", func(t *testing.T) {
		code := `
enum Color
    Red
    Blue

struct Theme {
    :name Str
    :primary Color
}

Theme {:name "dark"}
`
		_, err := checkCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing required field :primary")
	})

	t.Run("exhaustiveness checks for enum, Bool, and Union", func(t *testing.T) {
		cases := []struct {
			name    string
			code    string
			wantErr string
		}{
			{
				name: "missing enum variant",
				code: `
enum Color
    Red
    Green
    Blue

match Red
    Red
        1
    Green
        2
`,
				wantErr: "non-exhaustive match on Color: missing Blue",
			},
			{
				name: "refutable payload subpattern does not exhaust variant",
				code: `
enum Opt [a]
    Vacant
    Full a

def x (Full 1)
match x
    Vacant
        0
    (Full 1)
        1
`,
				wantErr: "non-exhaustive match on (Opt Int): missing Full",
			},
			{
				name: "non-exhaustive Bool match missing false",
				code: `
match true
    true
        1
`,
				wantErr: "non-exhaustive match on Bool: missing false",
			},
			{
				name: "non-exhaustive Union match missing Str",
				code: `
alias Val (Union Int Str)
anno f [Val] Int
defn f [v]
    match v
        (Int n)
            n
`,
				wantErr: "non-exhaustive match on (Union Int Str): missing Str",
			},
			{
				name: "wrong variant payload arity",
				code: `
enum Shape
    Rect Int Int

match (Rect 1 2)
    (Rect w)
        w
`,
				wantErr: "enum variant Shape.Rect expects 2 payload pattern(s), got 1",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := checkCode(t, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
			})
		}
	})
}
