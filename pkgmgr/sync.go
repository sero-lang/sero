package pkgmgr

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// SyncResult reports the outcome of SyncProject or syncManifest.
type SyncResult struct {
	Graph       *PackageGraph
	Lockfile    *Lockfile
	LockedCount int
	RemovedLock bool
}

type onlineManifestSource struct {
	fetcher      *GitFetcher
	existingLock *Lockfile
	fetched      map[remoteCacheKey]FetchedPackage
}

func (s *onlineManifestSource) SeedVersions() map[string]Semver {
	return lockfileSemverSeeds(s.existingLock)
}

func (s *onlineManifestSource) LoadRemoteManifest(canonicalPath, gitURL, version, rev string) (*Manifest, string, error) {
	key := remoteCacheKey{
		canonical: canonicalPath,
		gitURL:    gitURL,
		version:   version,
		rev:       strings.ToLower(rev),
	}
	if fp, ok := s.fetched[key]; ok {
		m, err := LoadManifest(fp.Dir)
		if err != nil {
			return nil, "", err
		}
		return m, fp.Dir, nil
	}

	// If an existing lockfile matches this exact package/ref, pass its SHA-256
	// (and full 40-char rev for short-SHA pins) so Fetch hits the verified cache
	// fast path or automatically repairs any corrupted cached directory.
	expectedSHA := ""
	fetchRev := rev
	if s.existingLock != nil {
		if locked, ok := s.existingLock.Find(canonicalPath); ok {
			normGit, _ := NormalizeGitURL(gitURL)
			lockedGit, _ := NormalizeGitURL(locked.Git)
			sameGit := normGit == lockedGit
			sameRef := false
			if version != "" {
				sameRef = locked.Version == version
			} else if rev != "" {
				_, sameRef = reconcileRevs(locked.Rev, rev)
			}
			if sameGit && sameRef {
				expectedSHA = locked.SHA256
				if len(locked.Rev) == 40 {
					fetchRev = locked.Rev
				}
			}
		}
	}

	fp, err := s.fetcher.Fetch(canonicalPath, gitURL, version, fetchRev, expectedSHA)
	if err != nil {
		return nil, "", err
	}
	manifest, err := LoadManifest(fp.Dir)
	if err != nil {
		return nil, "", fmt.Errorf("remote package %q (%s) has no valid %s: %w",
			canonicalPath, formatRef(version, rev), ManifestFile, err)
	}
	s.fetched[key] = fp
	return manifest, fp.Dir, nil
}

// SyncProject resolves the full dependency graph (including root dev_deps) for
// pkgRoot, fetches missing remote git dependencies into the global cache,
// computes deterministic tree SHA-256 digests, and writes (or removes when zero
// remote deps remain) pkg.lock.xdn.
func SyncProject(pkgRoot string, fetcher *GitFetcher) (*SyncResult, error) {
	manifest, err := LoadManifest(pkgRoot)
	if err != nil {
		return nil, err
	}
	return syncManifest(pkgRoot, manifest, fetcher, false)
}

// syncManifest resolves and fetches dependencies for manifest, optionally writing
// pkg.xdn atomically alongside pkg.lock.xdn only after resolution succeeds.
func syncManifest(pkgRoot string, manifest *Manifest, fetcher *GitFetcher, writeManifest bool) (*SyncResult, error) {
	if fetcher == nil {
		fetcher = NewGitFetcher()
	}

	existingLock, _ := LoadLockfile(pkgRoot)
	src := &onlineManifestSource{
		fetcher:      fetcher,
		existingLock: existingLock,
		fetched:      make(map[remoteCacheKey]FetchedPackage),
	}

	graph, err := ResolveGraph(pkgRoot, manifest, ResolveOptions{
		IncludeDevDeps: true,
		RemoteSource:   src,
	})
	if err != nil {
		return nil, err
	}

	var lockedPkgs []LockedPackage
	for _, canon := range graph.Order {
		pkg := graph.Packages[canon]
		if pkg == nil || pkg.IsLocal {
			continue
		}
		key := remoteCacheKey{
			canonical: pkg.CanonicalPath,
			gitURL:    pkg.GitURL,
			version:   pkg.Version,
			rev:       strings.ToLower(pkg.Rev),
		}
		fp, ok := src.fetched[key]
		if !ok {
			// Match by canonical + dir in case rev was upgraded from short to full SHA.
			for _, cand := range src.fetched {
				if cand.CanonicalPath == pkg.CanonicalPath && cand.Dir == pkg.Dir {
					fp = cand
					ok = true
					break
				}
			}
		}
		if !ok {
			return nil, fmt.Errorf("internal error: remote package %q was not fetched during sync", pkg.CanonicalPath)
		}
		lockedPkgs = append(lockedPkgs, LockedPackage{
			Name:    pkg.CanonicalPath,
			Version: pkg.Version,
			Git:     fp.GitURL,
			Rev:     fp.Rev,
			SHA256:  fp.SHA256,
		})
	}

	sort.Slice(lockedPkgs, func(i, j int) bool {
		return lockedPkgs[i].Name < lockedPkgs[j].Name
	})

	if writeManifest {
		if err := WriteManifest(pkgRoot, manifest); err != nil {
			return nil, err
		}
	}

	lockPath := filepath.Join(pkgRoot, LockFile)
	if len(lockedPkgs) == 0 {
		removed := false
		if err := os.Remove(lockPath); err == nil {
			removed = true
		} else if !os.IsNotExist(err) {
			return nil, fmt.Errorf("cannot remove stale %s: %w", LockFile, err)
		}
		return &SyncResult{
			Graph:       graph,
			Lockfile:    nil,
			LockedCount: 0,
			RemovedLock: removed,
		}, nil
	}

	lf := &Lockfile{
		Version:  LockVersion,
		Packages: lockedPkgs,
	}
	if err := WriteLockfile(pkgRoot, lf); err != nil {
		return nil, err
	}
	return &SyncResult{
		Graph:       graph,
		Lockfile:    lf,
		LockedCount: len(lockedPkgs),
	}, nil
}

// WriteManifest validates and atomically writes <dir>/pkg.xdn in canonical XDN format.
func WriteManifest(dir string, m *Manifest) error {
	if err := ValidateManifest(m); err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, ManifestFile), []byte(FormatManifest(m)))
}

// WriteLockfile validates and atomically writes <dir>/pkg.lock.xdn in canonical XDN format.
func WriteLockfile(dir string, lf *Lockfile) error {
	if err := ValidateLockfile(lf); err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, LockFile), []byte(FormatLockfile(lf)))
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".sero-tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}
