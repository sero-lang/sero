package evaluator

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadMissingModuleReturnsError(t *testing.T) {
	env := ast.NewEnvironment()
	mustLoadBuiltins(t, env)
	p := parser.NewParser(`import does_not_exist_module_xyz`)
	p.Parse()
	require.Empty(t, p.Errors)
	_, err := Eval(p.Program, env, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot load module")
}
