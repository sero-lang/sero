package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAtomTypechecking(t *testing.T) {
	t.Run("atom, deref, reset, swap, and bidirectional fn inference", func(t *testing.T) {
		got, err := checkConcCode(t, `
struct State {:counter (Atom Int)}

anno bump [(Atom Int)] Int
defn bump [a]
    a.swap (fn [n] (n.+ 1))

def a (atom 10)
def s (State {:counter a})
def v1 (a.deref)
def _ (a.reset 20)
def v2 (bump (s :counter))
[v1 v2]
`)
		require.NoError(t, err)
		assert.Equal(t, "[Int Int]", ast.TypeName(got))
	})

	t.Run("Atom is invariant in its element type", func(t *testing.T) {
		unionIntStr := &ast.Union{Variants: []ast.TypeAsserter{ast.AIntType, ast.AStrType}}
		assert.True(t, ast.IsAssignableTo(ast.AtomOf(ast.AIntType), ast.AtomOf(ast.AIntType)))
		assert.False(t, ast.IsAssignableTo(ast.AtomOf(ast.AIntType), ast.AtomOf(unionIntStr)))
		assert.False(t, ast.IsAssignableTo(ast.AtomOf(unionIntStr), ast.AtomOf(ast.AIntType)))
	})

	t.Run("rejects bare Atom, wrong arity, missing struct field init, and wrong reset/swap types", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			code    string
			wantErr string
		}{
			{"bare Atom", "anno f [Atom] Nil", "generic type Atom expects 1 type argument"},
			{"Atom 2 args", "anno f [(Atom Int Str)] Nil", "Atom type requires 1 type argument"},
			{
				"missing struct field",
				"struct Holder {:state (Atom Int)}\nHolder {}",
				"missing required field :state (type (Atom Int) has no default value)",
			},
			{
				"reset wrong type",
				"def a (atom 1)\na.reset \"oops\"",
				"Atom.reset: argument 2: expected Int, got Str",
			},
			{
				"swap callback returns wrong type",
				"def a (atom 1)\na.swap (fn [n] (n.to_str))",
				"Atom.swap: argument 2: expected Int, got Str",
			},
			{
				"Atom does not implement Eq",
				"def a (atom 1)\ndef b (atom 1)\nEq.= a b",
				"does not satisfy constraint (Eq (Atom Int))",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, err := checkConcCode(t, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
			})
		}
	})
}
