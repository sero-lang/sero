package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writePkgFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func TestRunCLIPackageMainAndDevDepsIsolation(t *testing.T) {
	ws := t.TempDir()

	// Local runtime dep and dev-only dep.
	writePkgFile(t, filepath.Join(ws, "greeter", "pkg.xdn"), "name \"greeter\"\nuri \"https://github.com/org/greeter\"\n")
	writePkgFile(t, filepath.Join(ws, "greeter", "greet.sr"), `anno hi [Str] Str
defn hi [who]
    "hi ".concat who
`)

	writePkgFile(t, filepath.Join(ws, "mocklib", "pkg.xdn"), "name \"mocklib\"\nuri \"https://github.com/org/mocklib\"\n")
	writePkgFile(t, filepath.Join(ws, "mocklib", "m.sr"), "def fake \"mocked\"\n")

	appDir := filepath.Join(ws, "app")
	writePkgFile(t, filepath.Join(appDir, "pkg.xdn"), `name "app"
uri "https://github.com/alice/app"
main "cmd/app.sr"

deps
    greeter {:path "../greeter"}

dev_deps
    mock {:path "../mocklib"}
`)
	writePkgFile(t, filepath.Join(appDir, "cmd", "app.sr"), `import core [format]
import core/os
import core/io [println]
import greeter

println (format "{} args={}" (greeter/hi "sero") (os/args))
`)

	nestedDir := filepath.Join(appDir, "sub", "dir")
	require.NoError(t, os.MkdirAll(nestedDir, 0o755))

	t.Run("sero run with no file executes pkg.xdn main from nested directory", func(t *testing.T) {
		orig, err := os.Getwd()
		require.NoError(t, err)
		require.NoError(t, os.Chdir(nestedDir))
		defer func() { _ = os.Chdir(orig) }()

		var stdout, stderr bytes.Buffer
		code := RunCLI(nil, &stdout, &stderr)
		assert.Equal(t, 0, code, "stderr: %s", stderr.String())
		assert.Empty(t, stderr.String())
		assert.Equal(t, "hi sero args=[ ]\n", stdout.String())
	})

	t.Run("sero run -- passes trailing flags verbatim to pkg.xdn main", func(t *testing.T) {
		orig, err := os.Getwd()
		require.NoError(t, err)
		require.NoError(t, os.Chdir(appDir))
		defer func() { _ = os.Chdir(orig) }()

		var stdout, stderr bytes.Buffer
		code := RunCLI([]string{"--", "--port", "8080", "serve"}, &stdout, &stderr)
		assert.Equal(t, 0, code, "stderr: %s", stderr.String())
		assert.Empty(t, stderr.String())
		assert.Equal(t, "hi sero args=[ --port 8080 serve ]\n", stdout.String())
	})

	t.Run("sero run rejects importing dev_deps from runtime code", func(t *testing.T) {
		badFile := filepath.Join(appDir, "uses_dev.sr")
		writePkgFile(t, badFile, "import mock\nmock/fake\n")

		var stdout, stderr bytes.Buffer
		code := RunCLI([]string{badFile}, &stdout, &stderr)
		assert.Equal(t, 1, code)
		assert.Contains(t, stderr.String(), "dev_deps are only available in tests and REPL")
	})

	t.Run("sero run without main in pkg.xdn exits 2 with clear diagnostic", func(t *testing.T) {
		noMainDir := t.TempDir()
		writePkgFile(t, filepath.Join(noMainDir, "pkg.xdn"), "name \"lib_only\"\n")

		orig, err := os.Getwd()
		require.NoError(t, err)
		require.NoError(t, os.Chdir(noMainDir))
		defer func() { _ = os.Chdir(orig) }()

		var stdout, stderr bytes.Buffer
		code := RunCLI(nil, &stdout, &stderr)
		assert.Equal(t, 2, code)
		assert.Contains(t, stderr.String(), "does not declare a `main` entrypoint")
	})
}
