package pkgmgr

import (
	"fmt"
	"path/filepath"
	"sort"
)

const maxMVSIterations = 512

// ManifestSource loads manifests for remote git dependencies during MVS resolution.
// The returned dir may be empty when resolving abstractly without a populated cache,
// or point to the materialized package directory in the local cache.
type ManifestSource interface {
	LoadRemoteManifest(canonicalPath, gitURL, version, rev string) (manifest *Manifest, dir string, err error)
}

// versionSeeder is an optional interface a ManifestSource may implement to seed
// initial MVS version floors from an existing lockfile so diamond dependencies
// converge in one pass without fetching intermediate lower versions. Any seeded
// floor above the active graph's true maximum is still pruned by the stale-floor
// pass and validated strictly against the source.
type versionSeeder interface {
	SeedVersions() map[string]Semver
}

// ResolveOptions configures dependency graph resolution.
type ResolveOptions struct {
	// IncludeDevDeps activates the root package's dev_deps (used by sero test,
	// REPL, and sero pkg sync; false for sero run). Transitive dev_deps are never loaded.
	IncludeDevDeps bool
	// RemoteSource loads transitive manifests for remote git packages.
	// May be nil for local-only (:path / local replace) projects.
	RemoteSource ManifestSource
	// RootCanonicalOverride, when non-empty, overrides rootManifest.CanonicalID()
	// as the root package's CanonicalPath (used for installed remote packages
	// whose manifest may omit `uri`).
	RootCanonicalOverride string
}

// ResolvedPackage describes a single package in the resolved dependency graph.
type ResolvedPackage struct {
	CanonicalPath    string
	Dir              string
	GitURL           string
	Version          string
	Rev              string
	IsRoot           bool
	IsLocal          bool
	Replaced         bool
	Manifest         *Manifest
	AliasToCanonical map[string]string
	DevAliases       map[string]bool
}

// PackageGraph is the deterministically resolved single-version dependency graph.
type PackageGraph struct {
	Root     *ResolvedPackage
	Packages map[string]*ResolvedPackage // canonicalPath -> package (includes Root)
	Order    []string                    // sorted non-root canonical paths
	Warnings []string
}

type resolvedReplace struct {
	IsLocal   bool
	Dir       string
	GitURL    string
	Version   string
	ParsedVer Semver
	Rev       string
}

type pkgSelection struct {
	CanonicalPath string
	IsLocal       bool
	Replaced      bool
	Dir           string
	GitURL        string
	Version       string
	ParsedVer     Semver
	Rev           string
	RequiredBy    string
}

type remoteCacheKey struct {
	canonical string
	gitURL    string
	version   string
	rev       string
}

type cachedRemoteManifest struct {
	manifest *Manifest
	dir      string
}

// ResolveGraph resolves a root package's full transitive dependency graph using
// Go-style Minimal Version Selection (MVS), root-only replace overrides, local
// :path restrictions, and explicit cycle detection.
func ResolveGraph(rootDir string, rootManifest *Manifest, opts ResolveOptions) (*PackageGraph, error) {
	if err := ValidateManifest(rootManifest); err != nil {
		return nil, fmt.Errorf("invalid root manifest: %w", err)
	}

	absRootDir := ""
	if rootDir != "" {
		abs, err := filepath.Abs(rootDir)
		if err != nil {
			return nil, fmt.Errorf("cannot resolve root directory %q: %w", rootDir, err)
		}
		absRootDir = filepath.Clean(abs)
	}

	if err := ValidateManifestOnDir(rootManifest, absRootDir, true, opts.IncludeDevDeps); err != nil {
		return nil, err
	}

	localCache := make(map[string]*Manifest)
	if absRootDir != "" {
		localCache[absRootDir] = rootManifest
	}
	loadLocal := func(dir string) (*Manifest, error) {
		clean := filepath.Clean(dir)
		if m, ok := localCache[clean]; ok {
			return m, nil
		}
		m, err := LoadManifest(clean)
		if err != nil {
			return nil, err
		}
		localCache[clean] = m
		return m, nil
	}

	remoteCache := make(map[remoteCacheKey]cachedRemoteManifest)
	loadRemote := func(canonical, gitURL, version, rev string) (*Manifest, string, error) {
		key := remoteCacheKey{canonical: canonical, gitURL: gitURL, version: version, rev: rev}
		if hit, ok := remoteCache[key]; ok {
			return hit.manifest, hit.dir, nil
		}
		if opts.RemoteSource == nil {
			return nil, "", fmt.Errorf("cannot resolve remote dependency %q (%s): no remote manifest source configured", canonical, formatRef(version, rev))
		}
		m, dir, err := opts.RemoteSource.LoadRemoteManifest(canonical, gitURL, version, rev)
		if err != nil {
			return nil, "", fmt.Errorf("failed to load manifest for %q (%s): %w", canonical, formatRef(version, rev), err)
		}
		if err := ValidateManifest(m); err != nil {
			return nil, "", fmt.Errorf("invalid manifest for %q (%s): %w", canonical, formatRef(version, rev), err)
		}
		remoteCache[key] = cachedRemoteManifest{manifest: m, dir: dir}
		return m, dir, nil
	}

	replaces, err := buildReplaceTable(absRootDir, rootManifest, loadLocal)
	if err != nil {
		return nil, err
	}

	rootRevPins, err := collectRootRevPins(rootManifest, opts.IncludeDevDeps, replaces)
	if err != nil {
		return nil, err
	}

	// upgrades stores the highest semver floor discovered per canonical path across
	// fixed-point iterations so MVS upgrades monotonically and prunes stale edges.
	upgrades := make(map[string]Semver)
	if seeder, ok := opts.RemoteSource.(versionSeeder); ok {
		for canon, v := range seeder.SeedVersions() {
			upgrades[canon] = v
		}
	}

	for iter := 0; iter < maxMVSIterations; iter++ {
		upgraded := false
		var firstConflict error
		recordConflict := func(err error) {
			if firstConflict == nil {
				firstConflict = err
			}
		}

		rootCanon := rootManifest.CanonicalID()
		if opts.RootCanonicalOverride != "" {
			rootCanon = opts.RootCanonicalOverride
		}
		rootPkg := &ResolvedPackage{
			CanonicalPath:    rootCanon,
			Dir:              absRootDir,
			IsRoot:           true,
			IsLocal:          true,
			Manifest:         rootManifest,
			AliasToCanonical: make(map[string]string),
			DevAliases:       make(map[string]bool),
		}

		reachable := map[string]*ResolvedPackage{
			rootPkg.CanonicalPath: rootPkg,
		}
		iterSel := make(map[string]*pkgSelection)
		// iterMaxReq tracks the highest semver actually requested by an active edge
		// in this iteration (excluding floors from prior iterations), so dropped
		// transitive deps never leave a stale elevated floor behind.
		iterMaxReq := make(map[string]Semver)
		recordReqVer := func(canon string, v Semver) {
			if prev, ok := iterMaxReq[canon]; !ok || (prev.CompatibleWith(v) && v.Compare(prev) > 0) {
				iterMaxReq[canon] = v
			}
		}
		seenWarn := make(map[string]bool)
		var warnings []string
		addWarning := func(msg string) {
			if !seenWarn[msg] {
				seenWarn[msg] = true
				warnings = append(warnings, msg)
			}
		}

		queue := []*ResolvedPackage{rootPkg}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]

			type depEntry struct {
				spec  DepSpec
				isDev bool
			}
			var entries []depEntry
			for _, d := range cur.Manifest.Deps {
				entries = append(entries, depEntry{spec: d, isDev: false})
			}
			if cur.IsRoot && opts.IncludeDevDeps {
				for _, d := range cur.Manifest.DevDeps {
					entries = append(entries, depEntry{spec: d, isDev: true})
				}
			}

			for _, entry := range entries {
				dep := entry.spec
				req, targetCanon, err := buildRequirement(cur, dep, loadLocal)
				if err != nil {
					return nil, err
				}

				cur.AliasToCanonical[dep.Alias] = targetCanon
				if entry.isDev {
					cur.DevAliases[dep.Alias] = true
				}

				// Self-edge back to root: record edge and let cycle detector report the cycle.
				if targetCanon == rootPkg.CanonicalPath {
					continue
				}

				if rep, replaced := replaces[targetCanon]; replaced {
					if _, exists := iterSel[targetCanon]; !exists {
						iterSel[targetCanon] = selectionFromReplace(targetCanon, rep, cur.CanonicalPath)
					}
				} else if existing, exists := iterSel[targetCanon]; !exists {
					if !req.IsLocal && req.Version != "" {
						recordReqVer(targetCanon, req.ParsedVer)
					}
					sel := newSelection(targetCanon, req, cur.CanonicalPath)
					if !sel.IsLocal {
						if pin, hasPin := rootRevPins[targetCanon]; hasPin {
							sel.Version = ""
							sel.ParsedVer = Semver{}
							sel.Rev = pin
						} else if sel.Version != "" {
							if floor, hasFloor := upgrades[targetCanon]; hasFloor && sel.ParsedVer.CompatibleWith(floor) && floor.Compare(sel.ParsedVer) > 0 {
								sel.ParsedVer = floor
								sel.Version = floor.String()
							}
						}
					}
					iterSel[targetCanon] = sel
				} else {
					if !req.IsLocal && req.Version != "" {
						recordReqVer(targetCanon, req.ParsedVer)
					}
					didUpgrade, conflictErr := mergeSelection(existing, req, cur.CanonicalPath, rootRevPins)
					if conflictErr != nil {
						recordConflict(conflictErr)
						continue
					}
					if didUpgrade {
						upgrades[targetCanon] = existing.ParsedVer
						upgraded = true
					}
					if pkg, ok := reachable[targetCanon]; ok && !existing.IsLocal && existing.Rev != "" {
						pkg.Rev = existing.Rev
					}
				}

				if _, already := reachable[targetCanon]; already {
					continue
				}

				sel := iterSel[targetCanon]
				var targetManifest *Manifest
				var targetDir string
				if sel.IsLocal {
					targetDir = sel.Dir
					targetManifest, err = loadLocal(targetDir)
					if err != nil {
						return nil, fmt.Errorf("cannot load local dependency %q at %s: %w", targetCanon, targetDir, err)
					}
				} else {
					targetManifest, targetDir, err = loadRemote(sel.CanonicalPath, sel.GitURL, sel.Version, sel.Rev)
					if err != nil {
						return nil, err
					}
				}

				if err := ValidateManifestOnDir(targetManifest, targetDir, sel.IsLocal, false); err != nil {
					return nil, err
				}
				if len(targetManifest.Replace) > 0 {
					addWarning(fmt.Sprintf("ignoring replace rules in non-root package %q", sel.CanonicalPath))
				}

				resolved := &ResolvedPackage{
					CanonicalPath:    sel.CanonicalPath,
					Dir:              targetDir,
					GitURL:           sel.GitURL,
					Version:          sel.Version,
					Rev:              sel.Rev,
					IsRoot:           false,
					IsLocal:          sel.IsLocal,
					Replaced:         sel.Replaced,
					Manifest:         targetManifest,
					AliasToCanonical: make(map[string]string),
					DevAliases:       make(map[string]bool),
				}
				reachable[targetCanon] = resolved
				queue = append(queue, resolved)
			}
		}

		if upgraded {
			continue
		}
		if firstConflict != nil {
			return nil, firstConflict
		}

		// Verify no stale floor from a pruned pre-upgrade edge elevated a package
		// above the true maximum requested by the active graph.
		staleFloor := false
		for canon, sel := range iterSel {
			if sel.IsLocal || sel.Replaced || sel.Version == "" {
				continue
			}
			if actualMax, ok := iterMaxReq[canon]; ok && sel.ParsedVer.Compare(actualMax) > 0 {
				upgrades[canon] = actualMax
				staleFloor = true
			}
		}
		if staleFloor {
			continue
		}

		if err := detectPackageCycles(rootPkg.CanonicalPath, reachable); err != nil {
			return nil, err
		}

		order := make([]string, 0, len(reachable)-1)
		for canon := range reachable {
			if canon != rootPkg.CanonicalPath {
				order = append(order, canon)
			}
		}
		sort.Strings(order)

		return &PackageGraph{
			Root:     rootPkg,
			Packages: reachable,
			Order:    order,
			Warnings: warnings,
		}, nil
	}

	return nil, fmt.Errorf("dependency resolution did not converge after %d MVS iterations", maxMVSIterations)
}
