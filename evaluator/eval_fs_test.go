package evaluator

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCoreFSExportsAndPrivacy(t *testing.T) {
	WithIsolatedModules(func() {
		mod, err := LoadModule("core/fs")
		require.NoError(t, err)
		assert.Contains(t, mod.Exports, "read_file")
		assert.Contains(t, mod.Exports, "exists?")
		assert.NotContains(t, mod.Exports, "__fs_read_file")
		assert.NotContains(t, mod.Exports, "__fs_exists")
		assert.Len(t, mod.Exports, 2)
	})
}

func TestCoreFSReadAndExists(t *testing.T) {
	tmpDir := t.TempDir()
	samplePath := filepath.Join(tmpDir, "hello.txt")
	require.NoError(t, os.WriteFile(samplePath, []byte("hello from fs\n"), 0o644))
	missingPath := filepath.Join(tmpDir, "missing.txt")

	code := `import core [Err]
import core/fs [read_file exists?]
let ok_exists (exists? "` + samplePath + `")
let no_exists (exists? "` + missingPath + `")
let content
    match (read_file "` + samplePath + `")
        (Err e)
            e
        (Ok s)
            s
let missing_err
    match (read_file "` + missingPath + `")
        (Err _)
            true
        (Ok _)
            false
[ok_exists no_exists (content.trim) missing_err]
`
	WithIsolatedModules(func() {
		p := parser.NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)

		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		val, err := Eval(p.Program, env, nil)
		require.NoError(t, err)
		assert.Equal(t, `[ true false hello from fs true ]`, val.String())
	})
}
