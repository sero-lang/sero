package typechecker

import (
	"fmt"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func checkWithLoader(t *testing.T, code string, loader ModuleLoader) (ast.TypeAsserter, error) {
	t.Helper()
	p := parser.NewParser(code)
	p.Parse()
	require.Empty(t, p.Errors, "parse errors: %v", p.Errors)
	_, typ, err := New(loader).Check(p.Program, newTestTypeEnv())
	return typ, err
}

func makeStubModule(name, key string, exports map[string]ast.Node) *ast.Module {
	m := ast.NewModule(name)
	m.ModuleKey = key
	for k, v := range exports {
		m.Exports[k] = v
	}
	return m
}

func TestImportDefaultBindingsCollisionsAndRelativePaths(t *testing.T) {
	osMod := makeStubModule("core/os", "core/os", map[string]ast.Node{
		"cwd": &ast.String{Value: "/tmp", Type: ast.AStrType},
	})
	coreParserMod := makeStubModule("core/parser", "core/parser", map[string]ast.Node{
		"ver": &ast.Number{Value: 1, Type: ast.AIntType},
	})
	webParserMod := makeStubModule("web/parser", "pkg:web@v0.1.0/parser", map[string]ast.Node{
		"ver": &ast.Number{Value: 2, Type: ast.AIntType},
	})
	utilsMod := makeStubModule("./utils", "pkg:app@local/utils", map[string]ast.Node{
		"answer": &ast.Number{Value: 42, Type: ast.AIntType},
	})

	loader := func(name string) (*ast.Module, error) {
		switch name {
		case "core/os":
			return osMod, nil
		case "core/parser":
			return coreParserMod, nil
		case "web/parser":
			return webParserMod, nil
		case "./utils", "utils":
			return utilsMod, nil
		default:
			return nil, fmt.Errorf("unknown module %s", name)
		}
	}

	t.Run("unaliased multi-segment import binds final path segment", func(t *testing.T) {
		got, err := checkWithLoader(t, "import core/os\nos/cwd\n", loader)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(got))
	})

	t.Run("quoted relative import binds final segment by default", func(t *testing.T) {
		got, err := checkWithLoader(t, "import \"./utils\"\nutils/answer\n", loader)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(got))
	})

	t.Run("re-importing the exact same canonical module under the same short name is idempotent", func(t *testing.T) {
		got, err := checkWithLoader(t, "import \"./utils\"\nimport utils\nutils/answer\n", loader)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(got))
	})

	t.Run("binding two different modules to the same short name errors and suggests alias", func(t *testing.T) {
		_, err := checkWithLoader(t, "import core/parser\nimport web/parser\n", loader)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "module binding 'parser' already refers to module 'core/parser'")
		assert.Contains(t, err.Error(), "explicit alias")

		// Adding an explicit alias resolves the collision cleanly.
		got, err := checkWithLoader(t, "import core/parser\nimport web/parser wp\nparser/ver.+ wp/ver\n", loader)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(got))
	})

	t.Run("binding module over an existing non-module local binding errors", func(t *testing.T) {
		_, err := checkWithLoader(t, "def os 1\nimport core/os\n", loader)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already defined in this scope")
	})

	t.Run("rejects malformed quoted import paths", func(t *testing.T) {
		badCases := []struct {
			code    string
			wantErr string
		}{
			{`import "utils"`, "must be relative"},
			{`import "/abs/path"`, "must be relative"},
			{`import "./"`, "must end with a module directory name"},
			{`import ".."`, "must be relative"},
			{`import "../"`, "must end with a module directory name"},
			{`import core [123]`, "selective import entry must be a symbol"},
		}
		for _, tc := range badCases {
			_, err := checkWithLoader(t, tc.code, loader)
			require.Error(t, err, "expected error for: %s", tc.code)
			assert.Contains(t, err.Error(), tc.wantErr)
		}
	})
}
