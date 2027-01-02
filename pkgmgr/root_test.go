package pkgmgr

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFindPackageRoot(t *testing.T) {
	t.Run("walks up to nearest pkg.xdn and ignores Go main.go", func(t *testing.T) {
		base := t.TempDir()
		goProject := filepath.Join(base, "go_app")
		nested := filepath.Join(goProject, "sub", "deep")
		require.NoError(t, os.MkdirAll(nested, 0o755))
		// Presence of main.go must NOT trigger Sero package root discovery.
		require.NoError(t, os.WriteFile(filepath.Join(goProject, "main.go"), []byte("package main\n"), 0o644))

		got, err := FindPackageRoot(nested)
		require.NoError(t, err)
		assert.Equal(t, "", got)

		// Adding pkg.xdn makes goProject the package root.
		require.NoError(t, os.WriteFile(filepath.Join(goProject, ManifestFile), []byte("name \"my_app\"\n"), 0o644))
		got, err = FindPackageRoot(nested)
		require.NoError(t, err)
		assert.Equal(t, goProject, got)

		// Passing a file path inside nested also finds the package root.
		filePath := filepath.Join(nested, "app.sr")
		require.NoError(t, os.WriteFile(filePath, []byte("+ 1 2\n"), 0o644))
		got, err = FindPackageRoot(filePath)
		require.NoError(t, err)
		assert.Equal(t, goProject, got)
	})
}

func TestFindCoreDiskDir(t *testing.T) {
	t.Run("walks up to core/embed.go inside interpreter repo", func(t *testing.T) {
		repo := t.TempDir()
		coreDir := filepath.Join(repo, "core")
		nested := filepath.Join(repo, "sub", "dir")
		require.NoError(t, os.MkdirAll(coreDir, 0o755))
		require.NoError(t, os.MkdirAll(nested, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(coreDir, "embed.go"), []byte("package core\n"), 0o644))

		got, err := FindCoreDiskDir(nested)
		require.NoError(t, err)
		assert.Equal(t, coreDir, got)
	})

	t.Run("returns empty string outside interpreter repo even if main.go exists", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644))

		got, err := FindCoreDiskDir(dir)
		require.NoError(t, err)
		assert.Equal(t, "", got)
	})
}

func TestCacheRoot(t *testing.T) {
	t.Run("honors SERO_CACHE env var", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv(EnvCacheDir, tmp)

		got, err := CacheRoot()
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(tmp, "pkg"), got)
	})

	t.Run("defaults to UserCacheDir/sero/pkg", func(t *testing.T) {
		t.Setenv(EnvCacheDir, "")
		base, err := os.UserCacheDir()
		require.NoError(t, err)

		got, err := CacheRoot()
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(base, "sero", "pkg"), got)
	})
}

func TestNormalizeGitURLAndCanonicalPath(t *testing.T) {
	urlCases := []struct {
		raw       string
		wantURL   string
		wantCanon string
	}{
		{
			raw:       "github.com/bob/sero-web",
			wantURL:   "https://github.com/bob/sero-web.git",
			wantCanon: "github.com/bob/sero-web",
		},
		{
			raw:       "https://github.com/bob/sero-web.git",
			wantURL:   "https://github.com/bob/sero-web.git",
			wantCanon: "github.com/bob/sero-web",
		},
		{
			raw:       "https://GitHub.com/bob/sero-web/",
			wantURL:   "https://GitHub.com/bob/sero-web",
			wantCanon: "github.com/bob/sero-web",
		},
		{
			raw:       "git@github.com:bob/sero-web.git",
			wantURL:   "git@github.com:bob/sero-web.git",
			wantCanon: "github.com/bob/sero-web",
		},
		{
			raw:       "ssh://git@github.com/bob/sero-web.git",
			wantURL:   "ssh://git@github.com/bob/sero-web.git",
			wantCanon: "github.com/bob/sero-web",
		},
		{
			raw:       "file:///tmp/repos/sero-web.git",
			wantURL:   "file:///tmp/repos/sero-web.git",
			wantCanon: "file:///tmp/repos/sero-web",
		},
	}

	for _, tc := range urlCases {
		t.Run(tc.raw, func(t *testing.T) {
			gotURL, err := NormalizeGitURL(tc.raw)
			require.NoError(t, err)
			assert.Equal(t, tc.wantURL, gotURL)

			gotCanon, err := CanonicalPackagePath(tc.raw)
			require.NoError(t, err)
			assert.Equal(t, tc.wantCanon, gotCanon)
		})
	}

	invalidURLs := []string{
		"",
		"   ",
		"github.com/bob/sero web",
		"justname",
		"nohost/repo",
		"https://",
		"github.com/bob/../evil",
	}
	for _, raw := range invalidURLs {
		t.Run("invalid_"+raw, func(t *testing.T) {
			_, err := NormalizeGitURL(raw)
			require.Error(t, err)
		})
	}
}

func TestValidatePackageNameAndManifestURI(t *testing.T) {
	for _, valid := range []string{"app", "my_app", "sero-chore", "_priv", "Tool2"} {
		assert.NoError(t, ValidatePackageName(valid), "name=%q", valid)
	}
	for _, invalid := range []string{"", "core", "Nil", "true", "false", "2fa", "-flag", "foo.bar", "a/b", "my app", "foo?"} {
		assert.Error(t, ValidatePackageName(invalid), "name=%q", invalid)
	}

	for _, valid := range []string{
		"https://github.com/alice/sero-chore",
		"https://github.com/alice/sero-chore/v2",
		"https://git.internal.example/team/pkg",
	} {
		assert.NoError(t, ValidateManifestURI(valid), "uri=%q", valid)
	}
	for _, invalid := range []string{
		"",
		"http://github.com/alice/sero-chore",
		"github.com/alice/sero-chore",
		"file:///tmp/repo",
		"git@github.com:alice/sero-chore",
		"https://github.com",
		"https://github.com/",
		"https://github.com/alice/repo/",
		"https://user:pass@github.com/alice/repo",
		"https://github.com/alice/repo?x=1",
		"https://github.com/alice/repo#frag",
		"https://github.com/alice/../repo",
		"https://github.com/alice/repo name",
	} {
		assert.Error(t, ValidateManifestURI(invalid), "uri=%q", invalid)
	}

	got, err := DeriveNameFromURI("https://github.com/alice/sero-chore")
	require.NoError(t, err)
	assert.Equal(t, "sero-chore", got)

	gotV2, err := DeriveNameFromURI("https://github.com/alice/chore/v2")
	require.NoError(t, err)
	assert.Equal(t, "chore", gotV2)

	_, err = DeriveNameFromURI("https://github.com/alice/2fa")
	require.Error(t, err)
}

func TestBinDirAndAppsRoot(t *testing.T) {
	home, err := os.UserHomeDir()
	require.NoError(t, err)

	binDir, err := BinDir()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, ".local", "bin"), binDir)

	appsRoot, err := AppsRoot()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, ".local", "share", "sero", "apps"), appsRoot)
}

func TestPackageLayoutHelpers(t *testing.T) {
	pkgRoot := t.TempDir()
	srcSub := filepath.Join(pkgRoot, SrcDir, "web")
	scriptsDir := filepath.Join(pkgRoot, "scripts")
	require.NoError(t, os.MkdirAll(srcSub, 0o755))
	require.NoError(t, os.MkdirAll(scriptsDir, 0o755))

	mainFile := filepath.Join(pkgRoot, MainFile)
	choresFile := filepath.Join(pkgRoot, "chores.sr")
	scriptFile := filepath.Join(scriptsDir, "release.sr")
	srcRootFile := filepath.Join(pkgRoot, SrcDir, "lib.sr")
	srcSubFile := filepath.Join(srcSub, "router.sr")
	srcSubMainFile := filepath.Join(srcSub, "main.sr")
	srcTestFile := filepath.Join(srcSub, "router_test.sr")
	rootTestFile := filepath.Join(pkgRoot, "smoke_test.sr")

	assert.True(t, IsPackageMainFile(mainFile, pkgRoot))
	assert.False(t, IsPackageMainFile(srcSubMainFile, pkgRoot))
	assert.False(t, IsPackageMainFile(choresFile, pkgRoot))

	assert.True(t, IsWithinSrc(srcRootFile, pkgRoot))
	assert.True(t, IsWithinSrc(srcSubFile, pkgRoot))
	assert.True(t, IsWithinSrc(srcSubMainFile, pkgRoot))
	assert.False(t, IsWithinSrc(mainFile, pkgRoot))
	assert.False(t, IsWithinSrc(choresFile, pkgRoot))
	assert.False(t, IsWithinSrc(scriptFile, pkgRoot))

	// Dev-scope rules: root main.sr and non-test files inside src/ are runtime-only;
	// *_test.sr anywhere and any other .sr outside src/ have dev_deps enabled.
	assert.False(t, IsDevScopeFile(mainFile, pkgRoot))
	assert.False(t, IsDevScopeFile(srcRootFile, pkgRoot))
	assert.False(t, IsDevScopeFile(srcSubFile, pkgRoot))
	assert.False(t, IsDevScopeFile(srcSubMainFile, pkgRoot))

	assert.True(t, IsDevScopeFile(choresFile, pkgRoot))
	assert.True(t, IsDevScopeFile(scriptFile, pkgRoot))
	assert.True(t, IsDevScopeFile(srcTestFile, pkgRoot))
	assert.True(t, IsDevScopeFile(rootTestFile, pkgRoot))
}
