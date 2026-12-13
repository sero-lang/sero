package pkgmgr

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeRemoteSource struct {
	// manifests maps "<canonical>@<version-or-rev>" or "<gitURL>@<version-or-rev>" to manifest XDN text.
	manifests map[string]string
}

func (f *fakeRemoteSource) LoadRemoteManifest(canonicalPath, gitURL, version, rev string) (*Manifest, string, error) {
	ref := version
	if ref == "" {
		ref = rev
	}
	if src, ok := f.manifests[gitURL+"@"+ref]; ok {
		m, err := ParseManifest(src, canonicalPath+"@"+ref+"/"+ManifestFile)
		return m, "", err
	}
	if src, ok := f.manifests[canonicalPath+"@"+ref]; ok {
		m, err := ParseManifest(src, canonicalPath+"@"+ref+"/"+ManifestFile)
		return m, "", err
	}
	return nil, "", fmt.Errorf("missing fake manifest for %s (%s) @ %s", canonicalPath, gitURL, ref)
}

func mustParseManifest(t *testing.T, src string) *Manifest {
	t.Helper()
	m, err := ParseManifest(src, ManifestFile)
	require.NoError(t, err)
	return m
}

func writePkg(t *testing.T, dir, manifestSrc string) string {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ManifestFile), []byte(manifestSrc), 0o644))
	return dir
}

func TestResolveGraphMVSDiamondAndPruning(t *testing.T) {
	t.Run("selects highest compatible version across diamond (v1.x and v0.x)", func(t *testing.T) {
		root := mustParseManifest(t, `package "github.com/alice/app"
deps
    a {:git "github.com/org/a" :version "v1.0.0"}
    b {:git "github.com/org/b" :version "v1.0.0"}
`)
		remote := &fakeRemoteSource{manifests: map[string]string{
			"github.com/org/a@v1.0.0": `package "github.com/org/a"
deps
    c {:git "github.com/org/c" :version "v1.1.0"}
    z {:git "github.com/org/z" :version "v0.1.0"}
`,
			"github.com/org/b@v1.0.0": `package "github.com/org/b"
deps
    c {:git "github.com/org/c" :version "v1.3.0"}
    z {:git "github.com/org/z" :version "v0.4.2"}
`,
			"github.com/org/c@v1.1.0": `package "github.com/org/c"`,
			"github.com/org/c@v1.3.0": `package "github.com/org/c"`,
			"github.com/org/z@v0.1.0": `package "github.com/org/z"`,
			"github.com/org/z@v0.4.2": `package "github.com/org/z"`,
		}}

		g, err := ResolveGraph("", root, ResolveOptions{RemoteSource: remote})
		require.NoError(t, err)
		assert.Equal(t, []string{
			"github.com/org/a",
			"github.com/org/b",
			"github.com/org/c",
			"github.com/org/z",
		}, g.Order)
		assert.Equal(t, "v1.3.0", g.Packages["github.com/org/c"].Version)
		assert.Equal(t, "v0.4.2", g.Packages["github.com/org/z"].Version)
		assert.Equal(t, "github.com/org/c", g.Packages["github.com/org/a"].AliasToCanonical["c"])
		assert.Equal(t, "github.com/org/c", g.Packages["github.com/org/b"].AliasToCanonical["c"])
	})

	t.Run("MVS upgrade prunes dropped transitive deps and resets stale floors", func(t *testing.T) {
		// a -> c@v1.0.0 -> {d@v1.1.0, legacy@v1.0.0 -> d@v1.5.0}
		// b -> c@v1.2.0 -> {d@v1.1.0} (drops legacy!)
		// Expected: c=v1.2.0, d=v1.1.0, legacy pruned completely.
		root := mustParseManifest(t, `package "github.com/alice/app"
deps
    a {:git "github.com/org/a" :version "v1.0.0"}
    b {:git "github.com/org/b" :version "v1.0.0"}
`)
		remote := &fakeRemoteSource{manifests: map[string]string{
			"github.com/org/a@v1.0.0": `package "github.com/org/a"
deps
    c {:git "github.com/org/c" :version "v1.0.0"}
`,
			"github.com/org/b@v1.0.0": `package "github.com/org/b"
deps
    c {:git "github.com/org/c" :version "v1.2.0"}
`,
			"github.com/org/c@v1.0.0": `package "github.com/org/c"
deps
    d      {:git "github.com/org/d" :version "v1.1.0"}
    legacy {:git "github.com/org/legacy" :version "v1.0.0"}
`,
			"github.com/org/legacy@v1.0.0": `package "github.com/org/legacy"
deps
    d {:git "github.com/org/d" :version "v1.5.0"}
`,
			"github.com/org/c@v1.2.0": `package "github.com/org/c"
deps
    d {:git "github.com/org/d" :version "v1.1.0"}
`,
			"github.com/org/d@v1.1.0": `package "github.com/org/d"`,
			"github.com/org/d@v1.5.0": `package "github.com/org/d"`,
		}}

		g, err := ResolveGraph("", root, ResolveOptions{RemoteSource: remote})
		require.NoError(t, err)
		assert.Nil(t, g.Packages["github.com/org/legacy"])
		assert.Equal(t, "v1.2.0", g.Packages["github.com/org/c"].Version)
		assert.Equal(t, "v1.1.0", g.Packages["github.com/org/d"].Version)
	})
}

func TestResolveGraphConflicts(t *testing.T) {
	t.Run("rejects incompatible major versions on same package path", func(t *testing.T) {
		root := mustParseManifest(t, `package "github.com/alice/app"
deps
    a {:git "github.com/org/a" :version "v1.0.0"}
    b {:git "github.com/org/b" :version "v1.0.0"}
`)
		remote := &fakeRemoteSource{manifests: map[string]string{
			"github.com/org/a@v1.0.0": `package "github.com/org/a"
deps
    c {:git "github.com/org/c" :version "v1.2.0"}
`,
			"github.com/org/b@v1.0.0": `package "github.com/org/b"
deps
    c {:git "github.com/org/c" :version "v2.0.0"}
`,
			"github.com/org/c@v1.2.0": `package "github.com/org/c"`,
			"github.com/org/c@v2.0.0": `package "github.com/org/c"`,
		}}

		_, err := ResolveGraph("", root, ResolveOptions{RemoteSource: remote})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "incompatible major versions")
		assert.Contains(t, err.Error(), "github.com/org/c/v2")
	})

	t.Run("rejects conflicting transitive :rev pins", func(t *testing.T) {
		root := mustParseManifest(t, `package "github.com/alice/app"
deps
    a {:git "github.com/org/a" :version "v1.0.0"}
    b {:git "github.com/org/b" :version "v1.0.0"}
`)
		remote := &fakeRemoteSource{manifests: map[string]string{
			"github.com/org/a@v1.0.0": `package "github.com/org/a"
deps
    c {:git "github.com/org/c" :rev "1111111"}
`,
			"github.com/org/b@v1.0.0": `package "github.com/org/b"
deps
    c {:git "github.com/org/c" :rev "2222222"}
`,
			"github.com/org/c@1111111": `package "github.com/org/c"`,
			"github.com/org/c@2222222": `package "github.com/org/c"`,
		}}

		_, err := ResolveGraph("", root, ResolveOptions{RemoteSource: remote})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "conflicting :rev pins")
	})

	t.Run("reconciles short and full matching SHA prefix", func(t *testing.T) {
		root := mustParseManifest(t, `package "github.com/alice/app"
deps
    a {:git "github.com/org/a" :version "v1.0.0"}
    b {:git "github.com/org/b" :version "v1.0.0"}
`)
		fullSHA := "a1b2c3d4e5f6789012345678901234567890abcd"
		remote := &fakeRemoteSource{manifests: map[string]string{
			"github.com/org/a@v1.0.0": `package "github.com/org/a"
deps
    c {:git "github.com/org/c" :rev "a1b2c3d"}
`,
			"github.com/org/b@v1.0.0": `package "github.com/org/b"
deps
    c {:git "github.com/org/c" :rev "` + fullSHA + `"}
`,
			"github.com/org/c@a1b2c3d":    `package "github.com/org/c"`,
			"github.com/org/c@" + fullSHA: `package "github.com/org/c"`,
		}}

		g, err := ResolveGraph("", root, ResolveOptions{RemoteSource: remote})
		require.NoError(t, err)
		assert.Equal(t, fullSHA, g.Packages["github.com/org/c"].Rev)
	})

	t.Run("rejects mixed transitive :version and :rev unless pinned by root", func(t *testing.T) {
		remote := &fakeRemoteSource{manifests: map[string]string{
			"github.com/org/a@v1.0.0": `package "github.com/org/a"
deps
    c {:git "github.com/org/c" :version "v1.0.0"}
`,
			"github.com/org/b@v1.0.0": `package "github.com/org/b"
deps
    c {:git "github.com/org/c" :rev "abcdef1"}
`,
			"github.com/org/c@v1.0.0":  `package "github.com/org/c"`,
			"github.com/org/c@abcdef1": `package "github.com/org/c"`,
		}}

		unpinnedRoot := mustParseManifest(t, `package "github.com/alice/app"
deps
    a {:git "github.com/org/a" :version "v1.0.0"}
    b {:git "github.com/org/b" :version "v1.0.0"}
`)
		_, err := ResolveGraph("", unpinnedRoot, ResolveOptions{RemoteSource: remote})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "conflicting :version and :rev")

		// Pinning :rev directly in root resolves the conflict cleanly.
		pinnedRoot := mustParseManifest(t, `package "github.com/alice/app"
deps
    a {:git "github.com/org/a" :version "v1.0.0"}
    b {:git "github.com/org/b" :version "v1.0.0"}
    c {:git "github.com/org/c" :rev "abcdef1"}
`)
		g, err := ResolveGraph("", pinnedRoot, ResolveOptions{RemoteSource: remote})
		require.NoError(t, err)
		assert.Equal(t, "abcdef1", g.Packages["github.com/org/c"].Rev)
		assert.Equal(t, "", g.Packages["github.com/org/c"].Version)
	})
}

func TestResolveGraphReplaceAndLocalPaths(t *testing.T) {
	t.Run("applies root replace by direct alias (local path), transitive canonical path (local path), and git fork", func(t *testing.T) {
		ws := t.TempDir()
		appDir := filepath.Join(ws, "app")
		webLocalDir := writePkg(t, filepath.Join(ws, "sero-web"), `package "github.com/bob/sero-web"
deps
    util {:git "github.com/carol/sero-util" :version "v1.0.0"}
    fork {:git "github.com/carol/sero-fork" :version "v1.0.0"}
`)
		utilLocalDir := writePkg(t, filepath.Join(ws, "sero-util"), `package "github.com/carol/sero-util"
; Non-root replace should be ignored with a warning.
replace
    "github.com/carol/sero-fork" "../ignored"
`)
		rootSrc := `package "github.com/alice/app"
deps
    web {:git "github.com/bob/sero-web" :version "v0.2.1"}

replace
    web "../sero-web"
    "github.com/carol/sero-util" {:path "../sero-util"}
    "github.com/carol/sero-fork" {:git "github.com/alice/sero-fork-patched" :rev "9876543"}
`
		writePkg(t, appDir, rootSrc)
		rootManifest, err := LoadManifest(appDir)
		require.NoError(t, err)

		remote := &fakeRemoteSource{manifests: map[string]string{
			"https://github.com/alice/sero-fork-patched.git@9876543": `package "github.com/carol/sero-fork"`,
		}}

		g, err := ResolveGraph(appDir, rootManifest, ResolveOptions{RemoteSource: remote})
		require.NoError(t, err)

		webPkg := g.Packages["github.com/bob/sero-web"]
		require.NotNil(t, webPkg)
		assert.True(t, webPkg.IsLocal)
		assert.True(t, webPkg.Replaced)
		assert.Equal(t, webLocalDir, webPkg.Dir)

		utilPkg := g.Packages["github.com/carol/sero-util"]
		require.NotNil(t, utilPkg)
		assert.True(t, utilPkg.IsLocal)
		assert.True(t, utilPkg.Replaced)
		assert.Equal(t, utilLocalDir, utilPkg.Dir)

		forkPkg := g.Packages["github.com/carol/sero-fork"]
		require.NotNil(t, forkPkg)
		assert.False(t, forkPkg.IsLocal)
		assert.True(t, forkPkg.Replaced)
		assert.Equal(t, "https://github.com/alice/sero-fork-patched.git", forkPkg.GitURL)
		assert.Equal(t, "9876543", forkPkg.Rev)

		require.Len(t, g.Warnings, 1)
		assert.Contains(t, g.Warnings[0], "ignoring replace rules in non-root package")
	})

	t.Run("rejects unknown replace alias and duplicate replace targeting same canonical package", func(t *testing.T) {
		badAlias := mustParseManifest(t, `package "app"
replace
    ghost "../ghost"
`)
		_, err := ResolveGraph(t.TempDir(), badAlias, ResolveOptions{})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not match any direct dependency")

		dupTarget := mustParseManifest(t, `package "app"
deps
    web {:git "github.com/bob/sero-web" :version "v0.1.0"}
replace
    web "../w1"
    "github.com/bob/sero-web" "../w2"
`)
		_, err = ResolveGraph(t.TempDir(), dupTarget, ResolveOptions{})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "duplicate replace rule targeting package")
	})

	t.Run("rejects :path dependency inside remote package", func(t *testing.T) {
		root := mustParseManifest(t, `package "app"
deps
    lib {:git "github.com/org/lib" :version "v0.1.0"}
`)
		remote := &fakeRemoteSource{manifests: map[string]string{
			"github.com/org/lib@v0.1.0": `package "github.com/org/lib"
deps
    secret {:path "../host_secret"}
`,
		}}

		_, err := ResolveGraph("", root, ResolveOptions{RemoteSource: remote})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "remote package")
		assert.Contains(t, err.Error(), ":path")
	})
}

func TestResolveGraphDevDepsIsolation(t *testing.T) {
	root := mustParseManifest(t, `package "github.com/alice/app"
deps
    lib {:git "github.com/org/lib" :version "v1.0.0"}
dev_deps
    mock {:git "github.com/org/mock" :version "v0.1.0"}
`)
	remote := &fakeRemoteSource{manifests: map[string]string{
		"github.com/org/lib@v1.0.0": `package "github.com/org/lib"
dev_deps
    never_loaded {:git "github.com/org/missing" :version "v9.9.9"}
`,
		"github.com/org/mock@v0.1.0": `package "github.com/org/mock"`,
	}}

	// Without IncludeDevDeps (sero run): mock is not loaded.
	runGraph, err := ResolveGraph("", root, ResolveOptions{IncludeDevDeps: false, RemoteSource: remote})
	require.NoError(t, err)
	assert.Equal(t, []string{"github.com/org/lib"}, runGraph.Order)
	assert.NotContains(t, runGraph.Root.AliasToCanonical, "mock")

	// With IncludeDevDeps (sero test / REPL): root dev_deps loaded, transitive dev_deps never loaded.
	testGraph, err := ResolveGraph("", root, ResolveOptions{IncludeDevDeps: true, RemoteSource: remote})
	require.NoError(t, err)
	assert.Equal(t, []string{"github.com/org/lib", "github.com/org/mock"}, testGraph.Order)
	assert.Equal(t, "github.com/org/mock", testGraph.Root.AliasToCanonical["mock"])
	assert.True(t, testGraph.Root.DevAliases["mock"])
	assert.False(t, testGraph.Root.DevAliases["lib"])
}

func TestResolveGraphCycleDetection(t *testing.T) {
	t.Run("detects remote transitive cycle", func(t *testing.T) {
		root := mustParseManifest(t, `package "github.com/alice/app"
deps
    a {:git "github.com/org/a" :version "v1.0.0"}
`)
		remote := &fakeRemoteSource{manifests: map[string]string{
			"github.com/org/a@v1.0.0": `package "github.com/org/a"
deps
    b {:git "github.com/org/b" :version "v1.0.0"}
`,
			"github.com/org/b@v1.0.0": `package "github.com/org/b"
deps
    a {:git "github.com/org/a" :version "v1.0.0"}
`,
		}}

		_, err := ResolveGraph("", root, ResolveOptions{RemoteSource: remote})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "package dependency cycle detected")
		assert.Contains(t, err.Error(), "github.com/org/a -> github.com/org/b -> github.com/org/a")
	})

	t.Run("detects local :path cycle back to root", func(t *testing.T) {
		ws := t.TempDir()
		appDir := writePkg(t, filepath.Join(ws, "app"), `package "my_app"
deps
    helper {:path "../helper"}
`)
		writePkg(t, filepath.Join(ws, "helper"), `package "my_helper"
deps
    back {:path "../app"}
`)
		rootManifest, err := LoadManifest(appDir)
		require.NoError(t, err)

		_, err = ResolveGraph(appDir, rootManifest, ResolveOptions{})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "package dependency cycle detected")
		assert.Contains(t, err.Error(), "my_app -> my_helper -> my_app")
	})
}
