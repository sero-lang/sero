package evaluator

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEvalScriptFreezesTopLevelAndModules(t *testing.T) {
	WithIsolatedModules(func() {
		env := setupTestEnv(t)
		code := `
import core/http [Headers]

def base 10

anno pure_add [Int] Int
defn pure_add [x]
    x.+ base

anno local_def_add [Int] Int
defn local_def_add [x]
    def y (x.+ base)
    y.+ 1

[ (pure_add 5) (local_def_add 5) ((Headers.empty).empty?) ]
`
		p := parser.NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)

		res, err := EvalScript(p.Program, env)
		require.NoError(t, err)
		assert.Equal(t, "[ 15 16 true ]", res.String())
		assert.True(t, env.IsFrozen(), "script top-level env should be frozen before trailing non-declaration expression")

		// Check BodyImmutableEnv flags on compiled functions.
		pureVal, ok := env.GetLocal("pure_add")
		require.True(t, ok)
		pureFn, ok := pureVal.(*ast.Fn)
		require.True(t, ok)
		assert.True(t, pureFn.BodyImmutableEnv)

		localDefVal, ok := env.GetLocal("local_def_add")
		require.True(t, ok)
		localDefFn, ok := localDefVal.(*ast.Fn)
		require.True(t, ok)
		assert.False(t, localDefFn.BodyImmutableEnv)
	})
}

func TestEvalScriptDoesNotFreezeWhenTrailingFormMutatesEnv(t *testing.T) {
	env := setupTestEnv(t)
	code := `
def x 1
def y (x.+ 2)
`
	p := parser.NewParser(code)
	p.Parse()
	require.Empty(t, p.Errors)

	res, err := EvalScript(p.Program, env)
	require.NoError(t, err)
	assert.Equal(t, "3", res.String())
	assert.False(t, env.IsFrozen(), "trailing def mutates env so top-level frame must stay unfrozen during its evaluation")
}

func TestLoadedModuleEnvIsFrozen(t *testing.T) {
	WithIsolatedModules(func() {
		mod, err := LoadModule("core/http")
		require.NoError(t, err)

		// Any function exported from core/http closes over its frozen modEnv.
		foundFn := false
		for _, exp := range mod.Exports {
			if fn, ok := exp.(*ast.Fn); ok && fn.Env != nil {
				foundFn = true
				assert.True(t, fn.Env.IsFrozen(), "module env captured by %s must be frozen", fn.Name)
			}
		}
		assert.True(t, foundFn, "expected at least one exported *ast.Fn in core/http")
	})
}
