package pkgmgr

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

type verifiedOfflineEntry struct {
	rev      string
	sha256   string
	dir      string
	manifest *Manifest
}

// OfflineManifestSource validates remote dependencies strictly offline against
// `<pkgRoot>/pkg.lock.xdn` and SHA-256 verified trees in the global cache.
// It never invokes git, never accesses the network, and never mutates files.
type OfflineManifestSource struct {
	pkgRoot  string
	cacheDir string

	mu         sync.Mutex
	lockLoaded bool
	lockfile   *Lockfile
	lockErr    error
	verified   map[string]verifiedOfflineEntry
}

// NewOfflineManifestSource constructs a strictly offline ManifestSource for pkgRoot.
func NewOfflineManifestSource(pkgRoot string) ManifestSource {
	return &OfflineManifestSource{
		pkgRoot:  filepath.Clean(pkgRoot),
		verified: make(map[string]verifiedOfflineEntry),
	}
}

// NewOfflineManifestSourceWithCache constructs a strictly offline ManifestSource
// using an explicit cache directory (primarily for tests).
func NewOfflineManifestSourceWithCache(pkgRoot, cacheDir string) ManifestSource {
	return &OfflineManifestSource{
		pkgRoot:  filepath.Clean(pkgRoot),
		cacheDir: filepath.Clean(cacheDir),
		verified: make(map[string]verifiedOfflineEntry),
	}
}

// NewOfflineManifestSourceWithLockDir constructs a strictly offline ManifestSource
// loading pkg.lock.xdn from lockDir and verifying cached trees under cacheDir
// (defaulting to CacheRoot() when cacheDir is empty). Used by installed apps whose
// lockfile lives in the app bundle directory rather than inside the immutable cache tree.
func NewOfflineManifestSourceWithLockDir(lockDir, cacheDir string) ManifestSource {
	s := &OfflineManifestSource{
		pkgRoot:  filepath.Clean(lockDir),
		verified: make(map[string]verifiedOfflineEntry),
	}
	if cacheDir != "" {
		s.cacheDir = filepath.Clean(cacheDir)
	}
	return s
}

func (s *OfflineManifestSource) ensureLockfile(canonicalPath string) (*Lockfile, error) {
	if !s.lockLoaded {
		lf, err := LoadLockfile(s.pkgRoot)
		s.lockLoaded = true
		s.lockfile = lf
		s.lockErr = err
	}
	if s.lockErr != nil {
		if os.IsNotExist(s.lockErr) {
			return nil, fmt.Errorf("missing %s for remote dependency %q; run 'sero pkg sync'", LockFile, canonicalPath)
		}
		return nil, fmt.Errorf("invalid %s: %w", LockFile, s.lockErr)
	}
	return s.lockfile, nil
}

// SeedVersions exposes locked semver versions to ResolveGraph so diamond MVS
// graphs resolve directly to locked versions without requesting intermediate
// pre-upgrade versions that are intentionally absent from pkg.lock.xdn.
func (s *OfflineManifestSource) SeedVersions() map[string]Semver {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.lockLoaded {
		lf, err := LoadLockfile(s.pkgRoot)
		s.lockLoaded = true
		s.lockfile = lf
		s.lockErr = err
	}
	return lockfileSemverSeeds(s.lockfile)
}

func lockfileSemverSeeds(lf *Lockfile) map[string]Semver {
	if lf == nil || len(lf.Packages) == 0 {
		return nil
	}
	out := make(map[string]Semver, len(lf.Packages))
	for _, pkg := range lf.Packages {
		if pkg.Version == "" {
			continue
		}
		if v, err := ParseSemver(pkg.Version); err == nil {
			out[pkg.Name] = v
		}
	}
	return out
}

// LoadRemoteManifest checks that canonicalPath is present and matching in
// pkg.lock.xdn, exists in the global cache, and passes deterministic tree SHA-256
// verification, returning its parsed manifest and cached directory.
func (s *OfflineManifestSource) LoadRemoteManifest(canonicalPath, gitURL, version, rev string) (*Manifest, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	lf, err := s.ensureLockfile(canonicalPath)
	if err != nil {
		return nil, "", err
	}

	locked, found := lf.Find(canonicalPath)
	if !found {
		return nil, "", fmt.Errorf("package %q (%s) is missing from %s; run 'sero pkg sync'",
			canonicalPath, formatRef(version, rev), LockFile)
	}

	if gitURL != "" {
		reqGit, err := NormalizeGitURL(gitURL)
		if err != nil {
			return nil, "", err
		}
		lockedGit, err := NormalizeGitURL(locked.Git)
		if err != nil {
			return nil, "", err
		}
		if reqGit != lockedGit {
			return nil, "", fmt.Errorf("lockfile git URL mismatch for %q: manifest wants %s, %s has %s; run 'sero pkg sync'",
				canonicalPath, reqGit, LockFile, lockedGit)
		}
	}

	if version != "" {
		if locked.Version != version {
			return nil, "", fmt.Errorf("lockfile version mismatch for %q: manifest requires %s, %s has %s; run 'sero pkg sync'",
				canonicalPath, version, LockFile, formatRef(locked.Version, locked.Rev))
		}
	} else if rev != "" {
		if _, ok := reconcileRevs(locked.Rev, rev); !ok {
			return nil, "", fmt.Errorf("lockfile commit mismatch for %q: manifest requires %s, %s has %s; run 'sero pkg sync'",
				canonicalPath, rev, LockFile, locked.Rev)
		}
	}

	if hit, ok := s.verified[canonicalPath]; ok && hit.rev == locked.Rev && hit.sha256 == locked.SHA256 {
		return hit.manifest, hit.dir, nil
	}

	cacheRoot := s.cacheDir
	if cacheRoot == "" {
		cacheRoot, err = CacheRoot()
		if err != nil {
			return nil, "", err
		}
	}

	pkgDir := CacheDirFor(cacheRoot, canonicalPath, locked.Version, locked.Rev)
	info, err := os.Stat(pkgDir)
	if err != nil || !info.IsDir() {
		return nil, "", fmt.Errorf("cached package %q (%s) not found in local cache (%s); run 'sero pkg sync'",
			canonicalPath, formatRef(locked.Version, locked.Rev), pkgDir)
	}

	actualSHA, err := HashDir(pkgDir)
	if err != nil {
		return nil, "", fmt.Errorf("cannot verify cached package %q: %w", canonicalPath, err)
	}
	if actualSHA != locked.SHA256 {
		return nil, "", fmt.Errorf("checksum mismatch for cached package %q: %s expects %s, got %s; run 'sero pkg sync'",
			canonicalPath, LockFile, locked.SHA256, actualSHA)
	}

	manifest, err := LoadManifest(pkgDir)
	if err != nil {
		return nil, "", fmt.Errorf("cannot load manifest for cached package %q: %w", canonicalPath, err)
	}

	s.verified[canonicalPath] = verifiedOfflineEntry{
		rev:      locked.Rev,
		sha256:   locked.SHA256,
		dir:      pkgDir,
		manifest: manifest,
	}
	return manifest, pkgDir, nil
}
