package pkgmgr

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseAndFormatAppManifest(t *testing.T) {
	gitApp := &AppManifest{
		Version:       AppVersion,
		Name:          "chore",
		Main:          "cmd/chore.sr",
		SourceKind:    AppSourceGit,
		CanonicalPath: "github.com/alice/sero-chore",
		Git:           "https://github.com/alice/sero-chore.git",
		TagVersion:    "v0.1.0",
		Rev:           "a1b2c3d4e5f6789012345678901234567890abcd",
		SHA256:        strings.Repeat("a", 64),
	}
	formatted := FormatAppManifest(gitApp)
	reparsed, err := ParseAppManifest(formatted, AppFile)
	require.NoError(t, err)
	assert.Equal(t, gitApp, reparsed)
	assert.Equal(t, formatted, FormatAppManifest(reparsed))

	localApp := &AppManifest{
		Version:       AppVersion,
		Name:          "local_tool",
		Main:          "main.sr",
		SourceKind:    AppSourceLocal,
		CanonicalPath: "local_tool",
		SourcePath:    "/tmp/local_tool",
	}
	formattedLocal := FormatAppManifest(localApp)
	reparsedLocal, err := ParseAppManifest(formattedLocal, AppFile)
	require.NoError(t, err)
	assert.Equal(t, localApp, reparsedLocal)

	// Invalid app version rejected.
	_, err = ParseAppManifest("app_version 99\nname \"x\"\nmain \"m.sr\"\nsource {:kind \"local\" :canonical \"x\"}\n", AppFile)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported app_version")
}

func TestInstallAndUninstallRemoteAndLocal(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}

	ws := t.TempDir()
	binDir := filepath.Join(ws, "bin")
	appsDir := filepath.Join(ws, "apps")
	cacheDir := filepath.Join(ws, "cache")
	reposDir := filepath.Join(ws, "repos")

	// Create transitive diamond git repos: leaf@v0.1.0, leaf@v0.2.0, tool@v0.1.0, tool@v0.2.0.
	leaf := newTestBareRepo(t, reposDir, "leaf")
	leaf.commitFiles(t, "v0.1.0", map[string]string{
		ManifestFile: "name \"leaf\"\n",
		"l.sr":       "def ver \"0.1.0\"\n",
	})
	leaf.tag(t, "v0.1.0", false)

	leaf.commitFiles(t, "v0.2.0", map[string]string{
		ManifestFile: "name \"leaf\"\n",
		"l.sr":       "def ver \"0.2.0\"\n",
	})
	leaf.tag(t, "v0.2.0", false)

	mid := newTestBareRepo(t, reposDir, "mid")
	mid.commitFiles(t, "v0.1.0", map[string]string{
		ManifestFile: "name \"mid\"\ndeps\n    leaf {:git \"" + leaf.url + "\" :version \"v0.2.0\"}\n",
		"m.sr":       "import leaf\ndef val leaf/ver\n",
	})
	mid.tag(t, "v0.1.0", false)

	tool := newTestBareRepo(t, reposDir, "sero-tool")
	tool.commitFiles(t, "v0.1.0", map[string]string{
		ManifestFile:  "name \"tool\"\nmain \"cmd/tool.sr\"\ndeps\n    leaf {:git \"" + leaf.url + "\" :version \"v0.1.0\"}\n    mid {:git \"" + mid.url + "\" :version \"v0.1.0\"}\n",
		"cmd/tool.sr": "import mid\nmid/val\n",
	})
	tool.tag(t, "v0.1.0", false)

	tool.commitFiles(t, "v0.2.0", map[string]string{
		ManifestFile:  "name \"tool\"\nmain \"cmd/tool.sr\"\ndeps\n    mid {:git \"" + mid.url + "\" :version \"v0.1.0\"}\n",
		"cmd/tool.sr": "import mid\nmid/val\n",
	})
	tool.tag(t, "v0.2.0", false)

	opts := InstallOptions{
		BinDir:   binDir,
		AppsDir:  appsDir,
		CacheDir: cacheDir,
	}

	// 1. Install remote package at @v0.1.0 (resolves diamond MVS leaf@v0.2.0).
	res, err := Install(tool.url+"@v0.1.0", opts)
	require.NoError(t, err)
	assert.Equal(t, "tool", res.CommandName)
	assert.Equal(t, filepath.Join(binDir, "tool"), res.LauncherPath)

	mainFile, graph, err := LoadInstalledAppOffline(res.AppDir, cacheDir)
	require.NoError(t, err)
	assert.True(t, strings.HasSuffix(mainFile, filepath.Join("cmd", "tool.sr")))
	assert.Equal(t, "v0.2.0", graph.Packages[leaf.canon].Version)

	// 2. Upgrade in-place via @latest and also install with --name override.
	resLatest, err := Install(tool.url+"@latest", opts)
	require.NoError(t, err)
	assert.Equal(t, "tool", resLatest.CommandName)
	appMeta, err := LoadAppManifest(resLatest.AppDir)
	require.NoError(t, err)
	assert.Equal(t, "v0.2.0", appMeta.TagVersion)

	optsRenamed := opts
	optsRenamed.CommandName = "tool-alt"
	resAlt, err := Install(tool.url, optsRenamed)
	require.NoError(t, err)
	assert.Equal(t, "tool-alt", resAlt.CommandName)
	assert.FileExists(t, filepath.Join(binDir, "tool-alt"))

	// 3. Uninstall removes both launcher and app dir.
	removedPath, err := Uninstall("tool-alt", opts)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(binDir, "tool-alt"), removedPath)
	_, err = os.Stat(filepath.Join(binDir, "tool-alt"))
	assert.True(t, os.IsNotExist(err))
	_, err = os.Stat(filepath.Join(appsDir, "tool-alt"))
	assert.True(t, os.IsNotExist(err))

	// 4. Local install with nested :path deps, local replace, dev_deps, and remote git dep.
	localWs := filepath.Join(ws, "local")
	baseDep := filepath.Join(localWs, "base_dep")
	midLocal := filepath.Join(localWs, "mid_local")
	mockDev := filepath.Join(localWs, "mock_dev")
	localApp := filepath.Join(localWs, "local_app")

	writePkg(t, baseDep, "name \"base_dep\"\n")
	require.NoError(t, os.WriteFile(filepath.Join(baseDep, "b.sr"), []byte("def b 1\n"), 0o644))

	writePkg(t, midLocal, "name \"mid_local\"\ndeps\n    base {:path \"../base_dep\"}\n")
	require.NoError(t, os.WriteFile(filepath.Join(midLocal, "m.sr"), []byte("import base\ndef m base/b\n"), 0o644))

	writePkg(t, mockDev, "name \"mock_dev\"\n")
	require.NoError(t, os.WriteFile(filepath.Join(mockDev, "d.sr"), []byte("def d 0\n"), 0o644))

	writePkg(t, localApp, `name "my-local"
main "main.sr"
deps
    mid {:path "../mid_local"}
    leaf {:git "`+leaf.url+`" :version "v0.1.0"}
dev_deps
    mock {:path "../mock_dev"}
replace
    mock "../mock_dev"
`)
	require.NoError(t, os.WriteFile(filepath.Join(localApp, "main.sr"), []byte("import mid\nimport leaf\nmid/m\n"), 0o644))

	localOpts := opts
	localOpts.WorkDir = localApp
	localRes, err := Install(".", localOpts)
	require.NoError(t, err)
	assert.Equal(t, "my-local", localRes.CommandName)

	// Delete both the original local workspace AND upstream repos -> snapshot must verify strictly offline!
	require.NoError(t, os.RemoveAll(localWs))
	require.NoError(t, os.RemoveAll(reposDir))

	localMain, localGraph, err := LoadInstalledAppOffline(localRes.AppDir, cacheDir)
	require.NoError(t, err)
	assert.FileExists(t, localMain)
	assert.Equal(t, "v0.1.0", localGraph.Packages[leaf.canon].Version)
	assert.NotNil(t, localGraph.Packages["mid_local"])
	assert.NotNil(t, localGraph.Packages["base_dep"])
	assert.Nil(t, localGraph.Packages["mock_dev"])
}

func TestInstallAndUninstallSafetyGuards(t *testing.T) {
	ws := t.TempDir()
	binDir := filepath.Join(ws, "bin")
	appsDir := filepath.Join(ws, "apps")
	cacheDir := filepath.Join(ws, "cache")
	require.NoError(t, os.MkdirAll(binDir, 0o755))

	opts := InstallOptions{
		BinDir:   binDir,
		AppsDir:  appsDir,
		CacheDir: cacheDir,
	}

	t.Run("refuses package without main entrypoint", func(t *testing.T) {
		libDir := writePkg(t, filepath.Join(ws, "lib_only"), "name \"lib_only\"\n")
		_, err := Install(libDir, opts)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not declare a `main` entrypoint")
	})

	t.Run("refuses package whose main file does not exist", func(t *testing.T) {
		badDir := writePkg(t, filepath.Join(ws, "missing_main"), "name \"bad\"\nmain \"nope.sr\"\n")
		_, err := Install(badDir, opts)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not exist")
	})

	t.Run("refuses installing or uninstalling reserved name sero", func(t *testing.T) {
		seroDir := writePkg(t, filepath.Join(ws, "fake_sero"), "name \"sero\"\nmain \"main.sr\"\n")
		require.NoError(t, os.WriteFile(filepath.Join(seroDir, "main.sr"), []byte("1\n"), 0o644))

		_, err := Install(seroDir, opts)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "reserved command name")

		_, err = Uninstall("sero", opts)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "reserved command name")
	})

	t.Run("refuses overwriting or uninstalling unmanaged binary in binDir", func(t *testing.T) {
		foreignBin := filepath.Join(binDir, "foreign")
		require.NoError(t, os.WriteFile(foreignBin, []byte("#!/bin/sh\necho external\n"), 0o755))

		pkgDir := writePkg(t, filepath.Join(ws, "foreign_pkg"), "name \"foreign\"\nmain \"main.sr\"\n")
		require.NoError(t, os.WriteFile(filepath.Join(pkgDir, "main.sr"), []byte("1\n"), 0o644))

		_, err := Install(pkgDir, opts)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not managed by sero")

		_, err = Uninstall("foreign", opts)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not managed by sero")
		assert.FileExists(t, foreignBin)
	})

	t.Run("CLI usage and PATH hint", func(t *testing.T) {
		pkgDir := writePkg(t, filepath.Join(ws, "cli_hint"), "name \"hintcmd\"\nmain \"main.sr\"\n")
		require.NoError(t, os.WriteFile(filepath.Join(pkgDir, "main.sr"), []byte("1\n"), 0o644))

		var stdout, stderr bytes.Buffer
		code := RunInstallCLIInDir(pkgDir, []string{"."}, opts, &stdout, &stderr)
		require.Equal(t, 0, code, "stderr: %s", stderr.String())
		assert.Contains(t, stdout.String(), "Installed hintcmd")
		assert.Contains(t, stdout.String(), "export PATH=")

		stdout.Reset()
		stderr.Reset()
		code = RunUninstallCLIInDir([]string{"hintcmd"}, opts, &stdout, &stderr)
		require.Equal(t, 0, code, "stderr: %s", stderr.String())
		assert.Contains(t, stdout.String(), "Uninstalled hintcmd")

		stdout.Reset()
		stderr.Reset()
		assert.Equal(t, 1, RunUninstallCLIInDir([]string{"hintcmd"}, opts, &stdout, &stderr))
		assert.Contains(t, stderr.String(), "not found")
	})
}
