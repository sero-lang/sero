package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/sero-lang/sero/core"
	"github.com/sero-lang/sero/pkgmgr"
)

var (
	coreMaterializeMu  sync.Mutex
	coreMaterializeDir string
	coreDigestOnce     sync.Once
	coreDigestHex      string
)

// CoreDigest returns a deterministic SHA-256 hex prefix computed over all files
// in the embedded core.FS so upgrades automatically refresh cached read-only files.
func CoreDigest() string {
	coreDigestOnce.Do(func() {
		var paths []string
		_ = fs.WalkDir(core.FS, ".", func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				paths = append(paths, p)
			}
			return nil
		})
		sort.Strings(paths)
		h := sha256.New()
		for _, p := range paths {
			h.Write([]byte(p))
			h.Write([]byte{0})
			if data, err := fs.ReadFile(core.FS, p); err == nil {
				h.Write(data)
			}
			h.Write([]byte{0})
		}
		coreDigestHex = hex.EncodeToString(h.Sum(nil))[:16]
	})
	return coreDigestHex
}

// ResolveCoreDir returns the filesystem directory containing `core/*.sr`:
//  1. If a local on-disk `core/` exists (walking up from workspaceRoot for
//     `core/embed.go`, i.e., inside the Sero repo), returns that directory (isCache=false).
//  2. Otherwise lazily extracts embedded `core.FS` read-only (`0444`/`0555`) into
//     `<pkgmgr.CacheRoot()>/core/<sha256-prefix>/` and returns it (isCache=true).
func ResolveCoreDir(workspaceRoot string) (dir string, isCache bool, err error) {
	if diskDir, findErr := pkgmgr.FindCoreDiskDir(workspaceRoot); findErr == nil && diskDir != "" {
		return cleanPath(diskDir), false, nil
	}
	cached, err := MaterializeEmbeddedCore()
	if err != nil {
		return "", false, err
	}
	return cached, true, nil
}

// MaterializeEmbeddedCore extracts embedded core.FS into a read-only directory
// under `<pkgmgr.CacheRoot()>/core/<digest>/` once per process/digest.
func MaterializeEmbeddedCore() (string, error) {
	coreMaterializeMu.Lock()
	defer coreMaterializeMu.Unlock()

	if coreMaterializeDir != "" {
		if info, err := os.Stat(coreMaterializeDir); err == nil && info.IsDir() {
			return coreMaterializeDir, nil
		}
	}

	cacheRoot, err := pkgmgr.CacheRoot()
	if err != nil {
		// Fall back to os.TempDir() if user cache dir is unavailable.
		cacheRoot = filepath.Join(os.TempDir(), "sero-cache", "pkg")
	}
	targetDir := filepath.Join(cacheRoot, "core", CoreDigest())
	if info, err := os.Stat(targetDir); err == nil && info.IsDir() {
		coreMaterializeDir = cleanPath(targetDir)
		return coreMaterializeDir, nil
	}

	parent := filepath.Dir(targetDir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", err
	}
	tmpDir, err := os.MkdirTemp(parent, ".core-tmp-*")
	if err != nil {
		return "", err
	}
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = makeWritableTree(tmpDir)
			_ = os.RemoveAll(tmpDir)
		}
	}()

	var dirs []string
	err = fs.WalkDir(core.FS, ".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if p == "." {
			return nil
		}
		dest := filepath.Join(tmpDir, filepath.FromSlash(p))
		if d.IsDir() {
			if mkErr := os.MkdirAll(dest, 0o755); mkErr != nil {
				return mkErr
			}
			dirs = append(dirs, dest)
			return nil
		}
		data, readErr := fs.ReadFile(core.FS, p)
		if readErr != nil {
			return readErr
		}
		if mkErr := os.MkdirAll(filepath.Dir(dest), 0o755); mkErr != nil {
			return mkErr
		}
		if writeErr := os.WriteFile(dest, data, 0o444); writeErr != nil {
			return writeErr
		}
		return nil
	})
	if err != nil {
		return "", err
	}

	// Mark subdirectories read-only (deepest first).
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
	for _, d := range dirs {
		_ = os.Chmod(d, 0o555)
	}
	_ = os.Chmod(tmpDir, 0o555)

	if renameErr := os.Rename(tmpDir, targetDir); renameErr != nil {
		// Another process may have materialized targetDir concurrently.
		if info, statErr := os.Stat(targetDir); statErr == nil && info.IsDir() {
			coreMaterializeDir = cleanPath(targetDir)
			return coreMaterializeDir, nil
		}
		return "", renameErr
	}
	cleanupTmp = false
	coreMaterializeDir = cleanPath(targetDir)
	return coreMaterializeDir, nil
}

func makeWritableTree(root string) error {
	_ = os.Chmod(root, 0o755)
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			_ = os.Chmod(p, 0o755)
		} else {
			_ = os.Chmod(p, 0o644)
		}
		return nil
	})
}

// CoreModuleList returns all importable `core` and `core/*` module paths
// (excluding internal modules) sorted alphabetically for import completion.
func CoreModuleList() []string {
	mods := map[string]bool{"core": true}
	_ = fs.WalkDir(core.FS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(p, ".sr") || strings.HasSuffix(p, "_test.sr") {
			return nil
		}
		dir := filepath.ToSlash(filepath.Dir(p))
		if dir == "." {
			mods["core"] = true
			return nil
		}
		for _, seg := range strings.Split(dir, "/") {
			if seg == "internal" {
				return nil
			}
		}
		mods["core/"+dir] = true
		return nil
	})
	out := make([]string, 0, len(mods))
	for m := range mods {
		out = append(out, m)
	}
	sort.Strings(out)
	return out
}

// IsPathWithin reports whether path lies inside or equals rootDir.
func IsPathWithin(path, rootDir string) bool {
	if path == "" || rootDir == "" {
		return false
	}
	p := cleanPath(path)
	r := cleanPath(rootDir)
	if p == r {
		return true
	}
	rel, err := filepath.Rel(r, p)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func absCleanPath(p string) string {
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	return filepath.Clean(abs)
}

func cleanPath(p string) string {
	if p == "" {
		return ""
	}
	abs := absCleanPath(p)
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return filepath.Clean(resolved)
	}
	// For non-existent paths (e.g. unsaved LSP overlays), resolve symlinks on
	// the longest existing ancestor so filepath.Dir(cleanPath(p)) always
	// matches cleanPath(filepath.Dir(p)) on macOS (/var -> /private/var) and
	// symlinked workspaces.
	cur := abs
	var tail []string
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			parts := make([]string, 0, len(tail)+1)
			parts = append(parts, resolved)
			for i := len(tail) - 1; i >= 0; i-- {
				parts = append(parts, tail[i])
			}
			return filepath.Clean(filepath.Join(parts...))
		}
	}
}
