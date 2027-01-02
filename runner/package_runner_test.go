package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/sero-lang/sero/pkgmgr"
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

	// Local runtime dep and dev-only dep (using src/ layout).
	writePkgFile(t, filepath.Join(ws, "greeter", "pkg.xdn"), "name \"greeter\"\nuri \"https://github.com/org/greeter\"\n")
	writePkgFile(t, filepath.Join(ws, "greeter", "src", "greet.sr"), `anno hi [Str] Str
defn hi [who]
    "hi ".concat who
`)

	writePkgFile(t, filepath.Join(ws, "mocklib", "pkg.xdn"), "name \"mocklib\"\nuri \"https://github.com/org/mocklib\"\n")
	writePkgFile(t, filepath.Join(ws, "mocklib", "src", "m.sr"), "def fake \"mocked\"\n")

	// A dev tool package (like `chore`) with both a src/ library and root main.sr.
	writePkgFile(t, filepath.Join(ws, "taskrunner", "pkg.xdn"), "name \"taskrunner\"\nuri \"https://github.com/org/taskrunner\"\n")
	writePkgFile(t, filepath.Join(ws, "taskrunner", "src", "lib.sr"), `anno banner [Str] Str
defn banner [msg]
    "task:".concat msg
`)
	writePkgFile(t, filepath.Join(ws, "taskrunner", "main.sr"), `import core [format]
import core/io [println]
import core/os [args]
import taskrunner
import mock

println (format "{} mock={} args={}" (taskrunner/banner "v-project") mock/fake (args))
`)

	appDir := filepath.Join(ws, "app")
	writePkgFile(t, filepath.Join(appDir, "pkg.xdn"), `name "app"
uri "https://github.com/alice/app"

deps
    greeter {:path "../greeter"}

dev_deps
    mock {:path "../mocklib"}
    tr   {:path "../taskrunner"}
`)
	writePkgFile(t, filepath.Join(appDir, "src", "util", "util.sr"), "def tag \"util-ok\"\n")
	writePkgFile(t, filepath.Join(appDir, "main.sr"), `import core [format]
import core/os
import core/io [println]
import greeter
import util

println (format "{} {} args={}" (greeter/hi "sero") util/tag (os/args))
`)

	nestedDir := filepath.Join(appDir, "sub", "dir")
	require.NoError(t, os.MkdirAll(nestedDir, 0o755))

	t.Run("sero run with no file executes root main.sr from nested directory", func(t *testing.T) {
		orig, err := os.Getwd()
		require.NoError(t, err)
		require.NoError(t, os.Chdir(nestedDir))
		defer func() { _ = os.Chdir(orig) }()

		var stdout, stderr bytes.Buffer
		code := RunCLI(nil, &stdout, &stderr)
		assert.Equal(t, 0, code, "stderr: %s", stderr.String())
		assert.Empty(t, stderr.String())
		assert.Equal(t, "hi sero util-ok args=[ ]\n", stdout.String())
	})

	t.Run("sero run -- passes trailing flags verbatim to root main.sr", func(t *testing.T) {
		orig, err := os.Getwd()
		require.NoError(t, err)
		require.NoError(t, os.Chdir(appDir))
		defer func() { _ = os.Chdir(orig) }()

		var stdout, stderr bytes.Buffer
		code := RunCLI([]string{"--", "--port", "8080", "serve"}, &stdout, &stderr)
		assert.Equal(t, 0, code, "stderr: %s", stderr.String())
		assert.Empty(t, stderr.String())
		assert.Equal(t, "hi sero util-ok args=[ --port 8080 serve ]\n", stdout.String())
	})

	t.Run("sero run rejects importing dev_deps from src/ runtime code and root main.sr", func(t *testing.T) {
		badSrcFile := filepath.Join(appDir, "src", "uses_dev.sr")
		writePkgFile(t, badSrcFile, "import mock\nmock/fake\n")

		var stdout, stderr bytes.Buffer
		code := RunCLI([]string{badSrcFile}, &stdout, &stderr)
		assert.Equal(t, 1, code)
		assert.Contains(t, stderr.String(), "dev_deps are only available in tests, REPL, and dev files outside src/")

		badMainDir := filepath.Join(ws, "bad_main")
		writePkgFile(t, filepath.Join(badMainDir, "pkg.xdn"), "name \"bad_main\"\ndev_deps\n    mock {:path \"../mocklib\"}\n")
		badMain := filepath.Join(badMainDir, "main.sr")
		writePkgFile(t, badMain, "import mock\nmock/fake\n")

		stdout.Reset()
		stderr.Reset()
		code = RunCLI([]string{badMain}, &stdout, &stderr)
		assert.Equal(t, 1, code)
		assert.Contains(t, stderr.String(), "dev_deps are only available in tests, REPL, and dev files outside src/")
	})

	t.Run("sero run allows root dev scripts (outside src/, not main.sr) to import dev_deps, deps, and own src/", func(t *testing.T) {
		choresFile := filepath.Join(appDir, "chores.sr")
		writePkgFile(t, choresFile, `import core [format]
import core/io [println]
import greeter
import mock
import util

println (format "{}|{}|{}" (greeter/hi "dev") mock/fake util/tag)
`)
		var stdout, stderr bytes.Buffer
		code := RunCLI([]string{choresFile}, &stdout, &stderr)
		assert.Equal(t, 0, code, "stderr: %s", stderr.String())
		assert.Empty(t, stderr.String())
		assert.Equal(t, "hi dev|mocked|util-ok\n", stdout.String())
	})

	t.Run("sero run <alias> executes a dev_deps tool main.sr with the project graph and even custom alias", func(t *testing.T) {
		orig, err := os.Getwd()
		require.NoError(t, err)
		require.NoError(t, os.Chdir(appDir))
		defer func() { _ = os.Chdir(orig) }()

		var stdout, stderr bytes.Buffer
		code := RunCLI([]string{"tr", "--list", "build"}, &stdout, &stderr)
		assert.Equal(t, 0, code, "stderr: %s", stderr.String())
		assert.Empty(t, stderr.String())
		assert.Equal(t, "task:v-project mock=mocked args=[ --list build ]\n", stdout.String())
	})

	t.Run("installed app delegates to project-pinned pkg.xdn package when canonical path matches", func(t *testing.T) {
		// Install an older/global copy of the same canonical package (`github.com/org/taskrunner`).
		globalToolDir := filepath.Join(ws, "global_taskrunner")
		writePkgFile(t, filepath.Join(globalToolDir, "pkg.xdn"), "name \"taskrunner\"\nuri \"https://github.com/org/taskrunner\"\n")
		writePkgFile(t, filepath.Join(globalToolDir, "src", "lib.sr"), "def label \"v-global\"\n")
		writePkgFile(t, filepath.Join(globalToolDir, "main.sr"), "import core/io [println]\nimport taskrunner\nprintln taskrunner/label\n")

		binDir := filepath.Join(ws, "inst_bin")
		appsDir := filepath.Join(ws, "inst_apps")
		cacheDir := filepath.Join(ws, "inst_cache")
		res, err := pkgmgr.Install(globalToolDir, pkgmgr.InstallOptions{
			BinDir:   binDir,
			AppsDir:  appsDir,
			CacheDir: cacheDir,
		})
		require.NoError(t, err)

		// Inside appDir (whose pkg.xdn pins github.com/org/taskrunner in dev_deps):
		// RunInstalledApp delegates to appDir's pinned taskrunner + project PackageGraph!
		orig, err := os.Getwd()
		require.NoError(t, err)
		require.NoError(t, os.Chdir(appDir))
		defer func() { _ = os.Chdir(orig) }()

		var stdout, stderr bytes.Buffer
		code := RunInstalledApp(res.AppDir, []string{"deploy"}, &stdout, &stderr)
		assert.Equal(t, 0, code, "stderr: %s", stderr.String())
		assert.Empty(t, stderr.String())
		assert.Equal(t, "task:v-project mock=mocked args=[ deploy ]\n", stdout.String())

		// Inside an unrelated directory (no matching pkg.xdn): falls back to global app bundle.
		otherDir := t.TempDir()
		require.NoError(t, os.Chdir(otherDir))
		stdout.Reset()
		stderr.Reset()
		code = RunInstalledApp(res.AppDir, nil, &stdout, &stderr)
		assert.Equal(t, 0, code, "stderr: %s", stderr.String())
		assert.Empty(t, stderr.String())
		assert.Equal(t, "v-global\n", stdout.String())
	})

	t.Run("sero run without root main.sr exits 2 with clear diagnostic", func(t *testing.T) {
		noMainDir := t.TempDir()
		writePkgFile(t, filepath.Join(noMainDir, "pkg.xdn"), "name \"lib_only\"\n")

		orig, err := os.Getwd()
		require.NoError(t, err)
		require.NoError(t, os.Chdir(noMainDir))
		defer func() { _ = os.Chdir(orig) }()

		var stdout, stderr bytes.Buffer
		code := RunCLI(nil, &stdout, &stderr)
		assert.Equal(t, 2, code)
		assert.Contains(t, stderr.String(), "has no root main.sr entrypoint")
	})
}
