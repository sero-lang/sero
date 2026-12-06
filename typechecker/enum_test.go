package typechecker

import (
	"testing"

	"github.com/sero-lang/lm/ast"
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
        Shape.Point
            0
        (Shape.Circle r)
            + r r
        (Shape.Rect w h)
            + w h

area (Shape.Rect 3 4)
`
		got, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, ast.AIntType, got)
	})

	t.Run("generic enum wildcard inference and if-branch merging", func(t *testing.T) {
		code := `
enum Opt [a]
    Empty
    Full a

enum Either [e t]
    Left e
    Right t

let e Opt.Empty
let m (if true Opt.Empty (Opt.Full 42))
let r (if true (Either.Left "err") (Either.Right 10))

anno unwrap_opt [(Opt Int) Int] Int
defn unwrap_opt [x d]
    match x
        Opt.Empty
            d
        (Opt.Full v)
            v

anno from_either [(Either Str Int)] Int
defn from_either [res]
    match res
        (Either.Left _)
            0
        (Either.Right n)
            n

+ (unwrap_opt e 1) (unwrap_opt m 2) (from_either r)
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
        Tree.Leaf
            0
        (Tree.Node l v r)
            + (sum_tree l) v (sum_tree r)

sum_tree (Tree.Node Tree.Leaf 5 (Tree.Node Tree.Leaf 7 Tree.Leaf))
`
		got, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, ast.AIntType, got)
	})

	t.Run("inherent impl on concrete and generic enum including wildcard receiver", func(t *testing.T) {
		code := `
enum Opt [a]
    Empty
    Full a

impl (Opt a)
    anno unwrap_or [(Opt a) a] a
    msg unwrap_or [o fallback]
        match o
            Opt.Empty
                fallback
            (Opt.Full v)
                v

let a (Opt.Empty.unwrap_or 42)
let b ((Opt.Full 10).unwrap_or 0)
+ a b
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

unwrap Color.Red
`
		_, err := checkCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unwrap cannot be used on enum Color")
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

match Color.Red
    Color.Red
        1
    Color.Green
        2
`,
				wantErr: "non-exhaustive match on Color: missing Color.Blue",
			},
			{
				name: "refutable payload subpattern does not exhaust variant",
				code: `
enum Opt [a]
    Empty
    Full a

let x (Opt.Full 1)
match x
    Opt.Empty
        0
    (Opt.Full 1)
        1
`,
				wantErr: "non-exhaustive match on (Opt Int): missing Opt.Full",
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

match (Shape.Rect 1 2)
    (Shape.Rect w)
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
