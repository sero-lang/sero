package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDispatchCLI(t *testing.T) {
	t.Run("executes shebang script directly with args from outside sero project using embedded core", func(t *testing.T) {
		tmpDir := t.TempDir()
		scriptPath := filepath.Join(tmpDir, "myscript")
		content := "#!/usr/bin/env sero\nimport core [format]\nimport core/os [args]\nimport core/io [println]\nimport core/cli [flags]\nprintln (format \"args={} flag={}\" (args) ((flags).has? \"v\"))\n"
		require.NoError(t, os.WriteFile(scriptPath, []byte(content), 0o755))

		origDir, err := os.Getwd()
		require.NoError(t, err)
		require.NoError(t, os.Chdir(tmpDir))
		defer func() { _ = os.Chdir(origDir) }()

		var stdout, stderr bytes.Buffer
		code := dispatchCLI([]string{scriptPath, "hello", "-v"}, &stdout, &stderr)
		assert.Equal(t, 0, code, "stderr: %s", stderr.String())
		assert.Empty(t, stderr.String())
		assert.Equal(t, "args=[ hello -v ] flag=true\n", stdout.String())
	})

	t.Run("unknown command exits 2", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := dispatchCLI([]string{"nonexistent_cmd"}, &stdout, &stderr)
		assert.Equal(t, 2, code)
		assert.Contains(t, stderr.String(), "Unknown command: nonexistent_cmd")
	})

	t.Run("help flag exits 0 and documents direct script execution", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := dispatchCLI([]string{"--help"}, &stdout, &stderr)
		assert.Equal(t, 0, code)
		assert.Contains(t, stdout.String(), "sero <file> [args...]")
	})
}
