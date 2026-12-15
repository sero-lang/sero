package evaluator

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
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

func TestLoadModuleSkipsTestFiles(t *testing.T) {
	tmpRoot := t.TempDir()
	modName := "_tmp_skip_test_files_mod"
	modDir := filepath.Join(tmpRoot, modName)
	require.NoError(t, os.MkdirAll(modDir, 0o755))

	require.NoError(t, os.WriteFile(filepath.Join(modDir, "lib.sr"), []byte("def answer 42\n"), 0o644))
	// Intentional syntax/unbound error in *_test.sr must be ignored by LoadModule.
	require.NoError(t, os.WriteFile(filepath.Join(modDir, "lib_test.sr"), []byte("undeclared_boom\n"), 0o644))

	WithIsolatedModules(func() {
		WithProcessContext(ProcessContext{ScriptDir: tmpRoot}, func() {
			mod, err := LoadModule(modName)
			require.NoError(t, err)
			val, ok := mod.Exports["answer"]
			require.True(t, ok)
			assert.Equal(t, "42", val.String())
		})
	})
}

func TestWithIsolatedModulesRestoresRegistryAndIsolatesProtocols(t *testing.T) {
	coreBefore, err := LoadModule("core")
	require.NoError(t, err)

	WithIsolatedModules(func() {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
import core [Empty]

struct IsoBox {:n Int}
impl Empty IsoBox
    defn empty? [b]
        = (b :n) 0

(IsoBox {:n 0}).empty?
`
		val, evalErr := evalTestCode(t, env, nil, code)
		require.NoError(t, evalErr)
		assert.Equal(t, "true", val.String())
	})

	coreAfter, err := LoadModule("core")
	require.NoError(t, err)
	assert.Same(t, coreBefore, coreAfter)

	emptyProto := coreAfter.Exports["Empty"].(*ast.Protocol)
	assert.False(t, emptyProto.ExactTypes["Nominal:IsoBox"], "isolated test impl must not leak into cached core module")
}
