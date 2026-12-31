package pkgmgr

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

func buildReplaceTable(absRootDir string, rootManifest *Manifest, loadLocal func(string) (*Manifest, error)) (map[string]resolvedReplace, error) {
	replaces := make(map[string]resolvedReplace, len(rootManifest.Replace))
	for _, rule := range rootManifest.Replace {
		var targetCanon string
		if rule.KeyIsAlias {
			dep, _, found := rootManifest.FindDep(rule.Key, true)
			if !found {
				return nil, fmt.Errorf("replace alias %q does not match any direct dependency in deps or dev_deps", rule.Key)
			}
			var err error
			targetCanon, err = depCanonicalPath(absRootDir, dep, loadLocal)
			if err != nil {
				return nil, fmt.Errorf("replace alias %q: %w", rule.Key, err)
			}
		} else {
			var err error
			targetCanon, err = CanonicalPackagePath(rule.Key)
			if err != nil {
				return nil, fmt.Errorf("replace %q: %w", rule.Key, err)
			}
		}

		if _, dup := replaces[targetCanon]; dup {
			return nil, fmt.Errorf("duplicate replace rule targeting package %q", targetCanon)
		}

		var rep resolvedReplace
		switch rule.Target.Kind {
		case DepPath:
			dir, err := resolveLocalPath(absRootDir, rule.Target.Path)
			if err != nil {
				return nil, fmt.Errorf("replace %q: %w", rule.Key, err)
			}
			rep = resolvedReplace{
				IsLocal: true,
				Dir:     dir,
			}
		case DepGitVersion:
			gitURL, err := NormalizeGitURL(rule.Target.Git)
			if err != nil {
				return nil, fmt.Errorf("replace %q: %w", rule.Key, err)
			}
			parsed, err := ParseSemver(rule.Target.Version)
			if err != nil {
				return nil, fmt.Errorf("replace %q: %w", rule.Key, err)
			}
			rep = resolvedReplace{
				IsLocal:   false,
				GitURL:    gitURL,
				Version:   rule.Target.Version,
				ParsedVer: parsed,
			}
		case DepGitRev:
			gitURL, err := NormalizeGitURL(rule.Target.Git)
			if err != nil {
				return nil, fmt.Errorf("replace %q: %w", rule.Key, err)
			}
			rep = resolvedReplace{
				IsLocal: false,
				GitURL:  gitURL,
				Rev:     strings.ToLower(rule.Target.Rev),
			}
		}

		replaces[targetCanon] = rep
	}
	return replaces, nil
}

func collectRootRevPins(rootManifest *Manifest, includeDev bool, replaces map[string]resolvedReplace) (map[string]string, error) {
	pins := make(map[string]string)
	rootVers := make(map[string]string)
	checkList := func(deps []DepSpec) error {
		for _, dep := range deps {
			if dep.Kind == DepPath {
				continue
			}
			canon, err := CanonicalPackagePath(dep.Git)
			if err != nil {
				return err
			}
			if _, replaced := replaces[canon]; replaced {
				continue
			}
			if dep.Kind == DepGitVersion {
				rootVers[canon] = dep.Version
				if pin, hasPin := pins[canon]; hasPin {
					return fmt.Errorf("conflicting :version (%s) and :rev (%s) for %q in root %s", dep.Version, pin, canon, ManifestFile)
				}
				continue
			}
			rev := strings.ToLower(dep.Rev)
			if ver, hasVer := rootVers[canon]; hasVer {
				return fmt.Errorf("conflicting :version (%s) and :rev (%s) for %q in root %s", ver, rev, canon, ManifestFile)
			}
			if prev, exists := pins[canon]; exists {
				longer, ok := reconcileRevs(prev, rev)
				if !ok {
					return fmt.Errorf("conflicting :rev pins for %q in root %s: %s vs %s", canon, ManifestFile, prev, rev)
				}
				pins[canon] = longer
			} else {
				pins[canon] = rev
			}
		}
		return nil
	}
	if err := checkList(rootManifest.Deps); err != nil {
		return nil, err
	}
	if includeDev {
		if err := checkList(rootManifest.DevDeps); err != nil {
			return nil, err
		}
	}
	return pins, nil
}

func buildRequirement(cur *ResolvedPackage, dep DepSpec, loadLocal func(string) (*Manifest, error)) (pkgSelection, string, error) {
	switch dep.Kind {
	case DepPath:
		if !cur.IsLocal {
			return pkgSelection{}, "", fmt.Errorf("remote package %q cannot declare local :path dependency %q", cur.CanonicalPath, dep.Alias)
		}
		dir, err := resolveLocalPath(cur.Dir, dep.Path)
		if err != nil {
			return pkgSelection{}, "", fmt.Errorf("dependency %q in %q: %w", dep.Alias, cur.CanonicalPath, err)
		}
		targetManifest, err := loadLocal(dir)
		if err != nil {
			return pkgSelection{}, "", fmt.Errorf("cannot load local :path dependency %q (%s) from %q: %w", dep.Alias, dir, cur.CanonicalPath, err)
		}
		targetCanon := targetManifest.CanonicalID()
		return pkgSelection{
			CanonicalPath: targetCanon,
			IsLocal:       true,
			Dir:           dir,
		}, targetCanon, nil

	case DepGitVersion:
		canon, err := CanonicalPackagePath(dep.Git)
		if err != nil {
			return pkgSelection{}, "", err
		}
		gitURL, err := NormalizeGitURL(dep.Git)
		if err != nil {
			return pkgSelection{}, "", err
		}
		ver, err := ParseSemver(dep.Version)
		if err != nil {
			return pkgSelection{}, "", err
		}
		return pkgSelection{
			CanonicalPath: canon,
			IsLocal:       false,
			GitURL:        gitURL,
			Version:       dep.Version,
			ParsedVer:     ver,
		}, canon, nil

	case DepGitRev:
		canon, err := CanonicalPackagePath(dep.Git)
		if err != nil {
			return pkgSelection{}, "", err
		}
		gitURL, err := NormalizeGitURL(dep.Git)
		if err != nil {
			return pkgSelection{}, "", err
		}
		return pkgSelection{
			CanonicalPath: canon,
			IsLocal:       false,
			GitURL:        gitURL,
			Rev:           strings.ToLower(dep.Rev),
		}, canon, nil

	default:
		return pkgSelection{}, "", fmt.Errorf("unknown dependency kind for %q", dep.Alias)
	}
}

func depCanonicalPath(baseDir string, dep DepSpec, loadLocal func(string) (*Manifest, error)) (string, error) {
	if dep.Kind == DepPath {
		dir, err := resolveLocalPath(baseDir, dep.Path)
		if err != nil {
			return "", err
		}
		m, err := loadLocal(dir)
		if err != nil {
			return "", err
		}
		return m.CanonicalID(), nil
	}
	return CanonicalPackagePath(dep.Git)
}

func resolveLocalPath(baseDir, relPath string) (string, error) {
	if filepath.IsAbs(relPath) {
		return filepath.Clean(relPath), nil
	}
	if baseDir == "" {
		return "", fmt.Errorf("cannot resolve relative :path %q without a package directory", relPath)
	}
	return filepath.Clean(filepath.Join(baseDir, relPath)), nil
}

func selectionFromReplace(canon string, rep resolvedReplace, reqBy string) *pkgSelection {
	return &pkgSelection{
		CanonicalPath: canon,
		IsLocal:       rep.IsLocal,
		Replaced:      true,
		Dir:           rep.Dir,
		GitURL:        rep.GitURL,
		Version:       rep.Version,
		ParsedVer:     rep.ParsedVer,
		Rev:           rep.Rev,
		RequiredBy:    reqBy,
	}
}

func newSelection(canon string, req pkgSelection, reqBy string) *pkgSelection {
	cp := req
	cp.CanonicalPath = canon
	cp.RequiredBy = reqBy
	return &cp
}

func mergeSelection(existing *pkgSelection, req pkgSelection, reqBy string, rootRevPins map[string]string) (upgraded bool, err error) {
	if existing.IsLocal && req.IsLocal {
		if existing.Dir != req.Dir {
			return false, fmt.Errorf("conflicting local :path directories for %q: %s (from %s) vs %s (from %s)",
				existing.CanonicalPath, existing.Dir, existing.RequiredBy, req.Dir, reqBy)
		}
		return false, nil
	}
	if existing.IsLocal != req.IsLocal {
		return false, fmt.Errorf("conflicting local :path and remote :git requirements for %q (from %s and %s); use a root replace rule to unify them",
			existing.CanonicalPath, existing.RequiredBy, reqBy)
	}

	// If root explicitly pinned a :rev for this canonical package, it overrides
	// transitive :version or :rev requirements.
	if _, pinnedByRoot := rootRevPins[existing.CanonicalPath]; pinnedByRoot {
		return false, nil
	}

	switch {
	case existing.Version != "" && req.Version != "":
		if !existing.ParsedVer.CompatibleWith(req.ParsedVer) {
			higherMajor := existing.ParsedVer.Major
			if req.ParsedVer.Major > higherMajor {
				higherMajor = req.ParsedVer.Major
			}
			return false, fmt.Errorf("incompatible major versions for %q: %s (from %s) vs %s (from %s); major versions must use distinct package paths (e.g. %s/v%d)",
				existing.CanonicalPath, existing.Version, existing.RequiredBy, req.Version, reqBy, existing.CanonicalPath, higherMajor)
		}
		if req.ParsedVer.Compare(existing.ParsedVer) > 0 {
			existing.Version = req.Version
			existing.ParsedVer = req.ParsedVer
			existing.RequiredBy = reqBy
			return true, nil
		}
		return false, nil

	case existing.Rev != "" && req.Rev != "":
		longer, ok := reconcileRevs(existing.Rev, req.Rev)
		if !ok {
			return false, fmt.Errorf("conflicting :rev pins for %q: %s (from %s) vs %s (from %s); resolve by pinning :rev or adding a replace rule in root %s",
				existing.CanonicalPath, existing.Rev, existing.RequiredBy, req.Rev, reqBy, ManifestFile)
		}
		if longer != existing.Rev {
			existing.Rev = longer
		}
		return false, nil

	default:
		return false, fmt.Errorf("conflicting :version and :rev requirements for %q: %s (from %s) vs %s (from %s); resolve by pinning :rev or adding a replace rule in root %s",
			existing.CanonicalPath,
			formatRef(existing.Version, existing.Rev), existing.RequiredBy,
			formatRef(req.Version, req.Rev), reqBy,
			ManifestFile)
	}
}

// reconcileRevs returns the longer SHA if a and b match (exact match or prefix
// match of short vs full SHA).
func reconcileRevs(a, b string) (string, bool) {
	al := strings.ToLower(a)
	bl := strings.ToLower(b)
	if al == bl {
		return al, true
	}
	if strings.HasPrefix(al, bl) {
		return al, true
	}
	if strings.HasPrefix(bl, al) {
		return bl, true
	}
	return "", false
}

func formatRef(version, rev string) string {
	if version != "" {
		return version
	}
	if rev != "" {
		return "rev " + rev
	}
	return "(unspecified)"
}

func detectPackageCycles(rootCanon string, pkgs map[string]*ResolvedPackage) error {
	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	state := make(map[string]int, len(pkgs))
	var stack []string

	var dfs func(canon string) error
	dfs = func(canon string) error {
		state[canon] = visiting
		stack = append(stack, canon)

		pkg := pkgs[canon]
		if pkg != nil {
			aliases := make([]string, 0, len(pkg.AliasToCanonical))
			for alias := range pkg.AliasToCanonical {
				aliases = append(aliases, alias)
			}
			sort.Strings(aliases)

			for _, alias := range aliases {
				next := pkg.AliasToCanonical[alias]
				if state[next] == visiting {
					startIdx := 0
					for i, n := range stack {
						if n == next {
							startIdx = i
							break
						}
					}
					cycle := append(append([]string{}, stack[startIdx:]...), next)
					return fmt.Errorf("package dependency cycle detected: %s", strings.Join(cycle, " -> "))
				}
				if state[next] == unvisited {
					if err := dfs(next); err != nil {
						return err
					}
				}
			}
		}

		stack = stack[:len(stack)-1]
		state[canon] = visited
		return nil
	}

	return dfs(rootCanon)
}
