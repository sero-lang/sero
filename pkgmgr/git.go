package pkgmgr

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// TagRef represents one semver tag discovered on a remote git repository.
type TagRef struct {
	Version Semver
	RawTag  string
	Commit  string // resolved 40-char lowercase commit SHA
}

// FetchedPackage describes a materialized, .git-stripped package tree in the global cache.
type FetchedPackage struct {
	CanonicalPath string
	GitURL        string
	Version       string
	Rev           string // resolved 40-char lowercase commit SHA
	SHA256        string
	Dir           string
}

// GitFetcher shells out to the system `git` binary to query tags/HEAD and
// materialize immutable package trees into the global cache.
type GitFetcher struct {
	GitBin   string // defaults to "git"
	CacheDir string // defaults to CacheRoot()
}

// NewGitFetcher creates a GitFetcher using the system `git` binary and default CacheRoot().
func NewGitFetcher() *GitFetcher {
	return &GitFetcher{GitBin: "git"}
}

func (f *GitFetcher) gitBin() string {
	if f != nil && f.GitBin != "" {
		return f.GitBin
	}
	return "git"
}

func (f *GitFetcher) cacheRoot() (string, error) {
	if f != nil && f.CacheDir != "" {
		return filepath.Clean(f.CacheDir), nil
	}
	return CacheRoot()
}

func (f *GitFetcher) runGit(dir string, args ...string) (string, error) {
	cmd := exec.Command(f.gitBin(), args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg != "" {
			return "", fmt.Errorf("git %s: %s (%w)", strings.Join(args, " "), msg, err)
		}
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return stdout.String(), nil
}

// ListSemverTags queries all remote semver tags via `git ls-remote --tags`
// and returns them sorted in ascending semver order. Annotated tags are peeled
// (`^{}`) to their underlying commit SHA.
func (f *GitFetcher) ListSemverTags(gitURL string) ([]TagRef, error) {
	out, err := f.runGit("", "ls-remote", "--tags", gitURL)
	if err != nil {
		return nil, fmt.Errorf("cannot list tags for %s: %w", gitURL, err)
	}
	return parseLsRemoteTags(out), nil
}

func parseLsRemoteTags(out string) []TagRef {
	rawCommits := make(map[string]string)
	peeledCommits := make(map[string]string)

	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		sha := strings.ToLower(fields[0])
		ref := fields[1]
		if !strings.HasPrefix(ref, "refs/tags/") {
			continue
		}
		tagName := strings.TrimPrefix(ref, "refs/tags/")
		if strings.HasSuffix(tagName, "^{}") {
			base := strings.TrimSuffix(tagName, "^{}")
			peeledCommits[base] = sha
		} else {
			rawCommits[tagName] = sha
		}
	}

	var refs []TagRef
	for tagName, sha := range rawCommits {
		v, err := ParseSemver(tagName)
		if err != nil {
			continue
		}
		if peeled, ok := peeledCommits[tagName]; ok {
			sha = peeled
		}
		refs = append(refs, TagRef{
			Version: v,
			RawTag:  tagName,
			Commit:  sha,
		})
	}

	sort.Slice(refs, func(i, j int) bool {
		if cmp := refs[i].Version.Compare(refs[j].Version); cmp != 0 {
			return cmp < 0
		}
		return refs[i].RawTag < refs[j].RawTag
	})
	return refs
}

// ResolveHead queries `git ls-remote <gitURL> HEAD` and returns the 40-char commit SHA.
func (f *GitFetcher) ResolveHead(gitURL string) (string, error) {
	out, err := f.runGit("", "ls-remote", gitURL, "HEAD")
	if err != nil {
		return "", fmt.Errorf("cannot resolve HEAD for %s: %w", gitURL, err)
	}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) >= 2 && fields[1] == "HEAD" {
			sha := strings.ToLower(fields[0])
			if IsValidCommitRev(sha) {
				return sha, nil
			}
		}
	}
	return "", fmt.Errorf("repository %s has no HEAD commit", gitURL)
}

// ResolveTagCommit resolves an exact semver tag on gitURL to its peeled 40-char commit SHA.
func (f *GitFetcher) ResolveTagCommit(gitURL, version string) (string, error) {
	refs, err := f.ListSemverTags(gitURL)
	if err != nil {
		return "", err
	}
	for _, ref := range refs {
		if ref.RawTag == version {
			return ref.Commit, nil
		}
	}
	return "", fmt.Errorf("tag %q not found in repository %s", version, gitURL)
}

// CacheDirFor computes the canonical immutable cache directory path for a remote
// package: `<cacheRoot>/<sanitized-canonical-path>@<version-or-rev>`.
func CacheDirFor(cacheRoot, canonicalPath, version, rev string) string {
	ref := version
	if ref == "" {
		ref = strings.ToLower(rev)
	}
	sanitized := sanitizeCachePath(canonicalPath)
	return filepath.Join(cacheRoot, sanitized+"@"+ref)
}

func sanitizeCachePath(canonicalPath string) string {
	s := canonicalPath
	prefix := ""
	if strings.HasPrefix(s, "file://") {
		prefix = "file"
		s = strings.TrimPrefix(s, "file://")
	}
	s = strings.Trim(filepath.ToSlash(s), "/")
	rawSegs := strings.Split(s, "/")
	segs := make([]string, 0, len(rawSegs)+1)
	if prefix != "" {
		segs = append(segs, prefix)
	}
	for _, seg := range rawSegs {
		if seg == "" || seg == "." || seg == ".." {
			continue
		}
		clean := strings.Map(func(r rune) rune {
			switch {
			case r >= 'a' && r <= 'z',
				r >= 'A' && r <= 'Z',
				r >= '0' && r <= '9',
				r == '-', r == '_', r == '.':
				return r
			default:
				return '_'
			}
		}, seg)
		if clean == "" {
			clean = "_"
		}
		segs = append(segs, clean)
	}
	if len(segs) == 0 {
		return "pkg"
	}
	return filepath.Join(segs...)
}

// Fetch ensures (canonicalPath, gitURL, version/rev) is materialized in the
// global cache with `.git` stripped and returns its resolved commit SHA, SHA-256
// digest, and cache directory. If expectedSHA is non-empty and an existing cached
// directory does not match expectedSHA, it is removed and re-fetched cleanly.
func (f *GitFetcher) Fetch(canonicalPath, gitURL, version, rev, expectedSHA string) (FetchedPackage, error) {
	normGit, err := NormalizeGitURL(gitURL)
	if err != nil {
		return FetchedPackage{}, err
	}
	cacheRoot, err := f.cacheRoot()
	if err != nil {
		return FetchedPackage{}, err
	}
	if err := os.MkdirAll(cacheRoot, 0o755); err != nil {
		return FetchedPackage{}, fmt.Errorf("cannot create package cache %s: %w", cacheRoot, err)
	}

	resolvedRev := strings.ToLower(rev)

	// Verified lockfile fast path: if expectedSHA and a full 40-char commit rev
	// are already known and the cached directory passes SHA-256 verification,
	// reuse it directly without hitting git/network.
	if expectedSHA != "" && len(resolvedRev) == 40 {
		candidateDir := CacheDirFor(cacheRoot, canonicalPath, version, resolvedRev)
		if info, statErr := os.Stat(candidateDir); statErr == nil && info.IsDir() {
			if sha, hashErr := HashDir(candidateDir); hashErr == nil && sha == expectedSHA {
				return FetchedPackage{
					CanonicalPath: canonicalPath,
					GitURL:        normGit,
					Version:       version,
					Rev:           resolvedRev,
					SHA256:        sha,
					Dir:           candidateDir,
				}, nil
			}
			// Cached tree was corrupted/tampered relative to expectedSHA: remove and re-fetch.
			_ = os.RemoveAll(candidateDir)
		}
	}

	if version != "" {
		commitSHA, err := f.ResolveTagCommit(normGit, version)
		if err != nil {
			return FetchedPackage{}, err
		}
		resolvedRev = commitSHA
	}

	// Fast path when cache key is already known (version tag or full 40-char rev).
	if version != "" || len(resolvedRev) == 40 {
		candidateDir := CacheDirFor(cacheRoot, canonicalPath, version, resolvedRev)
		if info, statErr := os.Stat(candidateDir); statErr == nil && info.IsDir() {
			sha, hashErr := HashDir(candidateDir)
			if hashErr == nil && (expectedSHA == "" || sha == expectedSHA) {
				return FetchedPackage{
					CanonicalPath: canonicalPath,
					GitURL:        normGit,
					Version:       version,
					Rev:           resolvedRev,
					SHA256:        sha,
					Dir:           candidateDir,
				}, nil
			}
			// Cached tree was corrupted/tampered relative to expectedSHA: remove and re-fetch.
			_ = os.RemoveAll(candidateDir)
		}
	}

	tmpDir, err := os.MkdirTemp(cacheRoot, ".tmp-*")
	if err != nil {
		return FetchedPackage{}, fmt.Errorf("cannot create temporary fetch directory: %w", err)
	}
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	if _, err := f.runGit(tmpDir, "init", "-q"); err != nil {
		return FetchedPackage{}, err
	}
	if _, err := f.runGit(tmpDir, "remote", "add", "origin", normGit); err != nil {
		return FetchedPackage{}, err
	}

	if version != "" {
		refSpec := fmt.Sprintf("refs/tags/%s:refs/tags/%s", version, version)
		if _, err := f.runGit(tmpDir, "fetch", "-q", "--depth", "1", "origin", refSpec); err != nil {
			if _, fullErr := f.runGit(tmpDir, "fetch", "-q", "--tags", "origin"); fullErr != nil {
				return FetchedPackage{}, fmt.Errorf("failed to fetch tag %s from %s: %w", version, normGit, err)
			}
		}
		if _, err := f.runGit(tmpDir, "-c", "advice.detachedHead=false", "checkout", "-q", version+"^{commit}"); err != nil {
			return FetchedPackage{}, fmt.Errorf("failed to checkout tag %s from %s: %w", version, normGit, err)
		}
	} else {
		shallowOK := false
		if _, err := f.runGit(tmpDir, "fetch", "-q", "--depth", "1", "origin", resolvedRev); err == nil {
			if _, coErr := f.runGit(tmpDir, "-c", "advice.detachedHead=false", "checkout", "-q", "FETCH_HEAD"); coErr == nil {
				shallowOK = true
			}
		}
		if !shallowOK {
			if _, err := f.runGit(tmpDir, "fetch", "-q", "origin"); err != nil {
				return FetchedPackage{}, fmt.Errorf("failed to fetch commit %s from %s: %w", resolvedRev, normGit, err)
			}
			if _, err := f.runGit(tmpDir, "-c", "advice.detachedHead=false", "checkout", "-q", resolvedRev); err != nil {
				return FetchedPackage{}, fmt.Errorf("failed to checkout commit %s from %s: %w", resolvedRev, normGit, err)
			}
		}
	}

	headOut, err := f.runGit(tmpDir, "rev-parse", "HEAD")
	if err != nil {
		return FetchedPackage{}, fmt.Errorf("cannot resolve checked-out commit SHA for %s: %w", canonicalPath, err)
	}
	commitSHA := strings.ToLower(strings.TrimSpace(headOut))
	if !IsValidCommitRev(commitSHA) {
		return FetchedPackage{}, fmt.Errorf("unexpected commit SHA %q for %s", commitSHA, canonicalPath)
	}
	if resolvedRev != "" && !strings.HasPrefix(commitSHA, resolvedRev) {
		return FetchedPackage{}, fmt.Errorf("checked out commit %s does not match requested rev %s for %s", commitSHA, resolvedRev, canonicalPath)
	}

	// Strip .git so the cached tree is immutable, deterministic, and cleanly hashable.
	if err := os.RemoveAll(filepath.Join(tmpDir, ".git")); err != nil {
		return FetchedPackage{}, fmt.Errorf("cannot strip .git directory: %w", err)
	}

	sha, err := HashDir(tmpDir)
	if err != nil {
		return FetchedPackage{}, fmt.Errorf("cannot hash fetched package %s: %w", canonicalPath, err)
	}

	finalDir := CacheDirFor(cacheRoot, canonicalPath, version, commitSHA)
	if err := os.MkdirAll(filepath.Dir(finalDir), 0o755); err != nil {
		return FetchedPackage{}, fmt.Errorf("cannot create cache parent directory: %w", err)
	}

	if err := os.Rename(tmpDir, finalDir); err != nil {
		// Handle concurrent race or pre-existing target directory.
		if info, statErr := os.Stat(finalDir); statErr == nil && info.IsDir() {
			existingSHA, hashErr := HashDir(finalDir)
			if hashErr == nil && (expectedSHA == "" || existingSHA == expectedSHA) {
				return FetchedPackage{
					CanonicalPath: canonicalPath,
					GitURL:        normGit,
					Version:       version,
					Rev:           commitSHA,
					SHA256:        existingSHA,
					Dir:           finalDir,
				}, nil
			}
			// Replace stale/corrupt directory and retry atomic rename.
			_ = os.RemoveAll(finalDir)
			if retryErr := os.Rename(tmpDir, finalDir); retryErr != nil {
				return FetchedPackage{}, fmt.Errorf("cannot materialize package cache at %s: %w", finalDir, retryErr)
			}
		} else {
			return FetchedPackage{}, fmt.Errorf("cannot materialize package cache at %s: %w", finalDir, err)
		}
	}

	cleanupTmp = false
	return FetchedPackage{
		CanonicalPath: canonicalPath,
		GitURL:        normGit,
		Version:       version,
		Rev:           commitSHA,
		SHA256:        sha,
		Dir:           finalDir,
	}, nil
}
