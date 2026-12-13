package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunFileResolvesModulesRelativeToSymlinkedScriptAndCwd(t *testing.T) {
	baseDir := t.TempDir()
	pkgDir := filepath.Join(baseDir, "pkg")
	modDir := filepath.Join(pkgDir, "toollib")
	binDir := filepath.Join(baseDir, "bin")
	workDir := filepath.Join(baseDir, "work")
	localModDir := filepath.Join(workDir, "localmod")

	require.NoError(t, os.MkdirAll(modDir, 0o755))
	require.NoError(t, os.MkdirAll(binDir, 0o755))
	require.NoError(t, os.MkdirAll(localModDir, 0o755))

	require.NoError(t, os.WriteFile(filepath.Join(modDir, "lib.sr"), []byte(`anno greet [Str] Str
defn greet [name]
    "hello ".concat name
`), 0o644))

	require.NoError(t, os.WriteFile(filepath.Join(localModDir, "local.sr"), []byte(`let target "world"
`), 0o644))

	scriptPath := filepath.Join(pkgDir, "mytool")
	require.NoError(t, os.WriteFile(scriptPath, []byte(`#!/usr/bin/env sero
import core [format]
import toollib [greet]
import localmod [target]
import core/fs [exists?]
import core/io [println]
println (format "{} exists={}" (greet target) (exists? "localmod/local.sr"))
`), 0o755))

	symlinkPath := filepath.Join(binDir, "mytool")
	require.NoError(t, os.Symlink(scriptPath, symlinkPath))

	origDir, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(workDir))
	defer func() { _ = os.Chdir(origDir) }()

	var stdout, stderr bytes.Buffer
	code := RunFile(symlinkPath, nil, &stdout, &stderr)
	assert.Equal(t, 0, code, "stderr=%s", stderr.String())
	assert.Equal(t, "", stderr.String())
	assert.Equal(t, "hello world exists=true\n", stdout.String())
}
