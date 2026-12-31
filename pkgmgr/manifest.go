package pkgmgr

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/lexer"
)

// DepKind classifies how a dependency or replace target is sourced.
type DepKind int

const (
	DepGitVersion DepKind = iota + 1
	DepGitRev
	DepPath
)

// DepSpec represents one dependency entry (in deps or dev_deps) or a replace target.
type DepSpec struct {
	Alias   string
	Kind    DepKind
	Git     string
	Version string
	Rev     string
	Path    string
}

// ReplaceRule represents one root-only replace override entry in pkg.xdn.
type ReplaceRule struct {
	Key        string
	KeyIsAlias bool
	Target     DepSpec
}

// Manifest represents a parsed and validated pkg.xdn package manifest.
type Manifest struct {
	Name    string
	URI     string // optional https:// web URL for canonical package identity
	Main    string
	Deps    []DepSpec
	DevDeps []DepSpec
	Replace []ReplaceRule
}

// CanonicalID returns the package's canonical identity path: the normalized
// canonical path derived from URI when present (e.g. "github.com/alice/chore"),
// or Name for local-only packages.
func (m *Manifest) CanonicalID() string {
	if m == nil {
		return ""
	}
	if m.URI != "" {
		if canon, err := CanonicalPackagePath(m.URI); err == nil {
			return canon
		}
		return m.URI
	}
	return m.Name
}

// LoadManifest reads, parses, and validates <dir>/pkg.xdn.
func LoadManifest(dir string) (*Manifest, error) {
	path := filepath.Join(dir, ManifestFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseManifest(string(data), path)
}

// ParseManifest parses XDN manifest text into a validated Manifest without evaluation.
func ParseManifest(src, filePath string) (*Manifest, error) {
	program, err := parseXDN(src, filePath)
	if err != nil {
		return nil, err
	}

	m := &Manifest{}
	seenSection := make(map[string]bool)

	for _, form := range program.Value[1:] {
		list, ok := form.(*ast.List)
		if !ok || len(list.Value) == 0 {
			return nil, xdnErr(filePath, form, "expected top-level manifest form")
		}
		head, ok := list.Value[0].(*ast.Symbol)
		if !ok {
			return nil, xdnErr(filePath, list.Value[0], "manifest section name must be a symbol")
		}
		if seenSection[head.Value] {
			return nil, xdnErr(filePath, head, "duplicate %q section in %s", head.Value, ManifestFile)
		}
		seenSection[head.Value] = true

		switch head.Value {
		case "name":
			if len(list.Value) != 2 {
				return nil, xdnErr(filePath, list, "`name` expects exactly 1 string argument")
			}
			strNode, ok := list.Value[1].(*ast.String)
			if !ok {
				return nil, xdnErr(filePath, list.Value[1], "`name` must be a string")
			}
			m.Name = strNode.Value

		case "uri":
			if len(list.Value) != 2 {
				return nil, xdnErr(filePath, list, "`uri` expects exactly 1 string argument")
			}
			strNode, ok := list.Value[1].(*ast.String)
			if !ok {
				return nil, xdnErr(filePath, list.Value[1], "`uri` must be a string")
			}
			m.URI = strNode.Value

		case "main":
			if len(list.Value) != 2 {
				return nil, xdnErr(filePath, list, "`main` expects exactly 1 string argument")
			}
			strNode, ok := list.Value[1].(*ast.String)
			if !ok {
				return nil, xdnErr(filePath, list.Value[1], "`main` entrypoint must be a string")
			}
			m.Main = strNode.Value

		case "deps":
			deps, err := parseDepEntries(filePath, list.Value[1:])
			if err != nil {
				return nil, err
			}
			m.Deps = deps

		case "dev_deps":
			deps, err := parseDepEntries(filePath, list.Value[1:])
			if err != nil {
				return nil, err
			}
			m.DevDeps = deps

		case "replace":
			rules, err := parseReplaceEntries(filePath, list.Value[1:])
			if err != nil {
				return nil, err
			}
			m.Replace = rules

		default:
			return nil, xdnErr(filePath, head, "unknown manifest section %q (allowed: name, uri, main, deps, dev_deps, replace)", head.Value)
		}
	}

	if err := ValidateManifest(m); err != nil {
		if filePath != "" {
			return nil, fmt.Errorf("%s: %w", filePath, err)
		}
		return nil, err
	}
	return m, nil
}

// ValidateManifest checks structural and semantic invariants of a Manifest
// (without touching the filesystem).
func ValidateManifest(m *Manifest) error {
	if m == nil {
		return fmt.Errorf("manifest is nil")
	}
	if m.Name == "" {
		return fmt.Errorf("missing required `name` declaration")
	}
	if err := ValidatePackageName(m.Name); err != nil {
		return err
	}
	if m.URI != "" {
		if err := ValidateManifestURI(m.URI); err != nil {
			return err
		}
	}
	if m.Main != "" {
		if err := ValidateMainPath(m.Main); err != nil {
			return err
		}
	}

	seenAliases := make(map[string]string, len(m.Deps)+len(m.DevDeps))
	for _, dep := range m.Deps {
		if err := ValidateImportAlias(dep.Alias); err != nil {
			return fmt.Errorf("deps %q: %w", dep.Alias, err)
		}
		if prev, dup := seenAliases[dep.Alias]; dup {
			return fmt.Errorf("duplicate dependency alias %q (already declared in %s)", dep.Alias, prev)
		}
		seenAliases[dep.Alias] = "deps"
		if err := validateDepSpec(dep); err != nil {
			return fmt.Errorf("deps %q: %w", dep.Alias, err)
		}
	}
	for _, dep := range m.DevDeps {
		if err := ValidateImportAlias(dep.Alias); err != nil {
			return fmt.Errorf("dev_deps %q: %w", dep.Alias, err)
		}
		if prev, dup := seenAliases[dep.Alias]; dup {
			return fmt.Errorf("duplicate dependency alias %q (already declared in %s)", dep.Alias, prev)
		}
		seenAliases[dep.Alias] = "dev_deps"
		if err := validateDepSpec(dep); err != nil {
			return fmt.Errorf("dev_deps %q: %w", dep.Alias, err)
		}
	}

	seenReplaceAlias := make(map[string]bool)
	seenReplacePath := make(map[string]bool)
	for _, rule := range m.Replace {
		if rule.KeyIsAlias {
			if err := ValidateImportAlias(rule.Key); err != nil {
				return fmt.Errorf("replace %q: %w", rule.Key, err)
			}
			if seenReplaceAlias[rule.Key] {
				return fmt.Errorf("duplicate replace rule for alias %q", rule.Key)
			}
			seenReplaceAlias[rule.Key] = true
		} else {
			if strings.HasPrefix(rule.Key, "https://") {
				if err := ValidateManifestURI(rule.Key); err != nil {
					return fmt.Errorf("replace %q: %w", rule.Key, err)
				}
			} else if err := ValidatePackagePath(rule.Key); err != nil {
				return fmt.Errorf("replace %q: %w", rule.Key, err)
			}
			canon, err := CanonicalPackagePath(rule.Key)
			if err != nil {
				return fmt.Errorf("replace %q: %w", rule.Key, err)
			}
			if seenReplacePath[canon] {
				return fmt.Errorf("duplicate replace rule for package %q", rule.Key)
			}
			seenReplacePath[canon] = true
		}
		if err := validateDepSpec(rule.Target); err != nil {
			return fmt.Errorf("replace %q: %w", rule.Key, err)
		}
	}

	return nil
}

// ValidateManifestOnDir validates filesystem-dependent rules for a manifest:
//  1. Remote packages (isLocal == false) cannot declare :path dependencies.
//  2. No dependency alias may collide with a local directory name at dir/<alias>.
func ValidateManifestOnDir(m *Manifest, dir string, isLocal bool, checkDevDeps bool) error {
	pkgID := m.CanonicalID()
	if !isLocal {
		for _, dep := range m.Deps {
			if dep.Kind == DepPath {
				return fmt.Errorf("remote package %q cannot declare local :path dependency %q", pkgID, dep.Alias)
			}
		}
	}

	if dir == "" {
		return nil
	}
	checkAliases := func(section string, deps []DepSpec) error {
		for _, dep := range deps {
			candidate := filepath.Join(dir, dep.Alias)
			if info, err := os.Stat(candidate); err == nil && info.IsDir() {
				return fmt.Errorf("%s alias %q collides with local directory %q in package %q", section, dep.Alias, dep.Alias, pkgID)
			}
		}
		return nil
	}
	if err := checkAliases("deps", m.Deps); err != nil {
		return err
	}
	if checkDevDeps {
		if err := checkAliases("dev_deps", m.DevDeps); err != nil {
			return err
		}
	}
	return nil
}

// ValidateImportAlias checks that alias is a valid single-segment Sero symbol
// allowed as a package dependency alias (no '/', no '.', not "core").
func ValidateImportAlias(alias string) error {
	if alias == "" {
		return fmt.Errorf("dependency alias must not be empty")
	}
	if alias == "core" {
		return fmt.Errorf("dependency alias %q is reserved for the standard library", alias)
	}
	if strings.ContainsAny(alias, "/.") {
		return fmt.Errorf("dependency alias %q must be a single segment (no '/' or '.')", alias)
	}
	if !lexer.IsValidSymbol(alias) {
		return fmt.Errorf("dependency alias %q is not a valid sero symbol", alias)
	}
	return nil
}

// ValidateMainPath verifies that a `main` entrypoint path is a clean relative
// path inside the package root.
func ValidateMainPath(p string) error {
	if p == "" {
		return fmt.Errorf("main entrypoint path must not be empty")
	}
	if strings.ContainsAny(p, "\r\n\t\\") {
		return fmt.Errorf("main entrypoint %q contains invalid characters", p)
	}
	if filepath.IsAbs(p) || strings.HasPrefix(p, "/") {
		return fmt.Errorf("main entrypoint %q must be a relative path", p)
	}
	clean := filepath.ToSlash(filepath.Clean(p))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return fmt.Errorf("main entrypoint %q must stay within the package root", p)
	}
	return nil
}

// FindDep looks up a direct dependency by alias across Deps (and DevDeps when includeDev is true).
func (m *Manifest) FindDep(alias string, includeDev bool) (DepSpec, bool, bool) {
	for _, d := range m.Deps {
		if d.Alias == alias {
			return d, false, true
		}
	}
	if includeDev {
		for _, d := range m.DevDeps {
			if d.Alias == alias {
				return d, true, true
			}
		}
	}
	return DepSpec{}, false, false
}

// HasRemoteDeps reports whether the manifest directly references any remote git
// dependency (or git replace target).
func (m *Manifest) HasRemoteDeps(includeDev bool) bool {
	for _, d := range m.Deps {
		if d.Kind != DepPath {
			return true
		}
	}
	if includeDev {
		for _, d := range m.DevDeps {
			if d.Kind != DepPath {
				return true
			}
		}
	}
	for _, r := range m.Replace {
		if r.Target.Kind != DepPath {
			return true
		}
	}
	return false
}

// FormatManifest renders m in canonical, deterministically sorted XDN syntax.
func FormatManifest(m *Manifest) string {
	var b strings.Builder
	b.WriteString("name ")
	b.WriteString(formatXDNString(m.Name))
	b.WriteByte('\n')
	if m.URI != "" {
		b.WriteString("uri ")
		b.WriteString(formatXDNString(m.URI))
		b.WriteByte('\n')
	}
	if m.Main != "" {
		b.WriteString("main ")
		b.WriteString(formatXDNString(m.Main))
		b.WriteByte('\n')
	}

	writeDepsSection := func(name string, deps []DepSpec) {
		if len(deps) == 0 {
			return
		}
		sorted := make([]DepSpec, len(deps))
		copy(sorted, deps)
		sort.Slice(sorted, func(i, j int) bool {
			return sorted[i].Alias < sorted[j].Alias
		})
		maxLen := 0
		for _, d := range sorted {
			if len(d.Alias) > maxLen {
				maxLen = len(d.Alias)
			}
		}
		b.WriteByte('\n')
		b.WriteString(name)
		b.WriteByte('\n')
		for _, d := range sorted {
			b.WriteString("    ")
			b.WriteString(d.Alias)
			b.WriteString(strings.Repeat(" ", maxLen-len(d.Alias)+1))
			b.WriteString(formatDepSpecStruct(d))
			b.WriteByte('\n')
		}
	}

	writeDepsSection("deps", m.Deps)
	writeDepsSection("dev_deps", m.DevDeps)

	if len(m.Replace) > 0 {
		sorted := make([]ReplaceRule, len(m.Replace))
		copy(sorted, m.Replace)
		sort.Slice(sorted, func(i, j int) bool {
			if sorted[i].KeyIsAlias != sorted[j].KeyIsAlias {
				return sorted[i].KeyIsAlias
			}
			return sorted[i].Key < sorted[j].Key
		})
		b.WriteByte('\n')
		b.WriteString("replace\n")
		for _, r := range sorted {
			b.WriteString("    ")
			if r.KeyIsAlias {
				b.WriteString(r.Key)
			} else {
				b.WriteString(formatXDNString(r.Key))
			}
			b.WriteByte(' ')
			b.WriteString(formatDepSpecStruct(r.Target))
			b.WriteByte('\n')
		}
	}

	return b.String()
}

func formatDepSpecStruct(d DepSpec) string {
	switch d.Kind {
	case DepGitVersion:
		return fmt.Sprintf("{:git %s :version %s}", formatXDNString(d.Git), formatXDNString(d.Version))
	case DepGitRev:
		return fmt.Sprintf("{:git %s :rev %s}", formatXDNString(d.Git), formatXDNString(d.Rev))
	case DepPath:
		return fmt.Sprintf("{:path %s}", formatXDNString(d.Path))
	default:
		return "{}"
	}
}

func parseDepEntries(filePath string, nodes []ast.Node) ([]DepSpec, error) {
	deps := make([]DepSpec, 0, len(nodes))
	for _, n := range nodes {
		entry, ok := n.(*ast.List)
		if !ok || len(entry.Value) != 2 {
			return nil, xdnErr(filePath, n, "dependency entry must be `<alias> {<spec>}`")
		}
		aliasSym, ok := entry.Value[0].(*ast.Symbol)
		if !ok {
			return nil, xdnErr(filePath, entry.Value[0], "dependency alias must be a symbol")
		}
		specStruct, ok := entry.Value[1].(*ast.Struct)
		if !ok {
			return nil, xdnErr(filePath, entry.Value[1], "dependency spec for %q must be a struct literal `{...}`", aliasSym.Value)
		}
		spec, err := parseDepSpecStruct(filePath, specStruct)
		if err != nil {
			return nil, err
		}
		spec.Alias = aliasSym.Value
		deps = append(deps, spec)
	}
	return deps, nil
}

func parseReplaceEntries(filePath string, nodes []ast.Node) ([]ReplaceRule, error) {
	rules := make([]ReplaceRule, 0, len(nodes))
	for _, n := range nodes {
		entry, ok := n.(*ast.List)
		if !ok || len(entry.Value) != 2 {
			return nil, xdnErr(filePath, n, "replace entry must be `<alias|\"canonical/path\"> <\"path\"|{<spec>}>`")
		}

		var rule ReplaceRule
		switch keyNode := entry.Value[0].(type) {
		case *ast.Symbol:
			rule.Key = keyNode.Value
			rule.KeyIsAlias = true
		case *ast.String:
			rule.Key = keyNode.Value
			rule.KeyIsAlias = false
		default:
			return nil, xdnErr(filePath, entry.Value[0], "replace key must be a dependency alias symbol or canonical package path string")
		}

		switch targetNode := entry.Value[1].(type) {
		case *ast.String:
			rule.Target = DepSpec{
				Kind: DepPath,
				Path: targetNode.Value,
			}
		case *ast.Struct:
			spec, err := parseDepSpecStruct(filePath, targetNode)
			if err != nil {
				return nil, err
			}
			rule.Target = spec
		default:
			return nil, xdnErr(filePath, entry.Value[1], "replace target must be a local path string or spec struct `{...}`")
		}

		rules = append(rules, rule)
	}
	return rules, nil
}

func parseDepSpecStruct(filePath string, s *ast.Struct) (DepSpec, error) {
	if len(s.Entries) == 0 {
		return DepSpec{}, xdnErr(filePath, s, "dependency spec struct must not be empty")
	}

	var gitVal, verVal, revVal, pathVal string
	var hasGit, hasVer, hasRev, hasPath bool

	keys := sortedStructKeys(s)
	for _, k := range keys {
		field := s.Entries[k]
		strNode, ok := field.Value.(*ast.String)
		if !ok {
			return DepSpec{}, xdnErr(filePath, field.Value, "spec field %s must be a string", k)
		}
		switch k {
		case ":git":
			hasGit, gitVal = true, strNode.Value
		case ":version":
			hasVer, verVal = true, strNode.Value
		case ":rev":
			hasRev, revVal = true, strNode.Value
		case ":path":
			hasPath, pathVal = true, strNode.Value
		default:
			return DepSpec{}, xdnErr(filePath, field.Key, "unknown dependency spec field %s (allowed: :git, :version, :rev, :path)", k)
		}
	}

	if hasPath {
		if hasGit || hasVer || hasRev {
			return DepSpec{}, xdnErr(filePath, s, ":path cannot be combined with :git, :version, or :rev")
		}
		return DepSpec{Kind: DepPath, Path: pathVal}, nil
	}

	if !hasGit {
		return DepSpec{}, xdnErr(filePath, s, "dependency spec must specify either :path or :git")
	}
	if hasVer && hasRev {
		return DepSpec{}, xdnErr(filePath, s, "dependency spec cannot specify both :version and :rev")
	}
	if !hasVer && !hasRev {
		return DepSpec{}, xdnErr(filePath, s, ":git dependency spec must specify either :version or :rev")
	}
	if hasVer {
		return DepSpec{Kind: DepGitVersion, Git: gitVal, Version: verVal}, nil
	}
	return DepSpec{Kind: DepGitRev, Git: gitVal, Rev: revVal}, nil
}

func validateDepSpec(d DepSpec) error {
	switch d.Kind {
	case DepPath:
		if strings.TrimSpace(d.Path) == "" {
			return fmt.Errorf(":path must not be empty")
		}
		return nil
	case DepGitVersion:
		if _, err := NormalizeGitURL(d.Git); err != nil {
			return err
		}
		if _, err := CanonicalPackagePath(d.Git); err != nil {
			return err
		}
		if _, err := ParseSemver(d.Version); err != nil {
			return err
		}
		return nil
	case DepGitRev:
		if _, err := NormalizeGitURL(d.Git); err != nil {
			return err
		}
		if _, err := CanonicalPackagePath(d.Git); err != nil {
			return err
		}
		if !IsValidCommitRev(d.Rev) {
			return fmt.Errorf("invalid :rev %q: expected 7..64 hex commit SHA", d.Rev)
		}
		return nil
	default:
		return fmt.Errorf("invalid dependency spec kind")
	}
}
