package evaluator

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEvalContinuationAndDigitGrouping(t *testing.T) {
	t.Run("aligned Union continuation defines working union type", func(t *testing.T) {
		code := `type Atom
    Union Int
               , Str
               , Bool
               , Keyword
def a (Atom 1)
def b (Atom "hi")
def c (Atom true)
def d (Atom :ok)
[a b c d]`
		p := parser.NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)

		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		val, err := Eval(p.Program, env, nil)
		require.NoError(t, err)
		assert.Equal(t, "[ (Atom 1) (Atom hi) (Atom true) (Atom :ok) ]", val.String())
	})

	t.Run("aligned Union continuation rejects non-member type", func(t *testing.T) {
		code := `type Atom
    Union Int
               , Str
               , Bool
               , Keyword
Atom [1]`
		p := parser.NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)

		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		_, err := Eval(p.Program, env, nil)
		require.Error(t, err)
	})

	t.Run("multi-line arithmetic and string concat with comma continuation", func(t *testing.T) {
		code := `anno add3 [Int Int Int] Int
defn add3 [a b c]
    (a.+ b).+ c
add3 1,000
   , 2,500
   , 500`
		p := parser.NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)

		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		val, err := Eval(p.Program, env, nil)
		require.NoError(t, err)
		assert.Equal(t, "4000", val.String())
	})

	t.Run("digit grouping in arithmetic, vectors, and structs", func(t *testing.T) {
		cases := []struct {
			name string
			code string
			want string
		}{
			{"sum grouped ints", "1,000.+ 2,500", "3500"},
			{"vector digits glued by comma", "[1,2,3]", "[ 123 ]"},
			{"vector separated by comma-space", "[1, 2, 3]", "[ 1 2 3 ]"},
			{"vector of grouped ints", "[1,000, 2,000]", "[ 1000 2000 ]"},
			{"struct with grouped int and comma separator", "def s {:a 1,000, :b 2,000}\n(:a s).+ (:b s)", "3000"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				p := parser.NewParser(tc.code)
				p.Parse()
				require.Empty(t, p.Errors)

				env := ast.NewEnvironment()
				mustLoadBuiltins(t, env)

				val, err := Eval(p.Program, env, nil)
				require.NoError(t, err)
				assert.Equal(t, tc.want, val.String())
			})
		}
	})
}
