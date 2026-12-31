package pkgmgr

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sero-lang/sero/ast"
)

// AppVersion is the supported schema version for installed app.xdn metadata files.
const AppVersion = 1

const (
	AppSourceGit   = "git"
	AppSourceLocal = "local"
)

// AppManifest describes one installed Sero executable stored under ~/.local/share/sero/apps/<name>/app.xdn.
type AppManifest struct {
	Version       int
	Name          string
	Main          string
	SourceKind    string // AppSourceGit or AppSourceLocal
	CanonicalPath string
	Git           string // git source only: normalized fetch URL
	TagVersion    string // git source only: optional semver tag
	Rev           string // git source only: resolved commit SHA
	SHA256        string // git source only: canonical tree SHA-256 of cached root package
	SourcePath    string // local source only: original local package directory (informational)
}

// LoadAppManifest reads, parses, and validates <appDir>/app.xdn.
func LoadAppManifest(appDir string) (*AppManifest, error) {
	path := filepath.Join(appDir, AppFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseAppManifest(string(data), path)
}

// ParseAppManifest parses XDN app metadata text into a validated AppManifest without evaluation.
func ParseAppManifest(src, filePath string) (*AppManifest, error) {
	program, err := parseXDN(src, filePath)
	if err != nil {
		return nil, err
	}

	app := &AppManifest{}
	seenSection := make(map[string]bool)

	for _, form := range program.Value[1:] {
		list, ok := form.(*ast.List)
		if !ok || len(list.Value) == 0 {
			return nil, xdnErr(filePath, form, "expected top-level app manifest form")
		}
		head, ok := list.Value[0].(*ast.Symbol)
		if !ok {
			return nil, xdnErr(filePath, list.Value[0], "app manifest section name must be a symbol")
		}
		if seenSection[head.Value] {
			return nil, xdnErr(filePath, head, "duplicate %q section in %s", head.Value, AppFile)
		}
		seenSection[head.Value] = true

		switch head.Value {
		case "app_version":
			if len(list.Value) != 2 {
				return nil, xdnErr(filePath, list, "`app_version` expects exactly 1 integer argument")
			}
			numNode, ok := list.Value[1].(*ast.Number)
			if !ok {
				return nil, xdnErr(filePath, list.Value[1], "`app_version` must be an integer")
			}
			app.Version = int(numNode.Value)

		case "name":
			if len(list.Value) != 2 {
				return nil, xdnErr(filePath, list, "`name` expects exactly 1 string argument")
			}
			strNode, ok := list.Value[1].(*ast.String)
			if !ok {
				return nil, xdnErr(filePath, list.Value[1], "`name` must be a string")
			}
			app.Name = strNode.Value

		case "main":
			if len(list.Value) != 2 {
				return nil, xdnErr(filePath, list, "`main` expects exactly 1 string argument")
			}
			strNode, ok := list.Value[1].(*ast.String)
			if !ok {
				return nil, xdnErr(filePath, list.Value[1], "`main` must be a string")
			}
			app.Main = strNode.Value

		case "source":
			if len(list.Value) != 2 {
				return nil, xdnErr(filePath, list, "`source` expects exactly 1 struct literal `{...}`")
			}
			s, ok := list.Value[1].(*ast.Struct)
			if !ok {
				return nil, xdnErr(filePath, list.Value[1], "`source` must be a struct literal `{...}`")
			}
			if err := parseAppSourceStruct(filePath, s, app); err != nil {
				return nil, err
			}

		default:
			return nil, xdnErr(filePath, head, "unknown app manifest section %q (allowed: app_version, name, main, source)", head.Value)
		}
	}

	if err := ValidateAppManifest(app); err != nil {
		if filePath != "" {
			return nil, fmt.Errorf("%s: %w", filePath, err)
		}
		return nil, err
	}
	return app, nil
}

func parseAppSourceStruct(filePath string, s *ast.Struct, app *AppManifest) error {
	for _, k := range sortedStructKeys(s) {
		field := s.Entries[k]
		strNode, ok := field.Value.(*ast.String)
		if !ok {
			return xdnErr(filePath, field.Value, "source field %s must be a string", k)
		}
		switch k {
		case ":kind":
			app.SourceKind = strNode.Value
		case ":canonical":
			app.CanonicalPath = strNode.Value
		case ":git":
			app.Git = strNode.Value
		case ":version":
			app.TagVersion = strNode.Value
		case ":rev":
			app.Rev = strings.ToLower(strNode.Value)
		case ":sha256":
			app.SHA256 = strings.ToLower(strNode.Value)
		case ":path":
			app.SourcePath = strNode.Value
		default:
			return xdnErr(filePath, field.Key, "unknown source field %s", k)
		}
	}
	return nil
}

// ValidateAppManifest checks structural and semantic invariants of an AppManifest.
func ValidateAppManifest(app *AppManifest) error {
	if app == nil {
		return fmt.Errorf("app manifest is nil")
	}
	if app.Version == 0 {
		return fmt.Errorf("missing required `app_version` declaration")
	}
	if app.Version != AppVersion {
		return fmt.Errorf("unsupported app_version %d (supported: %d)", app.Version, AppVersion)
	}
	if err := ValidatePackageName(app.Name); err != nil {
		return err
	}
	if err := ValidateMainPath(app.Main); err != nil {
		return err
	}
	if err := ValidatePackagePath(app.CanonicalPath); err != nil {
		return fmt.Errorf("source :canonical: %w", err)
	}
	switch app.SourceKind {
	case AppSourceGit:
		if _, err := NormalizeGitURL(app.Git); err != nil {
			return fmt.Errorf("source :git: %w", err)
		}
		if app.TagVersion != "" {
			if _, err := ParseSemver(app.TagVersion); err != nil {
				return fmt.Errorf("source :version: %w", err)
			}
		}
		if !IsValidCommitRev(app.Rev) {
			return fmt.Errorf("source :rev %q: expected 7..64 hex commit SHA", app.Rev)
		}
		if !IsValidSHA256(app.SHA256) {
			return fmt.Errorf("source :sha256 %q: expected 64 lowercase hex characters", app.SHA256)
		}
	case AppSourceLocal:
		// SourcePath is optional/informational; snapshot always lives in <appDir>/src.
	default:
		return fmt.Errorf("invalid source :kind %q (expected %q or %q)", app.SourceKind, AppSourceGit, AppSourceLocal)
	}
	return nil
}

// FormatAppManifest renders app in canonical XDN syntax.
func FormatAppManifest(app *AppManifest) string {
	var b strings.Builder
	fmt.Fprintf(&b, "app_version %d\n", app.Version)
	b.WriteString("name ")
	b.WriteString(formatXDNString(app.Name))
	b.WriteByte('\n')
	b.WriteString("main ")
	b.WriteString(formatXDNString(app.Main))
	b.WriteByte('\n')
	b.WriteString("source {\n")
	fmt.Fprintf(&b, "    :kind %s\n", formatXDNString(app.SourceKind))
	fmt.Fprintf(&b, "    :canonical %s\n", formatXDNString(app.CanonicalPath))
	switch app.SourceKind {
	case AppSourceGit:
		fmt.Fprintf(&b, "    :git %s\n", formatXDNString(app.Git))
		if app.TagVersion != "" {
			fmt.Fprintf(&b, "    :version %s\n", formatXDNString(app.TagVersion))
		}
		fmt.Fprintf(&b, "    :rev %s\n", formatXDNString(strings.ToLower(app.Rev)))
		fmt.Fprintf(&b, "    :sha256 %s\n", formatXDNString(strings.ToLower(app.SHA256)))
	case AppSourceLocal:
		if app.SourcePath != "" {
			fmt.Fprintf(&b, "    :path %s\n", formatXDNString(app.SourcePath))
		}
	}
	b.WriteString("}\n")
	return b.String()
}

// WriteAppManifest validates and atomically writes <appDir>/app.xdn.
func WriteAppManifest(appDir string, app *AppManifest) error {
	if err := ValidateAppManifest(app); err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(appDir, AppFile), []byte(FormatAppManifest(app)))
}

// LoadInstalledAppOffline verifies an installed app bundle strictly offline
// (checking root SHA-256 for remote apps and pkg.lock.xdn SHA-256 digests for
// all transitive remote dependencies) and returns its resolved main .sr file
// path and PackageGraph.
func LoadInstalledAppOffline(appDir, cacheDir string) (string, *PackageGraph, error) {
	cleanAppDir, err := filepath.Abs(appDir)
	if err != nil {
		return "", nil, fmt.Errorf("cannot resolve app directory %q: %w", appDir, err)
	}
	app, err := LoadAppManifest(cleanAppDir)
	if err != nil {
		return "", nil, fmt.Errorf("cannot load installed app metadata: %w", err)
	}

	cacheRoot := cacheDir
	if cacheRoot == "" {
		cacheRoot, err = CacheRoot()
		if err != nil {
			return "", nil, err
		}
	}

	var pkgDir string
	var manifest *Manifest
	var rootOverride string

	switch app.SourceKind {
	case AppSourceGit:
		pkgDir = CacheDirFor(cacheRoot, app.CanonicalPath, app.TagVersion, app.Rev)
		info, statErr := os.Stat(pkgDir)
		if statErr != nil || !info.IsDir() {
			return "", nil, fmt.Errorf("installed app %q cached package not found (%s); re-run 'sero install'", app.Name, pkgDir)
		}
		actualSHA, hashErr := HashDir(pkgDir)
		if hashErr != nil {
			return "", nil, fmt.Errorf("cannot verify installed app %q: %w", app.Name, hashErr)
		}
		if actualSHA != app.SHA256 {
			return "", nil, fmt.Errorf("checksum mismatch for installed app %q: expected %s, got %s; re-run 'sero install'", app.Name, app.SHA256, actualSHA)
		}
		loaded, loadErr := LoadManifest(pkgDir)
		if loadErr != nil {
			return "", nil, fmt.Errorf("cannot load manifest for installed app %q: %w", app.Name, loadErr)
		}
		// Remote installed apps never apply replace rules or dev_deps.
		cp := *loaded
		cp.Replace = nil
		cp.DevDeps = nil
		manifest = &cp
		rootOverride = app.CanonicalPath

	case AppSourceLocal:
		pkgDir = filepath.Join(cleanAppDir, "src")
		loaded, loadErr := LoadManifest(pkgDir)
		if loadErr != nil {
			return "", nil, fmt.Errorf("cannot load snapshot manifest for installed app %q: %w", app.Name, loadErr)
		}
		manifest = loaded

	default:
		return "", nil, fmt.Errorf("unsupported installed app source kind %q", app.SourceKind)
	}

	graph, err := ResolveGraph(pkgDir, manifest, ResolveOptions{
		IncludeDevDeps:        false,
		RemoteSource:          NewOfflineManifestSourceWithLockDir(cleanAppDir, cacheRoot),
		RootCanonicalOverride: rootOverride,
	})
	if err != nil {
		return "", nil, err
	}

	mainFile := filepath.Join(pkgDir, filepath.FromSlash(app.Main))
	info, err := os.Stat(mainFile)
	if err != nil || info.IsDir() {
		return "", nil, fmt.Errorf("installed app %q main entrypoint %q not found", app.Name, app.Main)
	}

	return mainFile, graph, nil
}
