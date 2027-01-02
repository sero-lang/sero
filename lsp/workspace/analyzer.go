package workspace

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/evaluator"
	"github.com/sero-lang/sero/lexer"
	"github.com/sero-lang/sero/lsp/protocol"
	"github.com/sero-lang/sero/parser"
	"github.com/sero-lang/sero/pkgmgr"
	"github.com/sero-lang/sero/tokens"
	"github.com/sero-lang/sero/typechecker"
)

// AnalyzedModule holds the cached pure Phase 1 + Phase 2 result for a directory module
// (or standalone script / *_test.sr file).
type AnalyzedModule struct {
	ModuleKey string
	Dir       string
	Module    *ast.Module
	Files     map[string]*FileIndex
	Imports   map[string]bool // canonical ModuleKeys imported by this module
	IsCore    bool
}

type sourceEntry struct {
	name    string
	path    string
	content string
}

// analysisSession executes a pure Phase 1 + Phase 2 pass over modules using an
// immutable overlay snapshot and optional transient single-file override (used
// for mid-keystroke completion without mutating the workspace cache).
type analysisSession struct {
	ctx              context.Context
	ws               *Workspace
	transientPath    string
	transientContent string
	hasTransient     bool
	sessionCache     map[string]*AnalyzedModule
	transientModules map[string]*AnalyzedModule // only used when hasTransient == true
}

func (s *analysisSession) readFile(path string) (string, error) {
	clean := cleanPath(path)
	if s.hasTransient && clean == s.transientPath {
		return s.transientContent, nil
	}
	if content, ok := s.ws.getOverlayLocked(clean); ok {
		return content, nil
	}
	data, err := os.ReadFile(clean)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (s *analysisSession) collectDirSources(dir string) ([]sourceEntry, error) {
	cleanDir := cleanPath(dir)
	seen := make(map[string]string) // filename -> abs path

	if entries, err := os.ReadDir(cleanDir); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			if strings.HasSuffix(name, ".sr") && !strings.HasSuffix(name, "_test.sr") {
				seen[name] = cleanPath(filepath.Join(cleanDir, name))
			}
		}
	}

	// Include any unsaved open overlays living in this directory.
	for p := range s.ws.overlays {
		if filepath.Dir(p) == cleanDir {
			name := filepath.Base(p)
			if strings.HasSuffix(name, ".sr") && !strings.HasSuffix(name, "_test.sr") {
				seen[name] = p
			}
		}
	}
	if s.hasTransient && filepath.Dir(s.transientPath) == cleanDir {
		name := filepath.Base(s.transientPath)
		if strings.HasSuffix(name, ".sr") && !strings.HasSuffix(name, "_test.sr") {
			seen[name] = s.transientPath
		}
	}

	if len(seen) == 0 {
		return nil, fmt.Errorf("no .sr files found in directory %s", cleanDir)
	}

	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)

	out := make([]sourceEntry, 0, len(names))
	for _, name := range names {
		p := seen[name]
		content, err := s.readFile(p)
		if err != nil {
			return nil, err
		}
		out = append(out, sourceEntry{
			name:    name,
			path:    p,
			content: content,
		})
	}
	return out, nil
}

func (s *analysisSession) loadModule(rawPath string, caller evaluator.ModuleContext, importerDeps map[string]bool) (*ast.Module, error) {
	target, err := evaluator.ResolveModuleTarget(rawPath, caller)
	if err != nil {
		return nil, err
	}

	// Cycle check along active call stack.
	for i, key := range caller.CycleStack {
		if key == target.CanonicalKey {
			chain := make([]string, 0, len(caller.CycleDisplay)-i+1)
			for j := i; j < len(caller.CycleStack); j++ {
				if j < len(caller.CycleDisplay) && caller.CycleDisplay[j] != "" {
					chain = append(chain, caller.CycleDisplay[j])
				} else {
					chain = append(chain, caller.CycleStack[j])
				}
			}
			chain = append(chain, target.DisplayName)
			return nil, fmt.Errorf("module import cycle detected: %s", strings.Join(chain, " -> "))
		}
	}

	if importerDeps != nil {
		importerDeps[target.CanonicalKey] = true
	}

	// Reuse transient/session/workspace cached module unless it contains the transient file.
	if s.hasTransient {
		if am, ok := s.transientModules[target.CanonicalKey]; ok {
			return am.Module, nil
		}
	}
	if am, ok := s.sessionCache[target.CanonicalKey]; ok {
		return am.Module, nil
	}
	if !s.hasTransient || !s.moduleTouchesTransient(target) {
		if cached, ok := s.ws.modules[target.CanonicalKey]; ok && cached != nil && cached.Module != nil {
			s.sessionCache[target.CanonicalKey] = cached
			return cached.Module, nil
		}
	}

	am, err := s.analyzeTarget(target, caller)
	if err != nil {
		return nil, err
	}

	if s.hasTransient {
		s.transientModules[target.CanonicalKey] = am
	} else {
		s.sessionCache[target.CanonicalKey] = am
		s.ws.storeAnalyzedModuleLocked(am)
	}
	return am.Module, nil
}

func (s *analysisSession) moduleTouchesTransient(target *evaluator.ResolvedTarget) bool {
	if !s.hasTransient {
		return false
	}
	diskDir := s.resolveDiskDir(target)
	return diskDir != "" && filepath.Dir(s.transientPath) == cleanPath(diskDir)
}

func (s *analysisSession) resolveDiskDir(target *evaluator.ResolvedTarget) string {
	if target.IsCore {
		coreDir := s.ws.ensureCoreDirLocked()
		if coreDir == "" {
			return ""
		}
		if target.EmbedDir == "." || target.EmbedDir == "" {
			return coreDir
		}
		return filepath.Join(coreDir, filepath.FromSlash(target.EmbedDir))
	}
	return target.DiskDir
}

func (s *analysisSession) analyzeTarget(target *evaluator.ResolvedTarget, caller evaluator.ModuleContext) (*AnalyzedModule, error) {
	diskDir := s.resolveDiskDir(target)
	if diskDir == "" {
		return nil, fmt.Errorf("cannot locate directory for module %s", target.DisplayName)
	}
	sources, err := s.collectDirSources(diskDir)
	if err != nil {
		return nil, fmt.Errorf("cannot load module %s: %w", target.DisplayName, err)
	}

	nextStack := make([]string, len(caller.CycleStack)+1)
	copy(nextStack, caller.CycleStack)
	nextStack[len(caller.CycleStack)] = target.CanonicalKey

	nextDisplay := make([]string, len(caller.CycleDisplay)+1)
	copy(nextDisplay, caller.CycleDisplay)
	nextDisplay[len(caller.CycleDisplay)] = target.DisplayName

	childCtx := evaluator.ModuleContext{
		Graph:        caller.Graph,
		CurrentPkg:   target.PackageID,
		CurrentDir:   cleanPath(diskDir),
		CycleStack:   nextStack,
		CycleDisplay: nextDisplay,
	}

	return s.analyzeSources(
		target.CanonicalKey,
		target.DisplayName,
		target.PackageID,
		target.PreloadKey,
		cleanPath(diskDir),
		target.IsCore,
		sources,
		childCtx,
	)
}

func (s *analysisSession) analyzeSources(
	moduleKey string,
	displayName string,
	packageID string,
	preloadKey string,
	diskDir string,
	isCore bool,
	sources []sourceEntry,
	childCtx evaluator.ModuleContext,
) (*AnalyzedModule, error) {
	mod := ast.NewModule(displayName)
	mod.PackageID = packageID
	mod.ModuleKey = moduleKey
	mod.Dir = diskDir
	if len(sources) > 0 {
		mod.Token = &tokens.Token{FilePath: sources[0].path, Line: 1, Col: 1}
	}

	deps := make(map[string]bool)
	fileMap := make(map[string]*FileIndex, len(sources))
	parsed := make([]*parser.Parser, len(sources))

	for i, src := range sources {
		li := protocol.NewLineIndex(src.content)
		toks, lexErrs := lexer.TokenizeWithTrivia(src.content, src.path)
		fi := &FileIndex{
			FilePath:  src.path,
			ModuleKey: moduleKey,
			Content:   src.content,
			LineIndex: li,
			Tokens:    toks,
		}
		for _, le := range lexErrs {
			fi.Diagnostics = append(fi.Diagnostics, Diag{
				FilePath: src.path,
				Line:     le.Line,
				Col:      le.Col,
				EndLine:  le.Line,
				EndCol:   le.Col + 1,
				Severity: protocol.SeverityError,
				Source:   "sero-lexer",
				Message:  le.Error,
			})
		}
		p := parser.NewParserWithFile(src.content, src.path)
		p.Parse()
		sanitizeTypedNils(p.Program)
		fi.AST = p.Program
		for _, pe := range p.Errors {
			// Avoid duplicating errors that already came directly from the lexer.
			if isDuplicateLexerDiag(fi.Diagnostics, pe) {
				continue
			}
			d := Diag{
				FilePath: src.path,
				Severity: protocol.SeverityError,
				Source:   "sero-parser",
				Message:  strings.TrimSpace(pe.Error),
			}
			if pe.Token != nil {
				d.Line = pe.Token.Line
				d.Col = pe.Token.Col
				d.EndLine = pe.Token.EndLine
				d.EndCol = pe.Token.EndCol
				if pe.Token.Literal != "" {
					d.Message = fmt.Sprintf("%s %s", strings.TrimSpace(pe.Error), pe.Token.Literal)
				}
			}
			fi.Diagnostics = append(fi.Diagnostics, d)
		}
		parsed[i] = p
		fileMap[src.path] = fi
	}

	// Build isolated sandbox runtime environment for Phase 1 macros + preloaded types.
	modEnv := ast.NewEnvironment()
	if err := evaluator.LoadSandboxBuiltins(modEnv); err != nil {
		return nil, err
	}
	if moduleKey != "core" {
		if coreMod, err := s.loadModule("core", childCtx, nil); err == nil && coreMod != nil {
			evaluator.InstallCorePreludeIntoEnv(modEnv, coreMod)
		}
	}
	if preloadKey != "" {
		_ = evaluator.PreloadSandboxedNativeModule(preloadKey, modEnv)
	}
	if preloadKey != moduleKey && moduleKey != "" {
		_ = evaluator.PreloadSandboxedNativeModule(moduleKey, modEnv)
	}

	typeEnv := typechecker.FromEnv(modEnv)
	obs := newModuleObserver(moduleKey, fileMap)

	modLoader := func(rawPath string) (*ast.Module, error) {
		return s.loadModule(rawPath, childCtx, deps)
	}
	sandboxOpts := evaluator.SandboxOptions{
		Ctx:           s.ctx,
		CollectErrors: true,
		LoadModule: func(rawPath string, mc evaluator.ModuleContext) (*ast.Module, error) {
			return s.loadModule(rawPath, mc, deps)
		},
		OnMacroRef: obs.OnMacroRef,
	}

	for i, src := range sources {
		fi := fileMap[src.path]
		prog := parsed[i].Program
		if prog == nil {
			continue
		}

		// Phase 1: Pure capability-sandboxed macro expansion.
		expanded, macroErrs := evaluator.MacroExpandSandboxed(prog, modEnv, mod, childCtx, sandboxOpts)
		for _, me := range macroErrs {
			d := evalErrToDiag(src.path, me, "sero-macro")
			fi.Diagnostics = append(fi.Diagnostics, d)
		}
		if expanded == nil {
			continue
		}

		// Phase 2: Static type checking + CheckObserver semantic recording + multi-error recovery.
		checker := typechecker.New(modLoader)
		checker.CurrentPackageID = packageID
		checker.CurrentModuleKey = moduleKey
		checker.CollectErrors = true
		checker.Observer = obs

		lowered, _, err := checker.Check(expanded, typeEnv)
		if err != nil {
			checker.Errors = append(checker.Errors, toTypeError(err))
		}
		for _, te := range checker.Errors {
			d := typeErrToDiag(src.path, te)
			targetFI := fi
			if d.FilePath != "" {
				if other, ok := fileMap[cleanPath(d.FilePath)]; ok {
					targetFI = other
				}
			}
			targetFI.Diagnostics = append(targetFI.Diagnostics, d)
		}
		if lowered == nil {
			lowered = expanded
		}

		// Populate Phase 1 macro env / module exports safely:
		//   - core/* stdlib: evaluate in sandbox (I/O natives stubbed) so core macros run.
		//   - user/dep code: declarations + trivially pure literal `def`s ONLY (zero Phase 3 side effects!).
		if isCore {
			_ = evaluator.EvalCoreSandboxed(lowered, modEnv, mod, childCtx, sandboxOpts)
		} else {
			evaluator.EvalPureDeclarations(lowered, modEnv, mod, childCtx, sandboxOpts)
		}
	}

	evaluator.AttachBuiltinModuleExports(moduleKey, mod, modEnv)
	if !isCore {
		typechecker.ExportStaticModule(mod, typeEnv)
	}
	for _, fi := range fileMap {
		fi.ModuleEnv = typeEnv
	}

	return &AnalyzedModule{
		ModuleKey: moduleKey,
		Dir:       diskDir,
		Module:    mod,
		Files:     fileMap,
		Imports:   deps,
		IsCore:    isCore,
	}, nil
}

// analyzeSingleFile analyzes a standalone `.sr` script or `*_test.sr` file in isolation.
func (s *analysisSession) analyzeSingleFile(filePath string, includeDev bool) (*AnalyzedModule, error) {
	cleanFile := cleanPath(filePath)
	content, err := s.readFile(cleanFile)
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(cleanFile)
	graph, pkgRoot := s.ws.projectGraphForDirLocked(dir, includeDev)

	pkgID := "dir:" + dir
	if graph != nil && graph.Root != nil {
		pkgID = graph.Root.CanonicalPath
	}
	moduleKey := "file:" + cleanFile
	if pkgRoot != "" && graph != nil && graph.Root != nil {
		if rel, err := filepath.Rel(pkgRoot, cleanFile); err == nil && !strings.HasPrefix(rel, "..") {
			moduleKey = "file:" + graph.Root.CanonicalPath + "/" + filepath.ToSlash(rel)
		}
	}

	caller := evaluator.ModuleContext{
		Graph:      graph,
		CurrentPkg: pkgID,
		CurrentDir: dir,
	}

	return s.analyzeSources(
		moduleKey,
		filepath.Base(cleanFile),
		pkgID,
		"",
		dir,
		false,
		[]sourceEntry{{name: filepath.Base(cleanFile), path: cleanFile, content: content}},
		caller,
	)
}

func isDuplicateLexerDiag(diags []Diag, pe *parser.ParserError) bool {
	if pe == nil || pe.Token == nil {
		return false
	}
	for _, d := range diags {
		if d.Source == "sero-lexer" && d.Line == pe.Token.Line && d.Col == pe.Token.Col && strings.Contains(pe.Error, d.Message) {
			return true
		}
	}
	return false
}

func evalErrToDiag(fallbackPath string, ee *evaluator.EvalError, source string) Diag {
	d := Diag{
		FilePath: fallbackPath,
		Line:     1,
		Col:      1,
		EndLine:  1,
		EndCol:   1,
		Severity: protocol.SeverityError,
		Source:   source,
		Message:  strings.TrimSpace(ee.ErrorMsg),
	}
	if ee.Token != nil {
		if ee.Token.FilePath != "" {
			d.FilePath = cleanPath(ee.Token.FilePath)
		}
		if ee.Token.Line > 0 {
			d.Line = ee.Token.Line
			d.Col = ee.Token.Col
			d.EndLine = ee.Token.EndLine
			d.EndCol = ee.Token.EndCol
		}
	}
	return d
}

func typeErrToDiag(fallbackPath string, te *typechecker.TypeError) Diag {
	d := Diag{
		FilePath: fallbackPath,
		Line:     1,
		Col:      1,
		EndLine:  1,
		EndCol:   1,
		Severity: protocol.SeverityError,
		Source:   "sero-type",
		Message:  strings.TrimSpace(te.ErrorMsg),
	}
	if te.Token != nil {
		if te.Token.FilePath != "" {
			d.FilePath = cleanPath(te.Token.FilePath)
		}
		if te.Token.Line > 0 {
			d.Line = te.Token.Line
			d.Col = te.Token.Col
			d.EndLine = te.Token.EndLine
			d.EndCol = te.Token.EndCol
		}
	}
	return d
}

func toTypeError(err error) *typechecker.TypeError {
	if te, ok := err.(*typechecker.TypeError); ok {
		return te
	}
	return &typechecker.TypeError{ErrorMsg: err.Error()}
}

// isCoreDirectory reports whether dir lies inside coreDir and returns its core module key.
func coreModuleKeyForDir(dir, coreDir string) (string, bool) {
	if dir == "" || coreDir == "" {
		return "", false
	}
	cDir := cleanPath(dir)
	cCore := cleanPath(coreDir)
	if cDir == cCore {
		return "core", true
	}
	rel, err := filepath.Rel(cCore, cDir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return "core/" + filepath.ToSlash(rel), true
}

// moduleIdentityForDir determines the canonical module key and package context for a
// non-test `.sr` directory module inside core/ or <pkgRoot>/src/.
func moduleIdentityForDir(dir string, graph *pkgmgr.PackageGraph, pkgRoot, coreDir string) (moduleKey, displayName, packageID, preloadKey string, isCore bool) {
	cDir := cleanPath(dir)
	if coreKey, ok := coreModuleKeyForDir(cDir, coreDir); ok {
		return coreKey, coreKey, "core", coreKey, true
	}
	if graph != nil && graph.Root != nil && pkgRoot != "" {
		srcRoot := cleanPath(pkgmgr.PackageSrcDir(pkgRoot))
		if rel, err := filepath.Rel(srcRoot, cDir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			slash := filepath.ToSlash(rel)
			if slash == "." || slash == "" {
				display := graph.Root.CanonicalPath
				if graph.Root.Manifest != nil && graph.Root.Manifest.Name != "" {
					display = graph.Root.Manifest.Name
				}
				return "pkg:" + graph.Root.CanonicalPath + "@local", display, graph.Root.CanonicalPath, "", false
			}
			return "pkg:" + graph.Root.CanonicalPath + "@local/" + slash, slash, graph.Root.CanonicalPath, "", false
		}
	}
	return "dir:" + cDir, filepath.Base(cDir), "dir:" + cDir, "", false
}

// sanitizeTypedNils replaces Go typed-nil AST nodes (e.g. (*ast.List)(nil))
// left behind by parser error paths with untyped nil so downstream Phase 1/2
// walkers never panic on incomplete mid-edit syntax.
func sanitizeTypedNils(node ast.Node) ast.Node {
	if node == nil {
		return nil
	}
	switch n := node.(type) {
	case *ast.List:
		if n == nil {
			return nil
		}
		for i, el := range n.Value {
			n.Value[i] = sanitizeTypedNils(el)
		}
		return n
	case *ast.Vector:
		if n == nil {
			return nil
		}
		for i, el := range n.Value {
			n.Value[i] = sanitizeTypedNils(el)
		}
		return n
	case *ast.Struct:
		if n == nil {
			return nil
		}
		for k, f := range n.Entries {
			if f == nil {
				delete(n.Entries, k)
				continue
			}
			f.Value = sanitizeTypedNils(f.Value)
		}
		return n
	case *ast.Symbol:
		if n == nil {
			return nil
		}
	case *ast.Keyword:
		if n == nil {
			return nil
		}
	case *ast.String:
		if n == nil {
			return nil
		}
	case *ast.Number:
		if n == nil {
			return nil
		}
	case *ast.Float:
		if n == nil {
			return nil
		}
	case *ast.Boolean:
		if n == nil {
			return nil
		}
	case *ast.Nil:
		if n == nil {
			return nil
		}
	case *ast.Unquote:
		if n == nil {
			return nil
		}
		n.Value = sanitizeTypedNils(n.Value)
	}
	return node
}
