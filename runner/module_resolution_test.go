package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/sero-lang/sero/evaluator"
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

	require.NoError(t, os.WriteFile(filepath.Join(localModDir, "local.sr"), []byte(`def target "world"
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

func TestRunSourceWithEmbeddedModuleAndRelativeImport(t *testing.T) {
	workDir := t.TempDir()
	helperDir := filepath.Join(workDir, "helpers")
	require.NoError(t, os.MkdirAll(helperDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(helperDir, "h.sr"), []byte(`def who "embedded"
`), 0o644))

	fsys := fstest.MapFS{
		"demo/mod.sr": &fstest.MapFile{
			Data: []byte(`anno shout [Str] Str
defn shout [s]
    (s.upper_case).concat "!"
`),
		},
		"demo/mod_test.sr": &fstest.MapFile{
			Data: []byte(`; test files in embedded modules must be skipped
def should_not_load 1
`),
		},
	}
	evaluator.RegisterEmbeddedModule("demo", fsys, "demo")
	defer evaluator.UnregisterEmbeddedModule("demo")

	src := `import demo [shout]
import "./helpers" [who]
import core/io [println]
import core/os [args]
println (format "{} {}" (shout who) ((args).count))
`
	var stdout, stderr bytes.Buffer
	code := RunSource(src, workDir, []string{"a", "b"}, &stdout, &stderr)
	assert.Equal(t, 0, code, "stderr=%s", stderr.String())
	assert.Equal(t, "", stderr.String())
	assert.Equal(t, "EMBEDDED! 2\n", stdout.String())
}

func TestRunSourceAlwaysUsesEmbeddedCoreFS(t *testing.T) {
	// Even when cwd contains a repo-like `core/embed.go` with broken `.sr` files,
	// runtime evaluation must stay self-contained and load `core/...` from its
	// compiled-in embedded `core.FS` (never hijacked by on-disk `core/`).
	fakeRepo := t.TempDir()
	fakeCore := filepath.Join(fakeRepo, "core")
	require.NoError(t, os.MkdirAll(fakeCore, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(fakeCore, "embed.go"), []byte("package core\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(fakeCore, "macros.sr"), []byte("broken_unclosed ((\n"), 0o644))

	origWd, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(fakeRepo))
	t.Cleanup(func() { _ = os.Chdir(origWd) })

	evaluator.WithIsolatedModules(func() {
		src := `import core/io [println]
def x
    cond
        (1.= 2) "no"
        true "ok"
println x
`
		var stdout, stderr bytes.Buffer
		code := RunSource(src, fakeRepo, nil, &stdout, &stderr)
		assert.Equal(t, 0, code, "stderr=%s", stderr.String())
		assert.Equal(t, "", stderr.String())
		assert.Equal(t, "ok\n", stdout.String())
	})
}
