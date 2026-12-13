package pkgmgr

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sero-lang/sero/ast"
)

// LockVersion is the supported schema version for pkg.lock.xdn.
const LockVersion = 1

// LockedPackage records one resolved remote git package in pkg.lock.xdn.
type LockedPackage struct {
	Name    string // canonical package path
	Version string // optional semver tag (empty when pinned strictly by :rev)
	Git     string // normalized fetch URL
	Rev     string // resolved git commit SHA
	SHA256  string // canonical tree SHA-256 digest (64 lowercase hex chars)
}

// Lockfile represents a parsed and validated pkg.lock.xdn lockfile.
type Lockfile struct {
	Version  int
	Packages []LockedPackage
}

// LoadLockfile reads, parses, and validates <dir>/pkg.lock.xdn.
func LoadLockfile(dir string) (*Lockfile, error) {
	path := filepath.Join(dir, LockFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseLockfile(string(data), path)
}

// ParseLockfile parses XDN lockfile text into a validated Lockfile without evaluation.
func ParseLockfile(src, filePath string) (*Lockfile, error) {
	program, err := parseXDN(src, filePath)
	if err != nil {
		return nil, err
	}

	lf := &Lockfile{}
	seenSection := make(map[string]bool)

	for _, form := range program.Value[1:] {
		list, ok := form.(*ast.List)
		if !ok || len(list.Value) == 0 {
			return nil, xdnErr(filePath, form, "expected top-level lockfile form")
		}
		head, ok := list.Value[0].(*ast.Symbol)
		if !ok {
			return nil, xdnErr(filePath, list.Value[0], "lockfile section name must be a symbol")
		}
		if seenSection[head.Value] {
			return nil, xdnErr(filePath, head, "duplicate %q section in %s", head.Value, LockFile)
		}
		seenSection[head.Value] = true

		switch head.Value {
		case "lock_version":
			if len(list.Value) != 2 {
				return nil, xdnErr(filePath, list, "`lock_version` expects exactly 1 integer argument")
			}
			numNode, ok := list.Value[1].(*ast.Number)
			if !ok {
				return nil, xdnErr(filePath, list.Value[1], "`lock_version` must be an integer")
			}
			lf.Version = int(numNode.Value)

		case "packages":
			pkgs, err := parseLockedPackages(filePath, list.Value[1:])
			if err != nil {
				return nil, err
			}
			lf.Packages = pkgs

		default:
			return nil, xdnErr(filePath, head, "unknown lockfile section %q (allowed: lock_version, packages)", head.Value)
		}
	}

	if err := ValidateLockfile(lf); err != nil {
		if filePath != "" {
			return nil, fmt.Errorf("%s: %w", filePath, err)
		}
		return nil, err
	}
	return lf, nil
}

// ValidateLockfile checks schema version, required fields, hashes, and uniqueness.
func ValidateLockfile(lf *Lockfile) error {
	if lf == nil {
		return fmt.Errorf("lockfile is nil")
	}
	if lf.Version == 0 {
		return fmt.Errorf("missing required `lock_version` declaration")
	}
	if lf.Version != LockVersion {
		return fmt.Errorf("unsupported lock_version %d (supported: %d)", lf.Version, LockVersion)
	}

	seen := make(map[string]bool, len(lf.Packages))
	for _, pkg := range lf.Packages {
		if err := ValidatePackagePath(pkg.Name); err != nil {
			return fmt.Errorf("locked package %q: %w", pkg.Name, err)
		}
		if seen[pkg.Name] {
			return fmt.Errorf("duplicate locked package entry for %q", pkg.Name)
		}
		seen[pkg.Name] = true

		if pkg.Version != "" {
			if _, err := ParseSemver(pkg.Version); err != nil {
				return fmt.Errorf("locked package %q: %w", pkg.Name, err)
			}
		}
		if _, err := NormalizeGitURL(pkg.Git); err != nil {
			return fmt.Errorf("locked package %q: %w", pkg.Name, err)
		}
		if !IsValidCommitRev(pkg.Rev) {
			return fmt.Errorf("locked package %q: invalid :rev %q", pkg.Name, pkg.Rev)
		}
		if !IsValidSHA256(pkg.SHA256) {
			return fmt.Errorf("locked package %q: invalid :sha256 %q (expected 64 lowercase hex chars)", pkg.Name, pkg.SHA256)
		}
	}
	return nil
}

// Find looks up a locked package by its canonical package path.
func (lf *Lockfile) Find(canonicalPath string) (LockedPackage, bool) {
	if lf == nil {
		return LockedPackage{}, false
	}
	for _, pkg := range lf.Packages {
		if pkg.Name == canonicalPath {
			return pkg, true
		}
	}
	return LockedPackage{}, false
}

// FormatLockfile renders lf in canonical, deterministically sorted XDN syntax.
func FormatLockfile(lf *Lockfile) string {
	ver := lf.Version
	if ver == 0 {
		ver = LockVersion
	}
	var b strings.Builder
	fmt.Fprintf(&b, "lock_version %d\n", ver)

	if len(lf.Packages) == 0 {
		return b.String()
	}

	sorted := make([]LockedPackage, len(lf.Packages))
	copy(sorted, lf.Packages)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Name < sorted[j].Name
	})

	b.WriteString("\npackages\n")
	for _, pkg := range sorted {
		b.WriteString("    pkg {\n")
		b.WriteString("        :name ")
		b.WriteString(formatXDNString(pkg.Name))
		b.WriteByte('\n')
		if pkg.Version != "" {
			b.WriteString("        :version ")
			b.WriteString(formatXDNString(pkg.Version))
			b.WriteByte('\n')
		}
		b.WriteString("        :git ")
		b.WriteString(formatXDNString(pkg.Git))
		b.WriteByte('\n')
		b.WriteString("        :rev ")
		b.WriteString(formatXDNString(strings.ToLower(pkg.Rev)))
		b.WriteByte('\n')
		b.WriteString("        :sha256 ")
		b.WriteString(formatXDNString(pkg.SHA256))
		b.WriteByte('\n')
		b.WriteString("    }\n")
	}

	return b.String()
}

func parseLockedPackages(filePath string, nodes []ast.Node) ([]LockedPackage, error) {
	pkgs := make([]LockedPackage, 0, len(nodes))
	for _, n := range nodes {
		entry, ok := n.(*ast.List)
		if !ok || len(entry.Value) != 2 {
			return nil, xdnErr(filePath, n, "packages entry must be `pkg {<fields>}`")
		}
		tagSym, ok := entry.Value[0].(*ast.Symbol)
		if !ok || tagSym.Value != "pkg" {
			return nil, xdnErr(filePath, entry.Value[0], "packages entry must begin with `pkg`")
		}
		s, ok := entry.Value[1].(*ast.Struct)
		if !ok {
			return nil, xdnErr(filePath, entry.Value[1], "pkg entry must be a struct literal `{...}`")
		}
		lp, err := parseLockedPackageStruct(filePath, s)
		if err != nil {
			return nil, err
		}
		pkgs = append(pkgs, lp)
	}
	return pkgs, nil
}

func parseLockedPackageStruct(filePath string, s *ast.Struct) (LockedPackage, error) {
	var lp LockedPackage
	var hasName, hasGit, hasRev, hasSHA bool

	for _, k := range sortedStructKeys(s) {
		field := s.Entries[k]
		strNode, ok := field.Value.(*ast.String)
		if !ok {
			return LockedPackage{}, xdnErr(filePath, field.Value, "lockfile pkg field %s must be a string", k)
		}
		switch k {
		case ":name":
			hasName, lp.Name = true, strNode.Value
		case ":version":
			lp.Version = strNode.Value
		case ":git":
			hasGit, lp.Git = true, strNode.Value
		case ":rev":
			hasRev, lp.Rev = true, strNode.Value
		case ":sha256":
			hasSHA, lp.SHA256 = true, strNode.Value
		default:
			return LockedPackage{}, xdnErr(filePath, field.Key, "unknown lockfile pkg field %s (allowed: :name, :version, :git, :rev, :sha256)", k)
		}
	}

	if !hasName {
		return LockedPackage{}, xdnErr(filePath, s, "lockfile pkg entry missing required :name")
	}
	if !hasGit {
		return LockedPackage{}, xdnErr(filePath, s, "lockfile pkg %q missing required :git", lp.Name)
	}
	if !hasRev {
		return LockedPackage{}, xdnErr(filePath, s, "lockfile pkg %q missing required :rev", lp.Name)
	}
	if !hasSHA {
		return LockedPackage{}, xdnErr(filePath, s, "lockfile pkg %q missing required :sha256", lp.Name)
	}
	return lp, nil
}
