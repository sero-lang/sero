package workspace

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/sero-lang/sero/evaluator"
	"github.com/sero-lang/sero/pkgmgr"
)

// Workspace maintains open-document VFS overlays, per-workspace isolated module
// caches, dependency graphs, read-only core/ materialization, and workspace-wide
// file indexes for `sero lsp`.
type Workspace struct {
	mu           sync.Mutex
	rootDirs     []string
	rootAliases  []rootAlias                // canonical root -> client-facing root (longest canonical prefix first)
	clientPaths  map[string]string          // canonical cleanPath -> client-facing abs clean path
	overlays     map[string]string          // clean abs path -> live editor content
	versions     map[string]int             // clean abs path -> LSP document version
	modules      map[string]*AnalyzedModule // canonical ModuleKey -> analyzed module
	fileToModKey map[string]string          // clean abs path -> owning ModuleKey
	xdnFiles     map[string]*FileIndex      // clean abs path -> XDN FileIndex
	reverseDeps  map[string]map[string]bool // depModKey -> set of importerModKeys
	graphs       map[string]*cachedGraph    // "root|dev" -> resolved PackageGraph
	coreDir      string
	coreIsCache  bool
	cacheRoot    string
	indexedAll   bool
}

type rootAlias struct {
	canonical string
	client    string
}

type cachedGraph struct {
	graph   *pkgmgr.PackageGraph
	pkgRoot string
}

// New creates a new Workspace rooted at rootDirs (empty slice falls back to cwd on demand).
func New(rootDirs ...string) *Workspace {
	cacheRoot, _ := pkgmgr.CacheRoot()
	if cacheRoot != "" {
		cacheRoot = cleanPath(cacheRoot)
	}
	w := &Workspace{
		clientPaths:  make(map[string]string),
		overlays:     make(map[string]string),
		versions:     make(map[string]int),
		modules:      make(map[string]*AnalyzedModule),
		fileToModKey: make(map[string]string),
		xdnFiles:     make(map[string]*FileIndex),
		reverseDeps:  make(map[string]map[string]bool),
		graphs:       make(map[string]*cachedGraph),
		cacheRoot:    cacheRoot,
	}
	w.setRootsLocked(rootDirs)
	return w
}

// SetRoots updates the workspace root directories (called from LSP initialize).
func (w *Workspace) SetRoots(rootDirs []string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.setRootsLocked(rootDirs)
	w.coreDir = ""
	w.indexedAll = false
}

func (w *Workspace) setRootsLocked(rootDirs []string) {
	w.rootDirs = w.rootDirs[:0]
	w.rootAliases = w.rootAliases[:0]
	for _, r := range rootDirs {
		if r == "" {
			continue
		}
		canon := cleanPath(r)
		client := absCleanPath(r)
		w.rootDirs = append(w.rootDirs, canon)
		w.rootAliases = append(w.rootAliases, rootAlias{canonical: canon, client: client})
	}
	sort.Slice(w.rootAliases, func(i, j int) bool {
		return len(w.rootAliases[i].canonical) > len(w.rootAliases[j].canonical)
	})
}

func (w *Workspace) recordClientPathLocked(rawPath string) string {
	clean := cleanPath(rawPath)
	if cp := absCleanPath(rawPath); cp != "" && clean != "" {
		w.clientPaths[clean] = cp
	}
	return clean
}

// ClientPath maps an internal canonical path back to the client-facing path
// (preserving symlinked workspace roots and open-buffer URIs on macOS / Linux).
func (w *Workspace) ClientPath(filePath string) string {
	clean := cleanPath(filePath)
	if w == nil || clean == "" {
		return clean
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if cp, ok := w.clientPaths[clean]; ok && cp != "" {
		return cp
	}
	for _, ra := range w.rootAliases {
		if clean == ra.canonical {
			return ra.client
		}
		rel, err := filepath.Rel(ra.canonical, clean)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return filepath.Clean(filepath.Join(ra.client, rel))
		}
	}
	return clean
}

// Roots returns a copy of the configured workspace root directories.
func (w *Workspace) Roots() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]string, len(w.rootDirs))
	copy(out, w.rootDirs)
	return out
}

// IsReadOnly reports whether filePath belongs to read-only stdlib cache or
// third-party cached git dependencies under pkgmgr.CacheRoot().
func (w *Workspace) IsReadOnly(filePath string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	clean := cleanPath(filePath)
	if w.coreIsCache && w.coreDir != "" && IsPathWithin(clean, w.coreDir) {
		return true
	}
	if w.cacheRoot != "" && IsPathWithin(clean, w.cacheRoot) {
		return true
	}
	// If workspace roots are known, files outside all workspace roots are read-only.
	if len(w.rootDirs) > 0 {
		inWorkspace := false
		for _, r := range w.rootDirs {
			if IsPathWithin(clean, r) {
				inWorkspace = true
				break
			}
		}
		if !inWorkspace {
			return true
		}
	}
	return false
}

// IsOpen reports whether filePath currently has an open editor buffer.
func (w *Workspace) IsOpen(filePath string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	_, ok := w.overlays[cleanPath(filePath)]
	return ok
}

// Version returns the latest LSP document version for filePath, if open.
func (w *Workspace) Version(filePath string) (int, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	v, ok := w.versions[cleanPath(filePath)]
	return v, ok
}

// OpenFiles returns all currently open file paths.
func (w *Workspace) OpenFiles() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]string, 0, len(w.overlays))
	for p := range w.overlays {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// DocumentContent returns the active overlay content if open, or reads from disk.
func (w *Workspace) DocumentContent(filePath string) (string, error) {
	w.mu.Lock()
	clean := cleanPath(filePath)
	if content, ok := w.overlays[clean]; ok {
		w.mu.Unlock()
		return content, nil
	}
	w.mu.Unlock()
	data, err := os.ReadFile(clean)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// SetOverlay records an updated editor buffer immediately and marks its owning module
// dirty so any on-demand query sees the latest text while diagnostic publishing can debounce.
func (w *Workspace) SetOverlay(filePath string, version int, content string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	clean := w.recordClientPathLocked(filePath)
	w.overlays[clean] = content
	w.versions[clean] = version
	if strings.HasSuffix(clean, ".xdn") {
		delete(w.xdnFiles, clean)
		return
	}
	if mk, ok := w.fileToModKey[clean]; ok && mk != "" {
		delete(w.modules, mk)
	}
}

// ReanalyzeChanged runs debounced diagnostic analysis for an edited file + open dependents.
func (w *Workspace) ReanalyzeChanged(ctx context.Context, filePath string) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.reanalyzeAfterEditLocked(ctx, cleanPath(filePath), false)
}

// DidOpen registers an open buffer overlay and analyzes the file (and its module).
// Returns all affected file paths whose diagnostics should be published.
func (w *Workspace) DidOpen(ctx context.Context, filePath string, version int, content string) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	clean := w.recordClientPathLocked(filePath)
	w.overlays[clean] = content
	w.versions[clean] = version
	return w.reanalyzeAfterEditLocked(ctx, clean, false)
}

// DidChange updates an open buffer overlay and re-analyzes its module plus any
// currently open transitive dependents.
func (w *Workspace) DidChange(ctx context.Context, filePath string, version int, content string) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	clean := w.recordClientPathLocked(filePath)
	w.overlays[clean] = content
	w.versions[clean] = version
	return w.reanalyzeAfterEditLocked(ctx, clean, false)
}

// DidSave refreshes the saved file/module and ALSO re-analyzes closed workspace
// dependents so workspace-wide breakage appears immediately in the Problems panel.
func (w *Workspace) DidSave(ctx context.Context, filePath string, optionalText *string) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	clean := w.recordClientPathLocked(filePath)
	if optionalText != nil {
		w.overlays[clean] = *optionalText
	}
	return w.reanalyzeAfterEditLocked(ctx, clean, true)
}

// DidClose drops the in-memory overlay so future reads fall back to disk.
func (w *Workspace) DidClose(ctx context.Context, filePath string) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	clean := w.recordClientPathLocked(filePath)
	delete(w.overlays, clean)
	delete(w.versions, clean)
	if strings.HasSuffix(clean, ".xdn") {
		if _, err := os.Stat(clean); err != nil {
			delete(w.xdnFiles, clean)
			return []string{clean}
		}
		return w.reanalyzeAfterEditLocked(ctx, clean, false)
	}
	return w.reanalyzeAfterEditLocked(ctx, clean, false)
}

// DidChangeWatchedFiles handles external filesystem changes to `.sr`, `pkg.xdn`, or `pkg.lock.xdn`.
func (w *Workspace) DidChangeWatchedFiles(ctx context.Context, paths []string) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	affected := make(map[string]bool)
	for _, p := range paths {
		clean := w.recordClientPathLocked(p)
		for _, f := range w.reanalyzeAfterEditLocked(ctx, clean, true) {
			affected[f] = true
		}
	}
	out := make([]string, 0, len(affected))
	for f := range affected {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

// FileIndex returns the analyzed FileIndex for filePath, analyzing it on demand if needed.
func (w *Workspace) FileIndex(ctx context.Context, filePath string) *FileIndex {
	w.mu.Lock()
	defer w.mu.Unlock()
	clean := cleanPath(filePath)
	if strings.HasSuffix(clean, ".xdn") {
		if fi, ok := w.xdnFiles[clean]; ok {
			return fi
		}
		if content, ok := w.readOverlayOrDiskLocked(clean); ok {
			fi := AnalyzeXDN(clean, content)
			w.xdnFiles[clean] = fi
			return fi
		}
		return nil
	}
	if modKey, ok := w.fileToModKey[clean]; ok {
		if am, ok := w.modules[modKey]; ok {
			if fi, ok := am.Files[clean]; ok {
				return fi
			}
		}
	}
	w.analyzeFileLocked(ctx, clean)
	if modKey, ok := w.fileToModKey[clean]; ok {
		if am, ok := w.modules[modKey]; ok {
			return am.Files[clean]
		}
	}
	return nil
}

// AnalyzeTransient analyzes filePath using modifiedText as a one-off transient overlay
// (used by completion after splicing a dummy cursor identifier) without mutating cached state.
func (w *Workspace) AnalyzeTransient(ctx context.Context, filePath, modifiedText string) *FileIndex {
	w.mu.Lock()
	defer w.mu.Unlock()
	clean := cleanPath(filePath)
	if strings.HasSuffix(clean, ".xdn") {
		return AnalyzeXDN(clean, modifiedText)
	}
	sess := &analysisSession{
		ctx:              ctx,
		ws:               w,
		transientPath:    clean,
		transientContent: modifiedText,
		hasTransient:     true,
		sessionCache:     make(map[string]*AnalyzedModule),
		transientModules: make(map[string]*AnalyzedModule),
	}
	am := w.analyzeFileWithSessionLocked(sess, clean)
	if am == nil {
		return nil
	}
	return am.Files[clean]
}

// ModuleByKey returns the cached AnalyzedModule for canonical moduleKey, if loaded.
func (w *Workspace) ModuleByKey(modKey string) *AnalyzedModule {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.modules[modKey]
}

// AllWorkspaceFileIndexes ensures every `.sr` file under all workspace roots has been
// scanned and analyzed (lazily once, then kept up to date by edits/saves), returning
// all FileIndexes in deterministic path order for Find References & Workspace Rename.
func (w *Workspace) AllWorkspaceFileIndexes(ctx context.Context) []*FileIndex {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ensureWorkspaceIndexedLocked(ctx)

	seen := make(map[string]*FileIndex)
	for _, am := range w.modules {
		for p, fi := range am.Files {
			if w.isInWorkspaceLocked(p) {
				seen[p] = fi
			}
		}
	}
	paths := make([]string, 0, len(seen))
	for p := range seen {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	out := make([]*FileIndex, 0, len(paths))
	for _, p := range paths {
		out = append(out, seen[p])
	}
	return out
}

// LocalImportableModules returns candidate local workspace directory module paths
// and pkg.xdn dependency aliases for `import` completion relative to filePath.
func (w *Workspace) LocalImportableModules(filePath string) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	clean := cleanPath(filePath)
	dir := filepath.Dir(clean)
	pkgRoot, _ := pkgmgr.FindPackageRoot(dir)
	if pkgRoot != "" {
		pkgRoot = cleanPath(pkgRoot)
	}
	includeDev := strings.HasSuffix(clean, "_test.sr") || (pkgRoot != "" && pkgmgr.IsDevScopeFile(clean, pkgRoot))
	graph, pkgRoot := w.projectGraphForDirLocked(dir, includeDev)

	seen := make(map[string]bool)
	for _, m := range CoreModuleList() {
		seen[m] = true
	}
	if graph != nil && graph.Root != nil {
		for alias := range graph.Root.AliasToCanonical {
			seen[alias] = true
		}
	}
	searchRoot := ""
	if pkgRoot != "" {
		searchRoot = cleanPath(pkgmgr.PackageSrcDir(pkgRoot))
	} else if len(w.rootDirs) > 0 {
		searchRoot = w.rootDirs[0]
	}
	if searchRoot != "" {
		hasRootSrcFiles := false
		_ = filepath.WalkDir(searchRoot, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				name := d.Name()
				if name == ".git" || name == "node_modules" || (strings.HasPrefix(name, ".") && p != searchRoot) {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(d.Name(), ".sr") && !strings.HasSuffix(d.Name(), "_test.sr") {
				relDir, relErr := filepath.Rel(searchRoot, filepath.Dir(p))
				if relErr == nil && !strings.HasPrefix(relDir, "..") {
					if relDir == "." || relDir == "" {
						hasRootSrcFiles = true
					} else {
						seen[filepath.ToSlash(relDir)] = true
					}
				}
			}
			return nil
		})
		if hasRootSrcFiles && pkgRoot != "" && graph != nil && graph.Root != nil && graph.Root.Manifest != nil && graph.Root.Manifest.Name != "" {
			seen[graph.Root.Manifest.Name] = true
		}
	}
	out := make([]string, 0, len(seen))
	for m := range seen {
		out = append(out, m)
	}
	sort.Strings(out)
	return out
}

// --- Internal helpers (caller must hold w.mu) ---

func (w *Workspace) getOverlayLocked(clean string) (string, bool) {
	c, ok := w.overlays[clean]
	return c, ok
}

func (w *Workspace) readOverlayOrDiskLocked(clean string) (string, bool) {
	if c, ok := w.overlays[clean]; ok {
		return c, true
	}
	data, err := os.ReadFile(clean)
	if err != nil {
		return "", false
	}
	return string(data), true
}

func (w *Workspace) ensureCoreDirLocked() string {
	if w.coreDir != "" {
		return w.coreDir
	}
	var startDir string
	if len(w.rootDirs) > 0 {
		startDir = w.rootDirs[0]
	}
	dir, isCache, err := ResolveCoreDir(startDir)
	if err == nil {
		w.coreDir = dir
		w.coreIsCache = isCache
	}
	return w.coreDir
}

func (w *Workspace) projectGraphForDirLocked(dir string, includeDev bool) (*pkgmgr.PackageGraph, string) {
	pkgRoot, err := pkgmgr.FindPackageRoot(dir)
	if err != nil || pkgRoot == "" {
		return nil, ""
	}
	pkgRoot = cleanPath(pkgRoot)
	key := pkgRoot
	if includeDev {
		key += "|dev"
	}
	if cached, ok := w.graphs[key]; ok {
		return cached.graph, cached.pkgRoot
	}
	graph, root, err := evaluator.LoadProjectGraph(pkgRoot, includeDev)
	if err != nil {
		// Manifest might have temporary syntax errors while being edited; keep graceful nil fallback.
		return nil, pkgRoot
	}
	w.graphs[key] = &cachedGraph{graph: graph, pkgRoot: cleanPath(root)}
	return graph, cleanPath(root)
}

func (w *Workspace) isInWorkspaceLocked(filePath string) bool {
	if len(w.rootDirs) == 0 {
		return true
	}
	for _, r := range w.rootDirs {
		if IsPathWithin(filePath, r) {
			return true
		}
	}
	return false
}

func (w *Workspace) storeAnalyzedModuleLocked(am *AnalyzedModule) {
	if am == nil {
		return
	}
	// Clean old reverse dependency edges for this module before recording new ones.
	if old, exists := w.modules[am.ModuleKey]; exists && old != nil {
		for dep := range old.Imports {
			if rev, ok := w.reverseDeps[dep]; ok {
				delete(rev, am.ModuleKey)
			}
		}
		for oldFile := range old.Files {
			if _, stillPresent := am.Files[oldFile]; !stillPresent {
				delete(w.fileToModKey, oldFile)
			}
		}
	}
	w.modules[am.ModuleKey] = am
	for p := range am.Files {
		w.fileToModKey[p] = am.ModuleKey
	}
	for dep := range am.Imports {
		rev, ok := w.reverseDeps[dep]
		if !ok {
			rev = make(map[string]bool)
			w.reverseDeps[dep] = rev
		}
		rev[am.ModuleKey] = true
	}
}

func (w *Workspace) reanalyzeAfterEditLocked(ctx context.Context, cleanPathStr string, includeClosedDependents bool) []string {
	base := filepath.Base(cleanPathStr)
	if strings.HasSuffix(cleanPathStr, ".xdn") {
		if content, ok := w.readOverlayOrDiskLocked(cleanPathStr); ok {
			w.xdnFiles[cleanPathStr] = AnalyzeXDN(cleanPathStr, content)
		}
		affected := []string{cleanPathStr}
		if base == pkgmgr.ManifestFile || base == pkgmgr.LockFile {
			// Invalidate package graphs and cached user modules when manifest/lockfile changes.
			w.graphs = make(map[string]*cachedGraph)
			for k, am := range w.modules {
				if !am.IsCore {
					delete(w.modules, k)
				}
			}
			for openPath := range w.overlays {
				if strings.HasSuffix(openPath, ".sr") {
					w.analyzeFileLocked(ctx, openPath)
					affected = append(affected, openPath)
				}
			}
		}
		sort.Strings(affected)
		return affected
	}

	if !strings.HasSuffix(cleanPathStr, ".sr") {
		return nil
	}

	// Ensure workspace files are indexed when saving so closed workspace dependents are known!
	if includeClosedDependents {
		w.ensureWorkspaceIndexedLocked(ctx)
	}

	// Determine canonical module key of edited file and collect transitive dependents.
	editedModKey := w.moduleKeyForFileLocked(cleanPathStr)
	toInvalidate := w.collectTransitiveDependentsLocked(editedModKey)
	toInvalidate[editedModKey] = true

	// Record which files belong to invalidated modules before clearing cache.
	depFiles := make(map[string]bool)
	for mk := range toInvalidate {
		if am, ok := w.modules[mk]; ok && am != nil {
			for p := range am.Files {
				if mk == editedModKey || includeClosedDependents || w.overlays[p] != "" {
					depFiles[p] = true
				}
			}
		}
		delete(w.modules, mk)
	}

	// Re-analyze edited file/module first.
	affected := make(map[string]bool)
	if am := w.analyzeFileLocked(ctx, cleanPathStr); am != nil {
		for p := range am.Files {
			affected[p] = true
		}
	} else {
		affected[cleanPathStr] = true
	}

	// Re-analyze dependent files (open dependents on didChange; open + closed workspace dependents on didSave).
	for p := range depFiles {
		if affected[p] {
			continue
		}
		if !includeClosedDependents {
			if _, isOpen := w.overlays[p]; !isOpen {
				continue
			}
		}
		if _, err := os.Stat(p); err != nil {
			if _, isOpen := w.overlays[p]; !isOpen {
				continue
			}
		}
		if am := w.analyzeFileLocked(ctx, p); am != nil {
			for fp := range am.Files {
				affected[fp] = true
			}
		}
	}

	out := make([]string, 0, len(affected))
	for p := range affected {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func (w *Workspace) collectTransitiveDependentsLocked(modKey string) map[string]bool {
	visited := make(map[string]bool)
	if modKey == "" {
		return visited
	}
	queue := []string{modKey}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for dep := range w.reverseDeps[cur] {
			if !visited[dep] {
				visited[dep] = true
				queue = append(queue, dep)
			}
		}
	}
	return visited
}

func (w *Workspace) moduleKeyForFileLocked(clean string) string {
	if mk, ok := w.fileToModKey[clean]; ok && mk != "" {
		return mk
	}
	dir := filepath.Dir(clean)
	coreDir := w.ensureCoreDirLocked()
	if strings.HasSuffix(clean, "_test.sr") {
		graph, pkgRoot := w.projectGraphForDirLocked(dir, true)
		if pkgRoot != "" && graph != nil && graph.Root != nil {
			if rel, err := filepath.Rel(pkgRoot, clean); err == nil && !strings.HasPrefix(rel, "..") {
				return "file:" + graph.Root.CanonicalPath + "/" + filepath.ToSlash(rel)
			}
		}
		return "file:" + clean
	}
	if coreKey, isCore := coreModuleKeyForDir(dir, coreDir); isCore {
		return coreKey
	}
	pkgRoot, _ := pkgmgr.FindPackageRoot(dir)
	if pkgRoot != "" {
		pkgRoot = cleanPath(pkgRoot)
		if pkgmgr.IsPackageMainFile(clean, pkgRoot) || !pkgmgr.IsWithinSrc(clean, pkgRoot) {
			includeDev := pkgmgr.IsDevScopeFile(clean, pkgRoot)
			graph, _ := w.projectGraphForDirLocked(dir, includeDev)
			if graph != nil && graph.Root != nil {
				if rel, err := filepath.Rel(pkgRoot, clean); err == nil && !strings.HasPrefix(rel, "..") {
					return "file:" + graph.Root.CanonicalPath + "/" + filepath.ToSlash(rel)
				}
			}
			return "file:" + clean
		}
	}
	graph, pkgRoot := w.projectGraphForDirLocked(dir, false)
	mk, _, _, _, _ := moduleIdentityForDir(dir, graph, pkgRoot, coreDir)
	return mk
}

func (w *Workspace) analyzeFileLocked(ctx context.Context, clean string) *AnalyzedModule {
	sess := &analysisSession{
		ctx:          ctx,
		ws:           w,
		sessionCache: make(map[string]*AnalyzedModule),
	}
	return w.analyzeFileWithSessionLocked(sess, clean)
}

func (w *Workspace) analyzeFileWithSessionLocked(sess *analysisSession, clean string) *AnalyzedModule {
	if strings.HasSuffix(clean, "_test.sr") {
		am, err := sess.analyzeSingleFile(clean, true)
		if err != nil {
			return nil
		}
		if !sess.hasTransient {
			w.storeAnalyzedModuleLocked(am)
		}
		return am
	}

	dir := filepath.Dir(clean)
	coreDir := w.ensureCoreDirLocked()
	_, isCore := coreModuleKeyForDir(dir, coreDir)
	if !isCore {
		pkgRoot, _ := pkgmgr.FindPackageRoot(dir)
		if pkgRoot == "" {
			// Standalone script outside any pkg.xdn project and outside core/.
			am, err := sess.analyzeSingleFile(clean, false)
			if err != nil {
				return nil
			}
			if !sess.hasTransient {
				w.storeAnalyzedModuleLocked(am)
			}
			return am
		}
		pkgRoot = cleanPath(pkgRoot)
		if pkgmgr.IsPackageMainFile(clean, pkgRoot) {
			// Root main.sr is a standalone runtime entrypoint (no dev_deps).
			am, err := sess.analyzeSingleFile(clean, false)
			if err != nil {
				return nil
			}
			if !sess.hasTransient {
				w.storeAnalyzedModuleLocked(am)
			}
			return am
		}
		if !pkgmgr.IsWithinSrc(clean, pkgRoot) {
			// Any other .sr outside src/ (e.g. root chores.sr, scripts/*.sr) is an
			// isolated dev script with deps + dev_deps + own src/ access.
			am, err := sess.analyzeSingleFile(clean, true)
			if err != nil {
				return nil
			}
			if !sess.hasTransient {
				w.storeAnalyzedModuleLocked(am)
			}
			return am
		}
	}

	graph, pkgRoot := w.projectGraphForDirLocked(dir, false)
	moduleKey, displayName, packageID, preloadKey, isCore := moduleIdentityForDir(dir, graph, pkgRoot, coreDir)
	sources, err := sess.collectDirSources(dir)
	if err != nil {
		return nil
	}
	childCtx := evaluator.ModuleContext{
		Graph:        graph,
		CurrentPkg:   packageID,
		CurrentDir:   cleanPath(dir),
		CycleStack:   []string{moduleKey},
		CycleDisplay: []string{displayName},
	}
	am, err := sess.analyzeSources(moduleKey, displayName, packageID, preloadKey, cleanPath(dir), isCore, sources, childCtx)
	if err != nil {
		return nil
	}
	if !sess.hasTransient {
		w.storeAnalyzedModuleLocked(am)
	}
	return am
}

func (w *Workspace) ensureWorkspaceIndexedLocked(ctx context.Context) {
	if w.indexedAll {
		return
	}
	w.indexedAll = true
	for _, root := range w.rootDirs {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				name := d.Name()
				if name == ".git" || name == "node_modules" || name == "editors" || (strings.HasPrefix(name, ".") && p != root) {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(d.Name(), ".sr") {
				return nil
			}
			clean := cleanPath(p)
			if mk, ok := w.fileToModKey[clean]; ok {
				if _, loaded := w.modules[mk]; loaded {
					return nil
				}
			}
			w.analyzeFileLocked(ctx, clean)
			return nil
		})
	}
}
