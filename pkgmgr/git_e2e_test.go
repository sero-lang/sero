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

func runGitTest(t *testing.T, dir string, args ...string) string {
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
	require.NoError(t, err, "git %v failed in %s:\n%s", args, dir, string(out))
	return strings.TrimSpace(string(out))
}

type testGitRepo struct {
	bareDir string
	workDir string
	url     string
	canon   string
}

func newTestBareRepo(t *testing.T, baseDir, name string) *testGitRepo {
	t.Helper()
	bareDir := filepath.Join(baseDir, name+".git")
	workDir := filepath.Join(baseDir, name+"-work")
	require.NoError(t, os.MkdirAll(bareDir, 0o755))
	require.NoError(t, os.MkdirAll(workDir, 0o755))

	runGitTest(t, bareDir, "init", "--bare", "-q")
	runGitTest(t, workDir, "init", "-q")
	runGitTest(t, workDir, "remote", "add", "origin", "file://"+bareDir)

	gitURL := "file://" + bareDir
	canon, err := CanonicalPackagePath(gitURL)
	require.NoError(t, err)
	return &testGitRepo{
		bareDir: bareDir,
		workDir: workDir,
		url:     gitURL,
		canon:   canon,
	}
}

func (r *testGitRepo) commitFiles(t *testing.T, msg string, files map[string]string) string {
	t.Helper()
	for rel, content := range files {
		full := filepath.Join(r.workDir, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
	}
	runGitTest(t, r.workDir, "add", "-A")
	runGitTest(t, r.workDir, "commit", "-q", "-m", msg)
	sha := runGitTest(t, r.workDir, "rev-parse", "HEAD")
	runGitTest(t, r.workDir, "push", "-q", "origin", "HEAD")
	return sha
}

func (r *testGitRepo) tag(t *testing.T, name string, annotated bool) {
	t.Helper()
	if annotated {
		runGitTest(t, r.workDir, "tag", "-a", name, "-m", "release "+name)
	} else {
		runGitTest(t, r.workDir, "tag", name)
	}
	runGitTest(t, r.workDir, "push", "-q", "origin", "refs/tags/"+name)
}

func TestHashDirDeterminism(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()

	for _, d := range []string{dirA, dirB} {
		require.NoError(t, os.MkdirAll(filepath.Join(d, "sub"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(d, "pkg.xdn"), []byte("name \"a\"\n"), 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(d, "sub", "mod.sr"), []byte("let x 1\n"), 0o644))
	}
	// .git directory must be ignored by HashDir.
	require.NoError(t, os.MkdirAll(filepath.Join(dirA, ".git"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dirA, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644))

	hashA, err := HashDir(dirA)
	require.NoError(t, err)
	hashB, err := HashDir(dirB)
	require.NoError(t, err)
	assert.True(t, IsValidSHA256(hashA))
	assert.Equal(t, hashA, hashB)

	// Changing executable mode bit changes hash.
	require.NoError(t, os.Chmod(filepath.Join(dirB, "sub", "mod.sr"), 0o755))
	hashExec, err := HashDir(dirB)
	require.NoError(t, err)
	assert.NotEqual(t, hashA, hashExec)

	// Changing content changes hash.
	require.NoError(t, os.Chmod(filepath.Join(dirB, "sub", "mod.sr"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dirB, "sub", "mod.sr"), []byte("let x 2\n"), 0o644))
	hashDiff, err := HashDir(dirB)
	require.NoError(t, err)
	assert.NotEqual(t, hashA, hashDiff)
}

func TestSplitRepoTarget(t *testing.T) {
	cases := []struct {
		in       string
		wantRepo string
		wantRef  string
	}{
		{"github.com/bob/sero-web@v0.2.1", "github.com/bob/sero-web", "v0.2.1"},
		{"github.com/bob/sero-web@a1b2c3d", "github.com/bob/sero-web", "a1b2c3d"},
		{"github.com/bob/sero-web@latest", "github.com/bob/sero-web", "latest"},
		{"github.com/bob/sero-web", "github.com/bob/sero-web", ""},
		{"https://github.com/bob/sero-web.git@v1.0.0", "https://github.com/bob/sero-web.git", "v1.0.0"},
		{"git@github.com:bob/sero-web@v0.1.0", "git@github.com:bob/sero-web", "v0.1.0"},
		{"git@github.com:bob/sero-web", "git@github.com:bob/sero-web", ""},
		{"file:///tmp/repo.git@v0.1.0", "file:///tmp/repo.git", "v0.1.0"},
		{"file:///tmp/repo.git", "file:///tmp/repo.git", ""},
	}
	for _, tc := range cases {
		repo, ref := splitRepoTarget(tc.in)
		assert.Equal(t, tc.wantRepo, repo, "in=%s", tc.in)
		assert.Equal(t, tc.wantRef, ref, "in=%s", tc.in)
	}
}

func TestGitFetcherSyncUpdateRemoveAndOfflineVerification(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}

	ws := t.TempDir()
	cacheDir := filepath.Join(ws, "cache")
	t.Setenv(EnvCacheDir, cacheDir)

	reposDir := filepath.Join(ws, "repos")

	// 1. Create `leaf` repo with annotated v0.1.0, lightweight v0.2.0, and incompatible v2.0.0.
	leaf := newTestBareRepo(t, reposDir, "leaf")
	leafRev1 := leaf.commitFiles(t, "v0.1.0", map[string]string{
		ManifestFile: "name \"leaf\"\n",
		"leaf.sr":    "let version \"v0.1.0\"\n",
	})
	leaf.tag(t, "v0.1.0", true)

	leafRev2 := leaf.commitFiles(t, "v0.2.0", map[string]string{
		ManifestFile: "name \"leaf\"\n",
		"leaf.sr":    "let version \"v0.2.0\"\n",
	})
	leaf.tag(t, "v0.2.0", false)

	leaf.commitFiles(t, "v2.0.0", map[string]string{
		ManifestFile: "name \"leaf\"\n",
		"leaf.sr":    "let version \"v2.0.0\"\n",
	})
	leaf.tag(t, "v2.0.0", false)

	// 2. Create `mid_a@v0.1.0` (requires leaf@v0.1.0) and `mid_b@v0.1.0` (requires leaf@v0.2.0) for diamond MVS.
	midA := newTestBareRepo(t, reposDir, "mid_a")
	midA.commitFiles(t, "v0.1.0", map[string]string{
		ManifestFile: "name \"mid_a\"\ndeps\n    leaf {:git \"" + leaf.url + "\" :version \"v0.1.0\"}\n",
		"a.sr":       "import leaf\nlet a_ver leaf/version\n",
	})
	midA.tag(t, "v0.1.0", false)

	midB := newTestBareRepo(t, reposDir, "mid_b")
	midB.commitFiles(t, "v0.1.0", map[string]string{
		ManifestFile: "name \"mid_b\"\ndeps\n    leaf {:git \"" + leaf.url + "\" :version \"v0.2.0\"}\n",
		"b.sr":       "import leaf\nlet b_ver leaf/version\n",
	})
	midB.tag(t, "v0.1.0", true)

	// 3. Create an untagged repo (for HEAD resolution and short-SHA pin testing).
	untagged := newTestBareRepo(t, reposDir, "untagged")
	untaggedHead := untagged.commitFiles(t, "initial", map[string]string{
		ManifestFile: "name \"untagged_pkg\"\n",
		"u.sr":       "let tag \"from-head\"\n",
	})

	// 4. Create a local sibling package for `--path`.
	localUtil := filepath.Join(ws, "local_util")
	require.NoError(t, os.MkdirAll(localUtil, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(localUtil, ManifestFile), []byte("name \"local_util\"\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(localUtil, "u.sr"), []byte("let n 1\n"), 0o644))

	// 5. Initialize app via `sero pkg init` with name + optional https:// uri.
	appDir := filepath.Join(ws, "myapp")
	require.NoError(t, os.MkdirAll(appDir, 0o755))

	var stdout, stderr bytes.Buffer
	code := RunCLIInDir(appDir, []string{"init", "myapp", "--uri", "https://github.com/alice/myapp"}, &stdout, &stderr)
	require.Equal(t, 0, code, "stderr: %s", stderr.String())
	assert.Contains(t, stdout.String(), "Initialized pkg.xdn for myapp (https://github.com/alice/myapp)")

	// Duplicate init must fail cleanly.
	stdout.Reset()
	stderr.Reset()
	assert.Equal(t, 1, RunCLIInDir(appDir, []string{"init"}, &stdout, &stderr))
	assert.Contains(t, stderr.String(), "already exists")

	// 6. Add leaf@v0.1.0 WITHOUT explicit alias -> uses manifest `name` ("leaf").
	stdout.Reset()
	stderr.Reset()
	code = RunCLIInDir(appDir, []string{"add", leaf.url + "@v0.1.0"}, &stdout, &stderr)
	require.Equal(t, 0, code, "stderr: %s", stderr.String())
	assert.Contains(t, stdout.String(), "Added leaf")

	lf, err := LoadLockfile(appDir)
	require.NoError(t, err)
	lockedLeaf, found := lf.Find(leaf.canon)
	require.True(t, found)
	assert.Equal(t, "v0.1.0", lockedLeaf.Version)
	assert.Equal(t, leafRev1, lockedLeaf.Rev)
	assert.True(t, IsValidSHA256(lockedLeaf.SHA256))

	// Verify `.git` was stripped from the materialized cache directory.
	cachedLeafDir := CacheDirFor(filepath.Join(cacheDir, "pkg"), leaf.canon, "v0.1.0", leafRev1)
	_, gitStatErr := os.Stat(filepath.Join(cachedLeafDir, ".git"))
	assert.True(t, os.IsNotExist(gitStatErr), ".git directory must be stripped from cache")

	// 7. Update leaf: bumps v0.1.0 -> v0.2.0 and must NOT jump across major series to v2.0.0.
	stdout.Reset()
	stderr.Reset()
	code = RunCLIInDir(appDir, []string{"update", "leaf"}, &stdout, &stderr)
	require.Equal(t, 0, code, "stderr: %s", stderr.String())
	assert.Contains(t, stdout.String(), "Updated leaf: v0.1.0 -> v0.2.0")

	mAfterUpdate, err := LoadManifest(appDir)
	require.NoError(t, err)
	depLeaf, _, found := mAfterUpdate.FindDep("leaf", false)
	require.True(t, found)
	assert.Equal(t, "v0.2.0", depLeaf.Version)

	lf, err = LoadLockfile(appDir)
	require.NoError(t, err)
	lockedLeaf, found = lf.Find(leaf.canon)
	require.True(t, found)
	assert.Equal(t, "v0.2.0", lockedLeaf.Version)
	assert.Equal(t, leafRev2, lockedLeaf.Rev)

	// Re-running update reports already up to date (still ignores v2.0.0).
	stdout.Reset()
	stderr.Reset()
	code = RunCLIInDir(appDir, []string{"update"}, &stdout, &stderr)
	require.Equal(t, 0, code, "stderr: %s", stderr.String())
	assert.Contains(t, stdout.String(), "already up to date")

	// 8. Add diamond deps (mid_a with explicit alias, mid_b with explicit alias),
	//    untagged repo (default alias from pkg.xdn name "untagged_pkg" via @latest),
	//    short-rev dev dep (explicit alias), and local --path dep (default alias "local_util").
	stdout.Reset()
	stderr.Reset()
	require.Equal(t, 0, RunCLIInDir(appDir, []string{"add", "ma", midA.url}, &stdout, &stderr), "stderr: %s", stderr.String())
	stdout.Reset()
	stderr.Reset()
	require.Equal(t, 0, RunCLIInDir(appDir, []string{"add", "mb", midB.url + "@v0.1.0"}, &stdout, &stderr), "stderr: %s", stderr.String())
	stdout.Reset()
	stderr.Reset()
	require.Equal(t, 0, RunCLIInDir(appDir, []string{"add", untagged.url + "@latest"}, &stdout, &stderr), "stderr: %s", stderr.String())
	assert.Contains(t, stdout.String(), "Added untagged_pkg")
	stdout.Reset()
	stderr.Reset()
	require.Equal(t, 0, RunCLIInDir(appDir, []string{"add", "devut", untagged.url + "@" + untaggedHead[:7], "--dev"}, &stdout, &stderr), "stderr: %s", stderr.String())
	stdout.Reset()
	stderr.Reset()
	require.Equal(t, 0, RunCLIInDir(appDir, []string{"add", "--path", "../local_util"}, &stdout, &stderr), "stderr: %s", stderr.String())
	assert.Contains(t, stdout.String(), "Added local_util")

	// 9. `sero pkg list` works strictly offline and shows all resolved packages.
	stdout.Reset()
	stderr.Reset()
	code = RunCLIInDir(appDir, []string{"list"}, &stdout, &stderr)
	require.Equal(t, 0, code, "stderr: %s", stderr.String())
	assert.Contains(t, stdout.String(), "name myapp")
	assert.Contains(t, stdout.String(), "uri https://github.com/alice/myapp")
	assert.Contains(t, stdout.String(), leaf.canon+" v0.2.0")
	assert.Contains(t, stdout.String(), "local_util")
	assert.Contains(t, stdout.String(), untaggedHead)

	// 10. Tamper detection + automatic repair via `sero pkg sync`.
	cachedLeafV2 := CacheDirFor(filepath.Join(cacheDir, "pkg"), leaf.canon, "v0.2.0", leafRev2)
	leafSrcPath := filepath.Join(cachedLeafV2, "leaf.sr")
	require.NoError(t, os.WriteFile(leafSrcPath, []byte("let version \"TAMPERED\"\n"), 0o644))

	mCur, err := LoadManifest(appDir)
	require.NoError(t, err)
	_, err = ResolveGraph(appDir, mCur, ResolveOptions{
		IncludeDevDeps: true,
		RemoteSource:   NewOfflineManifestSource(appDir),
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "checksum mismatch")
	assert.Contains(t, err.Error(), "run 'sero pkg sync'")

	// `sero pkg sync` detects the mismatch against pkg.lock.xdn and repairs the cached directory!
	stdout.Reset()
	stderr.Reset()
	code = RunCLIInDir(appDir, []string{"sync"}, &stdout, &stderr)
	require.Equal(t, 0, code, "stderr: %s", stderr.String())
	assert.Contains(t, stdout.String(), "Synced 4 package(s) into pkg.lock.xdn")

	// Offline resolution succeeds again, even AFTER deleting all upstream bare git repos!
	require.NoError(t, os.RemoveAll(reposDir))
	gOffline, err := ResolveGraph(appDir, mCur, ResolveOptions{
		IncludeDevDeps: true,
		RemoteSource:   NewOfflineManifestSource(appDir),
	})
	require.NoError(t, err)
	assert.Equal(t, "v0.2.0", gOffline.Packages[leaf.canon].Version)

	// Missing lockfile fails offline with clear hint.
	lockPath := filepath.Join(appDir, LockFile)
	lockBytes, err := os.ReadFile(lockPath)
	require.NoError(t, err)
	require.NoError(t, os.Remove(lockPath))
	_, err = ResolveGraph(appDir, mCur, ResolveOptions{
		IncludeDevDeps: false,
		RemoteSource:   NewOfflineManifestSource(appDir),
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing pkg.lock.xdn")
	assert.Contains(t, err.Error(), "run 'sero pkg sync'")
	require.NoError(t, os.WriteFile(lockPath, lockBytes, 0o644))

	// 11. Removing all remote deps deletes pkg.lock.xdn (local-only project needs no lockfile).
	for _, alias := range []string{"leaf", "ma", "mb", "untagged_pkg", "devut"} {
		stdout.Reset()
		stderr.Reset()
		code = RunCLIInDir(appDir, []string{"remove", alias}, &stdout, &stderr)
		require.Equal(t, 0, code, "remove %s failed: %s", alias, stderr.String())
	}
	_, lockStatErr := os.Stat(lockPath)
	assert.True(t, os.IsNotExist(lockStatErr), "pkg.lock.xdn should be removed when zero remote deps remain")
}

func TestPkgInitVariants(t *testing.T) {
	t.Run("default local init uses directory basename without uri", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "my_local_tool")
		require.NoError(t, os.MkdirAll(dir, 0o755))

		var stdout, stderr bytes.Buffer
		require.Equal(t, 0, RunCLIInDir(dir, []string{"init"}, &stdout, &stderr), "stderr: %s", stderr.String())
		m, err := LoadManifest(dir)
		require.NoError(t, err)
		assert.Equal(t, "my_local_tool", m.Name)
		assert.Equal(t, "", m.URI)
	})

	t.Run("init with https uri derives default name", func(t *testing.T) {
		dir := t.TempDir()
		var stdout, stderr bytes.Buffer
		require.Equal(t, 0, RunCLIInDir(dir, []string{"init", "https://github.com/alice/sero-chore"}, &stdout, &stderr), "stderr: %s", stderr.String())
		m, err := LoadManifest(dir)
		require.NoError(t, err)
		assert.Equal(t, "sero-chore", m.Name)
		assert.Equal(t, "https://github.com/alice/sero-chore", m.URI)
	})

	t.Run("init rejects non-https uri", func(t *testing.T) {
		dir := t.TempDir()
		var stdout, stderr bytes.Buffer
		assert.Equal(t, 1, RunCLIInDir(dir, []string{"init", "app", "--uri", "http://github.com/alice/app"}, &stdout, &stderr))
		assert.Contains(t, stderr.String(), "must start with \"https://\"")
	})
}

func TestOfflineDiamondConvergenceAndStaleLockRejection(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}

	ws := t.TempDir()
	cacheDir := filepath.Join(ws, "cache")
	t.Setenv(EnvCacheDir, cacheDir)
	reposDir := filepath.Join(ws, "repos")

	leaf := newTestBareRepo(t, reposDir, "leaf")
	leaf.commitFiles(t, "v0.1.0", map[string]string{
		ManifestFile: "name \"leaf\"\n",
		"l.sr":       "let v 1\n",
	})
	leaf.tag(t, "v0.1.0", false)
	leaf.commitFiles(t, "v0.2.0", map[string]string{
		ManifestFile: "name \"leaf\"\n",
		"l.sr":       "let v 2\n",
	})
	leaf.tag(t, "v0.2.0", false)

	midA := newTestBareRepo(t, reposDir, "mid_a")
	midA.commitFiles(t, "v0.1.0", map[string]string{
		ManifestFile: "name \"mid_a\"\ndeps\n    leaf {:git \"" + leaf.url + "\" :version \"v0.1.0\"}\n",
		"a.sr":       "import leaf\nlet x leaf/v\n",
	})
	midA.tag(t, "v0.1.0", false)

	midB := newTestBareRepo(t, reposDir, "mid_b")
	midB.commitFiles(t, "v0.1.0", map[string]string{
		ManifestFile: "name \"mid_b\"\ndeps\n    leaf {:git \"" + leaf.url + "\" :version \"v0.2.0\"}\n",
		"b.sr":       "import leaf\nlet y leaf/v\n",
	})
	midB.tag(t, "v0.1.0", false)

	appDir := filepath.Join(ws, "app")
	require.NoError(t, os.MkdirAll(appDir, 0o755))
	require.NoError(t, WriteManifest(appDir, &Manifest{
		Name: "diamond",
		URI:  "https://github.com/alice/diamond",
		Deps: []DepSpec{
			{Alias: "a", Kind: DepGitVersion, Git: midA.url, Version: "v0.1.0"},
			{Alias: "b", Kind: DepGitVersion, Git: midB.url, Version: "v0.1.0"},
		},
	}))

	_, err := SyncProject(appDir, NewGitFetcher())
	require.NoError(t, err)

	// Delete upstream git repos AND delete intermediate leaf@v0.1.0 from cache so only
	// locked leaf@v0.2.0 exists in cache.
	require.NoError(t, os.RemoveAll(reposDir))
	_ = os.RemoveAll(CacheDirFor(filepath.Join(cacheDir, "pkg"), leaf.canon, "v0.1.0", ""))

	// Offline diamond resolution converges cleanly to locked leaf@v0.2.0.
	m, err := LoadManifest(appDir)
	require.NoError(t, err)
	g, err := ResolveGraph(appDir, m, ResolveOptions{
		IncludeDevDeps: false,
		RemoteSource:   NewOfflineManifestSource(appDir),
	})
	require.NoError(t, err)
	assert.Equal(t, "v0.2.0", g.Packages[leaf.canon].Version)

	// Manually removing `b` from pkg.xdn without re-running `sero pkg sync` leaves a stale
	// lockfile (pkg.xdn now only needs leaf@v0.1.0 while pkg.lock.xdn locks leaf@v0.2.0),
	// which OfflineManifestSource MUST reject cleanly!
	m.Deps = m.Deps[:1]
	_, err = ResolveGraph(appDir, m, ResolveOptions{
		IncludeDevDeps: false,
		RemoteSource:   NewOfflineManifestSource(appDir),
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "lockfile version mismatch")
	assert.Contains(t, err.Error(), "run 'sero pkg sync'")
}
