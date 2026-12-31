package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sero-lang/sero/evaluator"
	"github.com/sero-lang/sero/pkgmgr"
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

	t.Run("help flag exits 0 and documents direct script execution and pkg CLI", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := dispatchCLI([]string{"--help"}, &stdout, &stderr)
		assert.Equal(t, 0, code)
		assert.Contains(t, stdout.String(), "alpha")
		assert.Contains(t, stdout.String(), "sero <file> [args...]")
		assert.Contains(t, stdout.String(), "sero pkg <cmd>")
		assert.Contains(t, stdout.String(), "sero install <target>")
		assert.Contains(t, stdout.String(), "sero uninstall <name>")
		assert.Contains(t, stdout.String(), "sero version")
	})

	t.Run("version command and flags report alpha version and build metadata", func(t *testing.T) {
		origVer, origCommit, origDate := version, commit, date
		defer func() {
			version, commit, date = origVer, origCommit, origDate
		}()

		version = "0.1.0-alpha.1"
		commit = "abc1234"
		date = "2026-12-14T00:00:00Z"

		for _, arg := range []string{"version", "-v", "--version"} {
			var stdout, stderr bytes.Buffer
			code := dispatchCLI([]string{arg}, &stdout, &stderr)
			assert.Equal(t, 0, code)
			assert.Empty(t, stderr.String())
			assert.Equal(t, "sero 0.1.0-alpha.1 (alpha — unstable APIs; commit abc1234; built 2026-12-14T00:00:00Z)\n", stdout.String())
		}
	})

	t.Run("lsp help flag exits 0 and documents stdio transport", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := dispatchCLI([]string{"lsp", "--help"}, &stdout, &stderr)
		assert.Equal(t, 0, code)
		assert.Contains(t, stderr.String(), "sero lsp")
		assert.Contains(t, stderr.String(), "--stdio")
	})

	t.Run("end-to-end sero pkg workflow with local bare git repo runs strictly offline", func(t *testing.T) {
		if _, err := exec.LookPath("git"); err != nil {
			t.Skip("git binary not available")
		}

		ws := t.TempDir()
		cacheDir := filepath.Join(ws, "cache")
		t.Setenv(pkgmgr.EnvCacheDir, cacheDir)

		runGit := func(dir string, args ...string) {
			t.Helper()
			cmd := exec.Command("git", args...)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(),
				"GIT_TERMINAL_PROMPT=0",
				"GIT_AUTHOR_NAME=Sero Test",
				"GIT_AUTHOR_EMAIL=test@sero.dev",
				"GIT_COMMITTER_NAME=Sero Test",
				"GIT_COMMITTER_EMAIL=test@sero.dev",
			)
			out, err := cmd.CombinedOutput()
			require.NoError(t, err, "git %v failed: %s", args, string(out))
		}

		// Create a bare git repository hosting a real Sero library tagged v0.1.0.
		bareDir := filepath.Join(ws, "greet.git")
		workDir := filepath.Join(ws, "greet-work")
		require.NoError(t, os.MkdirAll(bareDir, 0o755))
		require.NoError(t, os.MkdirAll(workDir, 0o755))
		runGit(bareDir, "init", "--bare", "-q")
		runGit(workDir, "init", "-q")
		gitURL := "file://" + bareDir
		canon, err := pkgmgr.CanonicalPackagePath(gitURL)
		require.NoError(t, err)
		runGit(workDir, "remote", "add", "origin", gitURL)

		require.NoError(t, os.WriteFile(filepath.Join(workDir, pkgmgr.ManifestFile), []byte("name \"greet\"\n"), 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "greet.sr"), []byte("anno hello [Str] Str\ndefn hello [name]\n    \"hello \".concat name\n"), 0o644))
		runGit(workDir, "add", "-A")
		runGit(workDir, "commit", "-q", "-m", "v0.1.0")
		runGit(workDir, "tag", "v0.1.0")
		runGit(workDir, "push", "-q", "origin", "HEAD", "refs/tags/v0.1.0")

		// Create app project and run `sero pkg init` + `sero pkg add` (default alias from remote `name`).
		appDir := filepath.Join(ws, "app")
		require.NoError(t, os.MkdirAll(appDir, 0o755))

		origDir, err := os.Getwd()
		require.NoError(t, err)
		require.NoError(t, os.Chdir(appDir))
		defer func() { _ = os.Chdir(origDir) }()

		evaluator.WithIsolatedModules(func() {
			var stdout, stderr bytes.Buffer
			require.Equal(t, 0, dispatchCLI([]string{"pkg", "init", "app", "--uri", "https://github.com/alice/app"}, &stdout, &stderr), "stderr: %s", stderr.String())

			stdout.Reset()
			stderr.Reset()
			require.Equal(t, 0, dispatchCLI([]string{"pkg", "add", gitURL + "@v0.1.0"}, &stdout, &stderr), "stderr: %s", stderr.String())

			// Declare main entrypoint and write app + self-hosted test importing the remote package.
			m, err := pkgmgr.LoadManifest(appDir)
			require.NoError(t, err)
			m.Main = "main.sr"
			require.NoError(t, pkgmgr.WriteManifest(appDir, m))

			require.NoError(t, os.WriteFile(filepath.Join(appDir, "main.sr"), []byte(`import core/io [println]
import greet

println (greet/hello "world")
`), 0o644))
			require.NoError(t, os.WriteFile(filepath.Join(appDir, "app_test.sr"), []byte(`import core/testing [test eq]
import greet

test "remote git dependency works offline"
    eq (greet/hello "sero") "hello sero"
`), 0o644))

			// Delete the upstream bare repo BEFORE running `sero run` and `sero test`
			// to prove execution is strictly offline using only pkg.lock.xdn + cache.
			require.NoError(t, os.RemoveAll(bareDir))

			stdout.Reset()
			stderr.Reset()
			code := dispatchCLI([]string{"run"}, &stdout, &stderr)
			require.Equal(t, 0, code, "stderr: %s", stderr.String())
			assert.Equal(t, "hello world\n", stdout.String())

			stdout.Reset()
			stderr.Reset()
			code = dispatchCLI([]string{"test", appDir}, &stdout, &stderr)
			require.Equal(t, 0, code, "stdout: %s\nstderr: %s", stdout.String(), stderr.String())
			assert.Contains(t, stdout.String(), "app_test.sr")

			// Tampering with the cached package file causes offline `sero run` to fail immediately.
			lf, err := pkgmgr.LoadLockfile(appDir)
			require.NoError(t, err)
			locked, found := lf.Find(canon)
			require.True(t, found)
			cachedDir := pkgmgr.CacheDirFor(filepath.Join(cacheDir, "pkg"), canon, locked.Version, locked.Rev)
			require.NoError(t, os.WriteFile(filepath.Join(cachedDir, "greet.sr"), []byte("def corrupted true\n"), 0o644))

			stdout.Reset()
			stderr.Reset()
			code = dispatchCLI([]string{"run"}, &stdout, &stderr)
			assert.Equal(t, 1, code)
			assert.True(t, strings.Contains(stderr.String(), "checksum mismatch"), "stderr: %s", stderr.String())
			assert.True(t, strings.Contains(stderr.String(), "run 'sero pkg sync'"), "stderr: %s", stderr.String())
		})
	})
}

func TestInstallAndUninstallEndToEnd(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}

	ws := t.TempDir()
	fakeHome := filepath.Join(ws, "home")
	cacheDir := filepath.Join(ws, "cache")
	seroBinDir := filepath.Join(ws, "serobin")
	require.NoError(t, os.MkdirAll(fakeHome, 0o755))
	require.NoError(t, os.MkdirAll(seroBinDir, 0o755))

	// Build a real `sero` binary so generated launchers execute this exact build.
	seroExe := filepath.Join(seroBinDir, "sero")
	buildCmd := exec.Command("go", "build", "-o", seroExe, ".")
	buildOut, err := buildCmd.CombinedOutput()
	require.NoError(t, err, "go build failed:\n%s", string(buildOut))

	localBinDir := filepath.Join(fakeHome, ".local", "bin")
	baseEnv := func() []string {
		return append(os.Environ(),
			"HOME="+fakeHome,
			pkgmgr.EnvCacheDir+"="+cacheDir,
			"PATH="+seroBinDir+string(os.PathListSeparator)+localBinDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		)
	}

	runCmd := func(dir, bin string, args ...string) (string, error) {
		cmd := exec.Command(bin, args...)
		cmd.Dir = dir
		cmd.Env = baseEnv()
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	runGit := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_TERMINAL_PROMPT=0",
			"GIT_AUTHOR_NAME=Sero Test",
			"GIT_AUTHOR_EMAIL=test@sero.dev",
			"GIT_COMMITTER_NAME=Sero Test",
			"GIT_COMMITTER_EMAIL=test@sero.dev",
		)
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "git %v failed:\n%s", args, string(out))
	}

	// 1. Create bare git library repo (`lib`) and executable app repo (`sero-chore`, name "chore")
	//    depending on `lib` WITHOUT committing pkg.lock.xdn.
	reposDir := filepath.Join(ws, "repos")
	libBare := filepath.Join(reposDir, "lib.git")
	libWork := filepath.Join(reposDir, "lib-work")
	require.NoError(t, os.MkdirAll(libBare, 0o755))
	require.NoError(t, os.MkdirAll(libWork, 0o755))
	runGit(libBare, "init", "--bare", "-q")
	runGit(libWork, "init", "-q")
	libURL := "file://" + libBare
	runGit(libWork, "remote", "add", "origin", libURL)
	require.NoError(t, os.WriteFile(filepath.Join(libWork, pkgmgr.ManifestFile), []byte("name \"lib\"\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(libWork, "lib.sr"), []byte("anno banner [Str] Str\ndefn banner [s]\n    \"[lib] \".concat s\n"), 0o644))
	runGit(libWork, "add", "-A")
	runGit(libWork, "commit", "-q", "-m", "v0.1.0")
	runGit(libWork, "tag", "v0.1.0")
	runGit(libWork, "push", "-q", "origin", "HEAD", "refs/tags/v0.1.0")

	appBare := filepath.Join(reposDir, "sero-chore.git")
	appWork := filepath.Join(reposDir, "sero-chore-work")
	require.NoError(t, os.MkdirAll(appBare, 0o755))
	require.NoError(t, os.MkdirAll(appWork, 0o755))
	runGit(appBare, "init", "--bare", "-q")
	runGit(appWork, "init", "-q")
	appURL := "file://" + appBare
	runGit(appWork, "remote", "add", "origin", appURL)
	require.NoError(t, os.WriteFile(filepath.Join(appWork, pkgmgr.ManifestFile), []byte(`name "chore"
main "cmd/chore.sr"
deps
    lib {:git "`+libURL+`" :version "v0.1.0"}
`), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(appWork, "cmd"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(appWork, "cmd", "chore.sr"), []byte(`import core [format]
import core/io [println]
import core/os [args]
import lib

println (format "{} args={}" (lib/banner "ready") (args))
`), 0o644))
	runGit(appWork, "add", "-A")
	runGit(appWork, "commit", "-q", "-m", "v0.1.0")
	runGit(appWork, "tag", "v0.1.0")
	runGit(appWork, "push", "-q", "origin", "HEAD", "refs/tags/v0.1.0")

	// 2. Install remote app into ~/.local/bin/chore and delete all upstream git repos.
	out, err := runCmd(ws, seroExe, "install", appURL+"@v0.1.0")
	require.NoError(t, err, "sero install failed:\n%s", out)
	assert.Contains(t, out, "Installed chore")
	require.NoError(t, os.RemoveAll(reposDir))

	// 3. Run `chore` from an unrelated directory that has its own pkg.xdn, passing
	//    flags and a `.sr` filename argument to verify all args flow verbatim to core/os.args.
	otherDir := filepath.Join(ws, "other_proj")
	require.NoError(t, os.MkdirAll(otherDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(otherDir, pkgmgr.ManifestFile), []byte("name \"unrelated\"\n"), 0o644))

	choreBin := filepath.Join(localBinDir, "chore")
	out, err = runCmd(otherDir, choreBin, "--help", "build", "task.sr")
	require.NoError(t, err, "installed chore failed:\n%s", out)
	assert.Equal(t, "[lib] ready args=[ --help build task.sr ]\n", out)

	// 4. Tamper with cached root file -> strictly offline verification must reject execution.
	appCanon, err := pkgmgr.CanonicalPackagePath(appURL)
	require.NoError(t, err)
	cachedAppDir := pkgmgr.CacheDirFor(filepath.Join(cacheDir, "pkg"), appCanon, "v0.1.0", "")
	require.NoError(t, os.WriteFile(filepath.Join(cachedAppDir, "cmd", "chore.sr"), []byte("println \"tampered\"\n"), 0o644))
	out, err = runCmd(otherDir, choreBin)
	require.Error(t, err)
	assert.Contains(t, out, "checksum mismatch")

	// 5. Uninstall `chore`.
	out, err = runCmd(otherDir, seroExe, "uninstall", "chore")
	require.NoError(t, err, "sero uninstall failed:\n%s", out)
	assert.Contains(t, out, "Uninstalled chore")
	_, statErr := os.Stat(choreBin)
	assert.True(t, os.IsNotExist(statErr))

	// 6. Local `sero install .` with a local `:path` dep creates an independent snapshot.
	localWs := filepath.Join(ws, "local_ws")
	helperDir := filepath.Join(localWs, "helper")
	cliDir := filepath.Join(localWs, "mycli")
	require.NoError(t, os.MkdirAll(helperDir, 0o755))
	require.NoError(t, os.MkdirAll(cliDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(helperDir, pkgmgr.ManifestFile), []byte("name \"helper\"\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(helperDir, "h.sr"), []byte("def greeting \"local-v1\"\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(cliDir, pkgmgr.ManifestFile), []byte(`name "mycli"
main "main.sr"
deps
    helper {:path "../helper"}
`), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(cliDir, "main.sr"), []byte(`import core/io [println]
import helper

println helper/greeting
`), 0o644))

	out, err = runCmd(cliDir, seroExe, "install", ".")
	require.NoError(t, err, "local sero install failed:\n%s", out)
	assert.Contains(t, out, "Installed mycli")

	// Delete the entire original workspace -> installed snapshot must keep working.
	require.NoError(t, os.RemoveAll(localWs))

	mycliBin := filepath.Join(localBinDir, "mycli")
	out, err = runCmd(otherDir, mycliBin)
	require.NoError(t, err, "installed mycli failed:\n%s", out)
	assert.Equal(t, "local-v1\n", out)

	out, err = runCmd(otherDir, seroExe, "uninstall", "mycli")
	require.NoError(t, err, "sero uninstall mycli failed:\n%s", out)
}
