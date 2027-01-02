package pkgmgr

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const (
	// ManifestFile is the project package manifest filename (XDN data).
	ManifestFile = "pkg.xdn"
	// LockFile is the reproducible dependency lockfile filename (XDN data).
	LockFile = "pkg.lock.xdn"
	// AppFile is the installed executable metadata filename (XDN data).
	AppFile = "app.xdn"
	// SrcDir is the library source directory inside a pkg.xdn package.
	SrcDir = "src"
	// MainFile is the conventional executable entrypoint at the package root.
	MainFile = "main.sr"
	// EnvCacheDir overrides the global Sero cache directory ($SERO_CACHE/pkg).
	EnvCacheDir = "SERO_CACHE"
)

// PackageSrcDir returns the library source root directory (<pkgRoot>/src).
func PackageSrcDir(pkgRoot string) string {
	return filepath.Join(pkgRoot, SrcDir)
}

// PackageMainFile returns the package executable entrypoint path (<pkgRoot>/main.sr).
func PackageMainFile(pkgRoot string) string {
	return filepath.Join(pkgRoot, MainFile)
}

// cleanCanonicalPath returns an absolute, symlink-resolved path when possible,
// resolving the parent directory for not-yet-saved files (e.g. LSP overlays).
func cleanCanonicalPath(p string) string {
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return filepath.Clean(resolved)
	}
	dir := filepath.Dir(abs)
	if resolvedDir, err := filepath.EvalSymlinks(dir); err == nil {
		return filepath.Clean(filepath.Join(resolvedDir, filepath.Base(abs)))
	}
	return filepath.Clean(abs)
}

// IsPathWithinDir reports whether targetPath equals dir or lies inside dir.
func IsPathWithinDir(targetPath, dir string) bool {
	if targetPath == "" || dir == "" {
		return false
	}
	t := cleanCanonicalPath(targetPath)
	d := cleanCanonicalPath(dir)
	if t == d {
		return true
	}
	rel, err := filepath.Rel(d, t)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// IsWithinSrc reports whether filePath lies inside <pkgRoot>/src.
func IsWithinSrc(filePath, pkgRoot string) bool {
	if filePath == "" || pkgRoot == "" {
		return false
	}
	return IsPathWithinDir(filePath, PackageSrcDir(pkgRoot))
}

// IsPackageMainFile reports whether filePath is the package root entrypoint <pkgRoot>/main.sr.
func IsPackageMainFile(filePath, pkgRoot string) bool {
	if filePath == "" || pkgRoot == "" {
		return false
	}
	return cleanCanonicalPath(filePath) == cleanCanonicalPath(PackageMainFile(pkgRoot))
}

// IsDevScopeFile reports whether filePath inside pkgRoot has access to dev_deps:
//   - any *_test.sr file anywhere
//   - any .sr file inside pkgRoot located outside <pkgRoot>/src other than <pkgRoot>/main.sr
//     (e.g. root chores.sr, scripts/*.sr, examples/*.sr)
//
// Runtime code (<pkgRoot>/main.sr and non-test files inside <pkgRoot>/src) returns false.
func IsDevScopeFile(filePath, pkgRoot string) bool {
	if filePath == "" {
		return false
	}
	if strings.HasSuffix(filepath.Base(filePath), "_test.sr") {
		return true
	}
	if pkgRoot == "" {
		return false
	}
	if !IsPathWithinDir(filePath, pkgRoot) {
		return false
	}
	if IsPackageMainFile(filePath, pkgRoot) {
		return false
	}
	return !IsWithinSrc(filePath, pkgRoot)
}

// FindPackageRoot walks up from startDir (defaulting to os.Getwd() when empty)
// looking for a directory containing a regular pkg.xdn file.
// Returns ("", nil) when no pkg.xdn exists up to the filesystem root.
func FindPackageRoot(startDir string) (string, error) {
	dir, err := resolveStartDir(startDir)
	if err != nil {
		return "", err
	}

	for {
		candidate := filepath.Join(dir, ManifestFile)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", nil
}

// FindCoreDiskDir walks up from startDir (defaulting to os.Getwd() when empty)
// looking for `core/embed.go` (present only in the Sero interpreter repository).
// Used by LSP workspace tooling so Go-to-Definition inside the Sero repo opens
// editable on-disk `core/*.sr` files; runtime evaluation always uses embedded
// `core.FS`. Returns ("", nil) outside the Sero repository.
func FindCoreDiskDir(startDir string) (string, error) {
	dir, err := resolveStartDir(startDir)
	if err != nil {
		return "", err
	}

	for {
		embedPath := filepath.Join(dir, "core", "embed.go")
		if info, err := os.Stat(embedPath); err == nil && !info.IsDir() {
			return filepath.Join(dir, "core"), nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", nil
}

// CacheRoot returns the global immutable package cache directory:
// $SERO_CACHE/pkg when SERO_CACHE is set, otherwise <os.UserCacheDir()>/sero/pkg.
func CacheRoot() (string, error) {
	if envCache := strings.TrimSpace(os.Getenv(EnvCacheDir)); envCache != "" {
		return filepath.Join(filepath.Clean(envCache), "pkg"), nil
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine user cache directory: %w", err)
	}
	return filepath.Join(base, "sero", "pkg"), nil
}

// BinDir returns the default executable installation directory (~/.local/bin).
func BinDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine home directory: %w", err)
	}
	return filepath.Join(home, ".local", "bin"), nil
}

// AppsRoot returns the directory storing installed Sero application bundles
// and lockfiles (~/.local/share/sero/apps).
func AppsRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine home directory: %w", err)
	}
	return filepath.Join(home, ".local", "share", "sero", "apps"), nil
}

func resolveStartDir(startDir string) (string, error) {
	if startDir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		return filepath.Clean(wd), nil
	}
	abs, err := filepath.Abs(startDir)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(abs); err == nil && !info.IsDir() {
		return filepath.Dir(abs), nil
	}
	return filepath.Clean(abs), nil
}

// NormalizeGitURL converts a dependency :git string into a fetchable git URL.
// Explicit schemes (https://, http://, ssh://, file://, git://) and SCP-style
// git@host:org/repo strings are preserved (with trailing '/' trimmed).
// Schemeless host paths (e.g. "github.com/bob/sero-web") default to
// "https://github.com/bob/sero-web.git".
func NormalizeGitURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("git repository URL must not be empty")
	}
	if strings.ContainsAny(s, " \t\r\n") {
		return "", fmt.Errorf("git repository URL %q must not contain whitespace", raw)
	}

	if hasExplicitGitScheme(s) {
		trimmed := strings.TrimRight(s, "/")
		if strings.HasPrefix(trimmed, "file://") {
			u, err := url.Parse(trimmed)
			if err != nil || u.Path == "" {
				return "", fmt.Errorf("invalid file:// git URL %q", raw)
			}
			return trimmed, nil
		}
		u, err := url.Parse(trimmed)
		if err != nil || u.Host == "" || strings.Trim(u.Path, "/") == "" {
			return "", fmt.Errorf("invalid git URL %q", raw)
		}
		return trimmed, nil
	}

	if isSCPGitURL(s) {
		return strings.TrimRight(s, "/"), nil
	}

	// Schemeless Go-style repository path: host/owner/repo
	clean := strings.TrimRight(s, "/")
	if err := ValidatePackagePath(clean); err != nil {
		return "", fmt.Errorf("invalid git repository path %q: %w", raw, err)
	}
	parts := strings.Split(clean, "/")
	if len(parts) < 2 || !strings.Contains(parts[0], ".") {
		return "", fmt.Errorf("schemeless git path %q must include host and repository path (e.g. github.com/org/repo)", raw)
	}
	if strings.HasSuffix(clean, ".git") {
		return "https://" + clean, nil
	}
	return "https://" + clean + ".git", nil
}

// CanonicalPackagePath derives a stable canonical package path from a :git URL
// or schemeless repo path so equivalent references (e.g. "github.com/bob/sero-web",
// "https://github.com/bob/sero-web.git", "git@github.com:bob/sero-web.git") map
// to the same canonical package identity.
func CanonicalPackagePath(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("package path must not be empty")
	}
	if strings.ContainsAny(s, " \t\r\n") {
		return "", fmt.Errorf("package path %q must not contain whitespace", raw)
	}

	if strings.HasPrefix(s, "file://") {
		trimmed := strings.TrimRight(s, "/")
		u, err := url.Parse(trimmed)
		if err != nil || u.Path == "" {
			return "", fmt.Errorf("invalid file:// git URL %q", raw)
		}
		cleanPath := strings.TrimSuffix(filepath.ToSlash(filepath.Clean(u.Path)), ".git")
		if cleanPath == "" || cleanPath == "/" {
			return "", fmt.Errorf("invalid file:// git URL %q", raw)
		}
		return "file://" + cleanPath, nil
	}

	if hasExplicitGitScheme(s) {
		trimmed := strings.TrimRight(s, "/")
		u, err := url.Parse(trimmed)
		if err != nil || u.Host == "" {
			return "", fmt.Errorf("invalid git URL %q", raw)
		}
		p := strings.TrimPrefix(strings.TrimSuffix(u.Path, ".git"), "/")
		if p == "" {
			return "", fmt.Errorf("invalid git URL %q: missing repository path", raw)
		}
		canon := strings.ToLower(u.Host) + "/" + p
		if err := ValidatePackagePath(canon); err != nil {
			return "", fmt.Errorf("invalid git URL %q: %w", raw, err)
		}
		return canon, nil
	}

	if isSCPGitURL(s) {
		trimmed := strings.TrimRight(s, "/")
		at := strings.IndexByte(trimmed, '@')
		colon := strings.IndexByte(trimmed, ':')
		host := strings.ToLower(trimmed[at+1 : colon])
		p := strings.TrimPrefix(strings.TrimSuffix(trimmed[colon+1:], ".git"), "/")
		if host == "" || p == "" {
			return "", fmt.Errorf("invalid SSH git URL %q", raw)
		}
		canon := host + "/" + p
		if err := ValidatePackagePath(canon); err != nil {
			return "", fmt.Errorf("invalid SSH git URL %q: %w", raw, err)
		}
		return canon, nil
	}

	// Schemeless path: normalize host case when first segment looks like a host.
	clean := strings.TrimSuffix(strings.TrimRight(s, "/"), ".git")
	if err := ValidatePackagePath(clean); err != nil {
		return "", err
	}
	parts := strings.Split(clean, "/")
	if strings.Contains(parts[0], ".") {
		parts[0] = strings.ToLower(parts[0])
	}
	return strings.Join(parts, "/"), nil
}

// ValidatePackageName checks that name is a valid single-segment package and
// command name safe for both Sero imports and CLI executables:
// matches [a-zA-Z_][a-zA-Z0-9_-]* and excludes reserved names (core, Nil, true, false).
func ValidatePackageName(name string) error {
	if name == "" {
		return fmt.Errorf("package name must not be empty")
	}
	if name == "core" {
		return fmt.Errorf("package name %q is reserved for the standard library", name)
	}
	if name == "Nil" || name == "true" || name == "false" {
		return fmt.Errorf("package name %q is a reserved literal", name)
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		if i == 0 {
			if !isLetter && c != '_' {
				return fmt.Errorf("package name %q must start with a letter or '_' and contain only letters, digits, '_', or '-'", name)
			}
		} else if !isLetter && !isDigit && c != '_' && c != '-' {
			return fmt.Errorf("package name %q must contain only letters, digits, '_', or '-'", name)
		}
	}
	return nil
}

// ValidateManifestURI checks that uri is a canonical https:// web URL identifying
// a package (e.g. "https://github.com/alice/sero-chore").
func ValidateManifestURI(raw string) error {
	if raw == "" {
		return fmt.Errorf("package uri must not be empty")
	}
	if strings.ContainsAny(raw, " \t\r\n\\") {
		return fmt.Errorf("package uri %q must not contain whitespace or backslashes", raw)
	}
	if !strings.HasPrefix(raw, "https://") {
		return fmt.Errorf("package uri %q must start with \"https://\"", raw)
	}
	if strings.HasSuffix(raw, "/") {
		return fmt.Errorf("package uri %q must not end with '/'", raw)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid package uri %q: %w", raw, err)
	}
	if u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("invalid package uri %q: expected https://<host>/<path>", raw)
	}
	if u.User != nil {
		return fmt.Errorf("package uri %q must not contain user credentials", raw)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("package uri %q must not contain query parameters or fragments", raw)
	}
	p := strings.TrimPrefix(u.Path, "/")
	if p == "" {
		return fmt.Errorf("invalid package uri %q: missing repository path", raw)
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("package uri %q contains invalid path segment %q", raw, seg)
		}
	}
	if _, err := CanonicalPackagePath(raw); err != nil {
		return fmt.Errorf("invalid package uri %q: %w", raw, err)
	}
	return nil
}

// DeriveNameFromURI extracts a default package name from the final non-vN path
// segment of a valid https:// package URI (stripping a trailing ".git").
func DeriveNameFromURI(rawURI string) (string, error) {
	if err := ValidateManifestURI(rawURI); err != nil {
		return "", err
	}
	canon, err := CanonicalPackagePath(rawURI)
	if err != nil {
		return "", err
	}
	segs := strings.Split(canon, "/")
	idx := len(segs) - 1
	if idx > 1 && isMajorVersionSegment(segs[idx]) {
		idx--
	}
	candidate := segs[idx]
	if err := ValidatePackageName(candidate); err != nil {
		return "", fmt.Errorf("cannot derive valid package name from %q: %w", rawURI, err)
	}
	return candidate, nil
}

func isMajorVersionSegment(seg string) bool {
	if len(seg) < 2 || seg[0] != 'v' {
		return false
	}
	for i := 1; i < len(seg); i++ {
		if seg[i] < '0' || seg[i] > '9' {
			return false
		}
	}
	return true
}

// ValidatePackagePath validates a canonical package path used in lockfiles
// or referenced as a canonical replace key.
func ValidatePackagePath(p string) error {
	if p == "" {
		return fmt.Errorf("package path must not be empty")
	}
	if strings.ContainsAny(p, " \t\r\n\\") {
		return fmt.Errorf("package path %q must not contain whitespace or backslashes", p)
	}
	if strings.HasPrefix(p, "file://") {
		u, err := url.Parse(p)
		if err != nil || u.Path == "" {
			return fmt.Errorf("invalid file:// package path %q", p)
		}
		return nil
	}
	if strings.HasPrefix(p, "/") || strings.HasSuffix(p, "/") {
		return fmt.Errorf("package path %q must not start or end with '/'", p)
	}
	if p == "core" || strings.HasPrefix(p, "core/") {
		return fmt.Errorf("package path %q is reserved for the standard library", p)
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("package path %q contains invalid segment %q", p, seg)
		}
	}
	return nil
}

func hasExplicitGitScheme(s string) bool {
	return strings.HasPrefix(s, "https://") ||
		strings.HasPrefix(s, "http://") ||
		strings.HasPrefix(s, "ssh://") ||
		strings.HasPrefix(s, "file://") ||
		strings.HasPrefix(s, "git://")
}

func isSCPGitURL(s string) bool {
	if strings.Contains(s, "://") {
		return false
	}
	at := strings.IndexByte(s, '@')
	colon := strings.IndexByte(s, ':')
	return at > 0 && colon > at+1 && colon < len(s)-1
}
