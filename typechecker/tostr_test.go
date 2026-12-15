package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func checkToStrCode(t *testing.T, code string) (ast.TypeAsserter, error) {
	t.Helper()
	return checkGenericsCode(t, code)
}

func TestBuiltinToStrStaticTypesAndSelectors(t *testing.T) {
	t.Run("first-class static types of ToStr.to_str, Type.to_str, and bound value.to_str", func(t *testing.T) {
		cases := []struct {
			name string
			code string
			want string
		}{
			{name: "protocol function ToStr.to_str", code: `ToStr.to_str`, want: "(ProtocolFn ToStr.to_str)"},
			{name: "Int.to_str", code: `Int.to_str`, want: "(Fn [Int] Str)"},
			{name: "Str.to_str", code: `Str.to_str`, want: "(Fn [Str] Str)"},
			{name: "Bool.to_str", code: `Bool.to_str`, want: "(Fn [Bool] Str)"},
			{name: "Nil.to_str", code: `def f Nil.to_str`, want: "(Fn [] Str)"},
			{name: "Symbol.to_str", code: `Symbol.to_str`, want: "(Fn [Symbol] Str)"},
			{name: "Keyword.to_str", code: `Keyword.to_str`, want: "(Fn [Keyword] Str)"},
			{name: "List.to_str", code: `List.to_str`, want: "(Fn [(List a)] Str where (ToStr a))"},
			{name: "Vec.to_str", code: `Vec.to_str`, want: "(Fn [(Vec a)] Str where (ToStr a))"},
			{name: "Struct.to_str", code: `Struct.to_str`, want: "(Fn [Struct] Str)"},
			{name: "Expr.to_str", code: `Expr.to_str`, want: "(Fn [Expr] Str)"},
			{name: "Option.to_str", code: `Option.to_str`, want: "(Fn [(Option a)] Str where (ToStr a))"},
			{name: "Result.to_str", code: `Result.to_str`, want: "(Fn [(Result t e)] Str where (ToStr t) (ToStr e))"},
			{name: "bound 1.to_str", code: `def f 1.to_str`, want: "(Fn [] Str)"},
			{name: "bound str.to_str", code: `def f "hi".to_str`, want: "(Fn [] Str)"},
			{name: "bound list.to_str", code: `def f (list 1 2).to_str`, want: "(Fn [] Str)"},
			{name: "bound vec.to_str", code: `def f [1 2].to_str`, want: "(Fn [] Str)"},
			{name: "bound struct.to_str", code: `def f {:x 1 :y "a"}.to_str`, want: "(Fn [] Str)"},
			{name: "call 1.to_str", code: `1.to_str`, want: "Str"},
			{name: "call empty list to_str", code: `('().to_str)`, want: "Str"},
			{name: "call empty vec to_str", code: `([].to_str)`, want: "Str"},
			{name: "call None to_str", code: `(None.to_str)`, want: "Str"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got, err := checkToStrCode(t, tc.code)
				require.NoError(t, err)
				assert.Equal(t, tc.want, ast.TypeName(got))
			})
		}
	})

	t.Run("built-ins, containers, unions, recursive unions, Expr, generics, and existential ToStr", func(t *testing.T) {
		code := `
alias Tree [a]
    Union a (List (Tree a))

anno check_expr [Expr] Str
defn check_expr [e]
    e.to_str

anno check_struct [Struct] Str
defn check_struct [s]
    s.to_str

anno check_tree [(Tree Int)] Str
defn check_tree [t]
    t.to_str

anno check_union [(Union Int Str Bool)] Str
defn check_union [u]
    u.to_str

anno render [a] Str
    where (ToStr a)
defn render [x]
    x.to_str

anno render_existential [ToStr] Str
defn render_existential [x]
    x.to_str

anno map_show [(Vec Int)] (Vec Str)
defn map_show [xs]
    xs.map ToStr.to_str

def r1 (render 42)
def r2 (render (list 1 2))
def r3 (render [true false])
def r4 (render {:a 1 :b "hi"})
def r5 (render (Some "ok"))
def r6 (render (Ok 1))
def r7 (render_existential 99)
def r8 (map_show [1 2 3])
r1
`
		got, err := checkToStrCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(got))
	})

	t.Run("nominal types opt in explicitly via impl ToStr", func(t *testing.T) {
		code := `
struct User {:name Str :age Int}
impl ToStr User
    defn to_str [u]
        u :name

struct Box [a] {:val a}
impl ToStr (Box a)
    where (ToStr a)
    defn to_str [b]
        (b :val).to_str

def u (User {:name "alice" :age 30})
def s1 (u.to_str)
def s2 ((Box {:val u}).to_str)
def s3 ({:user u :n 1}.to_str)
def s4 ((list u).to_str)
def s5 ((Some u).to_str)
s1
`
		got, err := checkToStrCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(got))
	})
}

func TestBuiltinToStrRejectsInvalidTypesStatically(t *testing.T) {
	cases := []struct {
		name    string
		code    string
		wantSub string
	}{
		{
			name:    "nominal struct without ToStr impl",
			code:    "struct Secret {:v Int}\n(Secret {:v 1}).to_str",
			wantSub: "Secret",
		},
		{
			name:    "nominal wrapper without ToStr impl",
			code:    "type Opaque Int\n(Opaque 1).to_str",
			wantSub: "Opaque",
		},
		{
			name:    "enum without ToStr impl",
			code:    "enum Color\n    Red\nRed.to_str",
			wantSub: "Color",
		},
		{
			name:    "List of non-ToStr nominal type",
			code:    "struct Secret {:v Int}\n(list (Secret {:v 1})).to_str",
			wantSub: "ToStr",
		},
		{
			name:    "Vec of non-ToStr nominal type",
			code:    "struct Secret {:v Int}\n[(Secret {:v 1})].to_str",
			wantSub: "ToStr",
		},
		{
			name:    "unnamed Struct with non-ToStr field",
			code:    "struct Secret {:v Int}\n{:s (Secret {:v 1})}.to_str",
			wantSub: "ToStr",
		},
		{
			name:    "function value does not implement ToStr",
			code:    "anno f [Int] Int\ndefn f [x]\n    x\n(f.to_str)",
			wantSub: "to_str",
		},
		{
			name:    "generic without where (ToStr a) cannot call .to_str",
			code:    "anno bad [a] Str\ndefn bad [x]\n    x.to_str",
			wantSub: "to_str",
		},
		{
			name:    "passing non-ToStr to existential ToStr parameter",
			code:    "struct Secret {:v Int}\nanno show_any [ToStr] Str\ndefn show_any [x]\n    x.to_str\nshow_any (Secret {:v 1})",
			wantSub: "expected ToStr, got Secret",
		},
		{
			name:    "impl ToStr with wrong return type rejected",
			code:    "struct User {:id Int}\nimpl ToStr User\n    defn to_str [u]\n        u :id",
			wantSub: "return type mismatch: expected Str, got Int",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := checkToStrCode(t, tc.code)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantSub)
		})
	}
}
