package evaluator

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/pkgmgr"
	"github.com/sero-lang/sero/typechecker"
)

// ModuleContext carries caller-scoped resolution context for `import` forms:
// the active package graph, importing package identity, importing directory
// (for file-relative imports), optional delegated tool package identity, and
// the active load stack for cycle detection.
type ModuleContext struct {
	Graph        *pkgmgr.PackageGraph
	CurrentPkg   string
	CurrentDir   string
	ToolPkg      string
	CycleStack   []string
	CycleDisplay []string
}

type resolvedModuleTarget struct {
	CanonicalKey string // global module cache key
	PackageID    string // canonical package path owning this module
	DisplayName  string // human-readable name for Module.String() and diagnostics
	PreloadKey   string // key for NativeModulePreloader lookup
	DiskDir      string // filesystem directory when loaded from disk
	EmbedFS      fs.FS  // non-nil when loaded from a registered embedded module fs.FS
	EmbedDir     string // embedded subdir inside core.FS or EmbedFS
	IsCore       bool
}

// OfflineManifestSourceFactory builds a strictly offline ManifestSource for
// LoadProjectGraph, validating remote dependencies against pkg.lock.xdn and
// SHA-256 verified trees in the global cache.
var OfflineManifestSourceFactory func(pkgRoot string) pkgmgr.ManifestSource = pkgmgr.NewOfflineManifestSource

// LoadProjectGraph locates the nearest pkg.xdn walking up from startDir and
// resolves the project's dependency graph strictly offline. Returns (nil, "", nil)
// when no pkg.xdn exists (standalone script mode).
func LoadProjectGraph(startDir string, includeDev bool) (*pkgmgr.PackageGraph, string, error) {
	pkgRoot, err := pkgmgr.FindPackageRoot(startDir)
	if err != nil {
		return nil, "", err
	}
	if pkgRoot == "" {
		return nil, "", nil
	}
	manifest, err := pkgmgr.LoadManifest(pkgRoot)
	if err != nil {
		return nil, "", err
	}
	var source pkgmgr.ManifestSource
	if OfflineManifestSourceFactory != nil {
		source = OfflineManifestSourceFactory(pkgRoot)
	}
	graph, err := pkgmgr.ResolveGraph(pkgRoot, manifest, pkgmgr.ResolveOptions{
		IncludeDevDeps: includeDev,
		RemoteSource:   source,
	})
	if err != nil {
		return nil, "", err
	}
	return graph, pkgRoot, nil
}

// DefaultModuleContext builds a root-level ModuleContext from ProcessContext and cwd.
func DefaultModuleContext() ModuleContext {
	graph := currentPackageGraph()
	dir := currentScriptDir()
	if dir == "" {
		if wd, err := os.Getwd(); err == nil {
			dir = wd
		}
	}
	mc := ModuleContext{
		Graph:      graph,
		CurrentDir: cleanRealPath(dir),
		ToolPkg:    currentToolPkg(),
	}
	if graph != nil && graph.Root != nil {
		mc.CurrentPkg = graph.Root.CanonicalPath
		if mc.CurrentDir == "" {
			mc.CurrentDir = cleanRealPath(graph.Root.Dir)
		}
	} else if mc.CurrentDir != "" {
		mc.CurrentPkg = "dir:" + mc.CurrentDir
	}
	return mc
}

// ModuleContextForModule builds a ModuleContext scoped to an existing module.
func ModuleContextForModule(mod *ast.Module) ModuleContext {
	mc := DefaultModuleContext()
	if mod == nil {
		return mc
	}
	mc.ToolPkg = ""
	if mod.PackageID != "" {
		mc.CurrentPkg = mod.PackageID
	}
	if mod.Dir != "" {
		mc.CurrentDir = cleanRealPath(mod.Dir)
	}
	if mod.ModuleKey != "" {
		mc.CycleStack = []string{mod.ModuleKey}
		mc.CycleDisplay = []string{mod.String()}
	}
	return mc
}

// MakeModuleLoader returns a typechecker.ModuleLoader bound to caller.
func MakeModuleLoader(caller ModuleContext) typechecker.ModuleLoader {
	return func(rawPath string) (*ast.Module, error) {
		return LoadModuleWithContext(rawPath, caller)
	}
}

func resolveModuleTarget(rawPath string, caller ModuleContext) (*resolvedModuleTarget, error) {
	if rawPath == "." || strings.HasPrefix(rawPath, "./") || strings.HasPrefix(rawPath, "../") {
		return resolveRelativeModule(rawPath, caller)
	}
	if rawPath == "core" || strings.HasPrefix(rawPath, "core/") {
		return resolveCoreModule(rawPath, caller)
	}
	if spec, ok := lookupEmbeddedModule(rawPath); ok {
		return &resolvedModuleTarget{
			CanonicalKey: "embed:" + rawPath,
			PackageID:    "embed:" + rawPath,
			DisplayName:  rawPath,
			PreloadKey:   rawPath,
			EmbedFS:      spec.fsys,
			EmbedDir:     spec.dir,
		}, nil
	}
	if caller.Graph != nil && caller.CurrentPkg != "" {
		if curPkg, ok := caller.Graph.Packages[caller.CurrentPkg]; ok {
			return resolvePackageBareModule(rawPath, curPkg, caller)
		}
	}
	return resolveStandaloneBareModule(rawPath, caller)
}

func resolveCoreModule(rawPath string, caller ModuleContext) (*resolvedModuleTarget, error) {
	subPath := ""
	if strings.HasPrefix(rawPath, "core/") {
		subPath = strings.TrimPrefix(rawPath, "core/")
	}
	if hasInternalSegment(subPath) && caller.CurrentPkg != "core" {
		return nil, fmt.Errorf("cannot import internal module %q from outside package \"core\"", rawPath)
	}
	embedDir := "."
	if subPath != "" {
		embedDir = subPath
	}
	return &resolvedModuleTarget{
		CanonicalKey: rawPath,
		PackageID:    "core",
		DisplayName:  rawPath,
		PreloadKey:   rawPath,
		EmbedDir:     embedDir,
		IsCore:       true,
	}, nil
}

func resolveRelativeModule(rawPath string, caller ModuleContext) (*resolvedModuleTarget, error) {
	baseDir := caller.CurrentDir
	if baseDir == "" {
		baseDir = currentScriptDir()
	}
	if baseDir == "" {
		if wd, err := os.Getwd(); err == nil {
			baseDir = wd
		}
	}
	if baseDir == "" {
		return nil, fmt.Errorf("cannot resolve relative import %q: no base directory available", rawPath)
	}
	baseDir = cleanRealPath(baseDir)
	targetDir := cleanRealPath(filepath.Join(baseDir, filepath.FromSlash(rawPath)))

	if caller.Graph != nil && caller.CurrentPkg != "" {
		if curPkg, ok := caller.Graph.Packages[caller.CurrentPkg]; ok && curPkg.Dir != "" {
			pkgRoot := cleanRealPath(curPkg.Dir)
			srcRoot := cleanRealPath(pkgmgr.PackageSrcDir(pkgRoot))
			if rel, within := relPathWithin(targetDir, srcRoot); within {
				canonKey := canonicalPackageModuleKey(curPkg, rel)
				display := rel
				if display == "" {
					if curPkg.Manifest != nil && curPkg.Manifest.Name != "" {
						display = curPkg.Manifest.Name
					} else {
						display = curPkg.CanonicalPath
					}
				}
				return &resolvedModuleTarget{
					CanonicalKey: canonKey,
					PackageID:    curPkg.CanonicalPath,
					DisplayName:  display,
					PreloadKey:   rawPath,
					DiskDir:      targetDir,
				}, nil
			}
			// Escapes the importing package's src/ directory.
			if !curPkg.IsLocal {
				return nil, fmt.Errorf("relative import %q escapes package root of remote package %q", rawPath, curPkg.CanonicalPath)
			}
			if _, within := relPathWithin(targetDir, pkgRoot); within {
				return &resolvedModuleTarget{
					CanonicalKey: "dir:" + targetDir,
					PackageID:    curPkg.CanonicalPath,
					DisplayName:  rawPath,
					PreloadKey:   rawPath,
					DiskDir:      targetDir,
				}, nil
			}
		}
	}

	// Local escape or standalone script relative import.
	if hasInternalSegment(rawPath) && caller.CurrentPkg != "" {
		// Escaping a package into another directory's internal/ is forbidden.
		return nil, fmt.Errorf("cannot import internal module %q from outside its defining package", rawPath)
	}
	pkgID := caller.CurrentPkg
	if pkgID == "" {
		pkgID = "dir:" + baseDir
	}
	return &resolvedModuleTarget{
		CanonicalKey: "dir:" + targetDir,
		PackageID:    pkgID,
		DisplayName:  rawPath,
		PreloadKey:   rawPath,
		DiskDir:      targetDir,
	}, nil
}

func resolveDepAliasTarget(rawPath, firstSeg, subPath string, ownerPkg *pkgmgr.ResolvedPackage, caller ModuleContext) (*resolvedModuleTarget, bool, error) {
	depCanon, isAlias := ownerPkg.AliasToCanonical[firstSeg]
	if !isAlias {
		return nil, false, nil
	}
	// Enforce alias-vs-local-directory ambiguity check against src/<alias>.
	if ownerPkg.Dir != "" {
		localCandidate := filepath.Join(pkgmgr.PackageSrcDir(ownerPkg.Dir), firstSeg)
		if info, err := os.Stat(localCandidate); err == nil && info.IsDir() {
			return nil, true, fmt.Errorf("ambiguous import %q: %q matches both dependency alias in %s and local directory \"src/%s\"",
				rawPath, firstSeg, pkgmgr.ManifestFile, firstSeg)
		}
	}

	depPkg := caller.Graph.Packages[depCanon]
	if depPkg == nil {
		return nil, true, fmt.Errorf("cannot load module %s: dependency %q (%s) is missing from resolved package graph", rawPath, firstSeg, depCanon)
	}
	if hasInternalSegment(subPath) && depPkg.CanonicalPath != ownerPkg.CanonicalPath {
		return nil, true, fmt.Errorf("cannot import internal module %q from package %q (internal modules are private to package %q)",
			rawPath, ownerPkg.CanonicalPath, depPkg.CanonicalPath)
	}
	if depPkg.Dir == "" {
		return nil, true, fmt.Errorf("cannot load module %s: package %q is not materialized in cache; run 'sero pkg sync'", rawPath, depPkg.CanonicalPath)
	}

	targetDir := cleanRealPath(pkgmgr.PackageSrcDir(depPkg.Dir))
	if subPath != "" {
		targetDir = cleanRealPath(filepath.Join(targetDir, filepath.FromSlash(subPath)))
	}
	return &resolvedModuleTarget{
		CanonicalKey: canonicalPackageModuleKey(depPkg, subPath),
		PackageID:    depPkg.CanonicalPath,
		DisplayName:  rawPath,
		PreloadKey:   rawPath,
		DiskDir:      targetDir,
	}, true, nil
}

func resolvePackageBareModule(rawPath string, curPkg *pkgmgr.ResolvedPackage, caller ModuleContext) (*resolvedModuleTarget, error) {
	segs := strings.Split(rawPath, "/")
	firstSeg := segs[0]
	subPath := strings.Join(segs[1:], "/")

	if target, matched, err := resolveDepAliasTarget(rawPath, firstSeg, subPath, curPkg, caller); matched {
		return target, err
	}

	// Give a clear diagnostic when runtime code tries to import a dev_deps alias.
	if curPkg.IsRoot && curPkg.Manifest != nil {
		for _, devDep := range curPkg.Manifest.DevDeps {
			if devDep.Alias == firstSeg {
				return nil, fmt.Errorf("cannot import dev dependency %q (%s): dev_deps are only available in tests, REPL, and dev files outside src/", rawPath, firstSeg)
			}
		}
	}

	// Self-package import: `import <name>` -> <pkgRoot>/src, `import <name>/<sub>` -> <pkgRoot>/src/<sub>.
	if curPkg.Manifest != nil && firstSeg == curPkg.Manifest.Name {
		if curPkg.Dir == "" {
			return nil, fmt.Errorf("cannot load module %s: package %q has no directory on disk", rawPath, curPkg.CanonicalPath)
		}
		targetDir := cleanRealPath(pkgmgr.PackageSrcDir(curPkg.Dir))
		if subPath != "" {
			targetDir = cleanRealPath(filepath.Join(targetDir, filepath.FromSlash(subPath)))
		}
		return &resolvedModuleTarget{
			CanonicalKey: canonicalPackageModuleKey(curPkg, subPath),
			PackageID:    curPkg.CanonicalPath,
			DisplayName:  rawPath,
			PreloadKey:   rawPath,
			DiskDir:      targetDir,
		}, nil
	}

	// Delegated tool execution (`sero run <alias>` / `sero run --app`): allow the
	// tool's root main.sr to resolve its own self-name, its own runtime deps, and
	// its own src/ submodules even when running inside a consumer project's graph.
	if caller.ToolPkg != "" && caller.ToolPkg != curPkg.CanonicalPath {
		if toolPkg := caller.Graph.Packages[caller.ToolPkg]; toolPkg != nil && toolPkg.Dir != "" {
			if toolPkg.Manifest != nil && firstSeg == toolPkg.Manifest.Name {
				targetDir := cleanRealPath(pkgmgr.PackageSrcDir(toolPkg.Dir))
				if subPath != "" {
					targetDir = cleanRealPath(filepath.Join(targetDir, filepath.FromSlash(subPath)))
				}
				return &resolvedModuleTarget{
					CanonicalKey: canonicalPackageModuleKey(toolPkg, subPath),
					PackageID:    toolPkg.CanonicalPath,
					DisplayName:  rawPath,
					PreloadKey:   rawPath,
					DiskDir:      targetDir,
				}, nil
			}
			if target, matched, err := resolveDepAliasTarget(rawPath, firstSeg, subPath, toolPkg, caller); matched {
				return target, err
			}
			// Fall back to toolPkg's own src/<rawPath> only if curPkg has no src/<rawPath>.
			curCandidate := ""
			if curPkg.Dir != "" {
				curCandidate = filepath.Join(pkgmgr.PackageSrcDir(curPkg.Dir), filepath.FromSlash(rawPath))
			}
			if curCandidate == "" || !isExistingDir(curCandidate) {
				toolCandidate := cleanRealPath(filepath.Join(pkgmgr.PackageSrcDir(toolPkg.Dir), filepath.FromSlash(rawPath)))
				if isExistingDir(toolCandidate) {
					return &resolvedModuleTarget{
						CanonicalKey: canonicalPackageModuleKey(toolPkg, rawPath),
						PackageID:    toolPkg.CanonicalPath,
						DisplayName:  rawPath,
						PreloadKey:   rawPath,
						DiskDir:      toolCandidate,
					}, nil
				}
			}
		}
	}

	// Local module inside the importing package's src/ directory.
	if curPkg.Dir == "" {
		return nil, fmt.Errorf("cannot load module %s: package %q has no directory on disk", rawPath, curPkg.CanonicalPath)
	}
	targetDir := cleanRealPath(filepath.Join(pkgmgr.PackageSrcDir(curPkg.Dir), filepath.FromSlash(rawPath)))
	return &resolvedModuleTarget{
		CanonicalKey: canonicalPackageModuleKey(curPkg, rawPath),
		PackageID:    curPkg.CanonicalPath,
		DisplayName:  rawPath,
		PreloadKey:   rawPath,
		DiskDir:      targetDir,
	}, nil
}

func isExistingDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func resolveStandaloneBareModule(rawPath string, caller ModuleContext) (*resolvedModuleTarget, error) {
	bases, err := standaloneSearchBases(caller.CurrentDir)
	if err != nil {
		return nil, err
	}
	var lastErr error
	for _, base := range bases {
		diskDir := cleanRealPath(filepath.Join(base, filepath.FromSlash(rawPath)))
		info, statErr := os.Stat(diskDir)
		if statErr == nil && info.IsDir() {
			return &resolvedModuleTarget{
				CanonicalKey: "dir:" + diskDir,
				PackageID:    "dir:" + cleanRealPath(base),
				DisplayName:  rawPath,
				PreloadKey:   rawPath,
				DiskDir:      diskDir,
			}, nil
		}
		lastErr = statErr
	}
	return nil, fmt.Errorf("cannot load module %s: %w", rawPath, lastErr)
}

func standaloneSearchBases(callerDir string) ([]string, error) {
	bases := make([]string, 0, 4)
	addBase := func(dir string) {
		if dir == "" {
			return
		}
		clean := cleanRealPath(dir)
		for _, existing := range bases {
			if existing == clean {
				return
			}
		}
		bases = append(bases, clean)
	}

	addBase(callerDir)
	addBase(currentScriptDir())
	if pkgRoot, err := GetProjectRoot(); err == nil && pkgRoot != "" {
		addBase(pkgRoot)
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		addBase(wd)
	}
	return bases, nil
}

func canonicalPackageModuleKey(pkg *pkgmgr.ResolvedPackage, subPath string) string {
	var base string
	if pkg.IsLocal {
		base = "pkg:" + pkg.CanonicalPath + "@local"
	} else if pkg.Version != "" {
		base = "pkg:" + pkg.CanonicalPath + "@" + pkg.Version
	} else if pkg.Rev != "" {
		base = "pkg:" + pkg.CanonicalPath + "@" + pkg.Rev
	} else {
		base = "pkg:" + pkg.CanonicalPath
	}
	sub := strings.Trim(filepath.ToSlash(subPath), "/")
	if sub == "" || sub == "." {
		return base
	}
	return base + "/" + sub
}

func hasInternalSegment(slashPath string) bool {
	if slashPath == "" {
		return false
	}
	for _, seg := range strings.Split(filepath.ToSlash(slashPath), "/") {
		if seg == "internal" {
			return true
		}
	}
	return false
}

func relPathWithin(targetDir, rootDir string) (string, bool) {
	rel, err := filepath.Rel(rootDir, targetDir)
	if err != nil {
		return "", false
	}
	slash := filepath.ToSlash(filepath.Clean(rel))
	if slash == ".." || strings.HasPrefix(slash, "../") {
		return "", false
	}
	if slash == "." {
		return "", true
	}
	return slash, true
}

func cleanRealPath(p string) string {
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
	return filepath.Clean(abs)
}
