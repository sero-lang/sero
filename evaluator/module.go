package evaluator

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/core"
	"github.com/sero-lang/sero/parser"
	"github.com/sero-lang/sero/pkgmgr"
)

// NativeModulePreloader injects module-private native bindings into a module's
// lexical environment before its `.sr` files are evaluated. Preloaded bindings
// live only in modEnv (never in module.Exports).
type NativeModulePreloader func(modEnv *ast.Environment) error

type moduleLoadCall struct {
	done chan struct{}
	mod  *ast.Module
	err  error
}

type embeddedModuleSpec struct {
	fsys fs.FS
	dir  string
}

var (
	moduleMu             sync.RWMutex
	moduleRegistery      map[string]*ast.Module
	moduleInFlight       map[string]*moduleLoadCall
	nativeModulePreloads = make(map[string]NativeModulePreloader)
	embeddedModules      = make(map[string]embeddedModuleSpec)
)

func init() {
	moduleRegistery = make(map[string]*ast.Module)
	moduleInFlight = make(map[string]*moduleLoadCall)
}

// RegisterNativeModulePreloader registers a hook invoked by LoadModule for
// moduleName after LoadBuiltins(modEnv) and before evaluating `.sr` files.
// Stored separately from moduleRegistery so WithIsolatedModules re-invokes it.
func RegisterNativeModulePreloader(moduleName string, fn NativeModulePreloader) {
	moduleMu.Lock()
	nativeModulePreloads[moduleName] = fn
	moduleMu.Unlock()
}

// RegisterEmbeddedModule registers an fs.FS containing `.sr` files for moduleName
// (e.g. a Go `embed.FS` with dir `"chore"`), allowing standalone Go binaries built
// on Sero to serve bundled Sero modules without requiring `.sr` files on disk.
// Stored separately from moduleRegistery so WithIsolatedModules preserves it.
func RegisterEmbeddedModule(moduleName string, fsys fs.FS, dir string) {
	if dir == "" {
		dir = "."
	}
	moduleMu.Lock()
	embeddedModules[moduleName] = embeddedModuleSpec{fsys: fsys, dir: dir}
	moduleMu.Unlock()
}

// UnregisterEmbeddedModule removes a previously registered embedded module.
func UnregisterEmbeddedModule(moduleName string) {
	moduleMu.Lock()
	delete(embeddedModules, moduleName)
	moduleMu.Unlock()
}

func lookupEmbeddedModule(moduleName string) (embeddedModuleSpec, bool) {
	moduleMu.RLock()
	spec, ok := embeddedModules[moduleName]
	moduleMu.RUnlock()
	return spec, ok
}

// GetProjectRoot walks up from the current working directory until it finds pkg.xdn.
// Returns ("", nil) when no pkg.xdn exists (standalone script mode).
func GetProjectRoot() (string, error) {
	return pkgmgr.FindPackageRoot("")
}

// WithIsolatedModules runs fn against a fresh temporary module cache and restores
// the prior moduleRegistery when fn finishes, keeping test runs isolated.
func WithIsolatedModules(fn func()) {
	moduleMu.Lock()
	saved := moduleRegistery
	savedInFlight := moduleInFlight
	moduleRegistery = make(map[string]*ast.Module)
	moduleInFlight = make(map[string]*moduleLoadCall)
	moduleMu.Unlock()
	defer func() {
		moduleMu.Lock()
		moduleRegistery = saved
		moduleInFlight = savedInFlight
		moduleMu.Unlock()
	}()
	fn()
}

type moduleSourceFile struct {
	name    string
	path    string
	content []byte
}

func readDiskModuleFiles(diskDir string) ([]moduleSourceFile, error) {
	files, err := os.ReadDir(diskDir)
	if err != nil {
		return nil, err
	}
	sources := make([]moduleSourceFile, 0, len(files))
	for _, file := range files {
		if !file.IsDir() && strings.HasSuffix(file.Name(), ".sr") && !strings.HasSuffix(file.Name(), "_test.sr") {
			filePath := filepath.Join(diskDir, file.Name())
			content, err := os.ReadFile(filePath)
			if err != nil {
				return nil, fmt.Errorf("error reading file %s: %w", file.Name(), err)
			}
			sources = append(sources, moduleSourceFile{
				name:    file.Name(),
				path:    filePath,
				content: content,
			})
		}
	}
	return sources, nil
}

func readFSModuleFiles(fsys fs.FS, embedDir, pathPrefix string) ([]moduleSourceFile, error) {
	entries, err := fs.ReadDir(fsys, embedDir)
	if err != nil {
		return nil, err
	}
	sources := make([]moduleSourceFile, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sr") && !strings.HasSuffix(entry.Name(), "_test.sr") {
			relPath := entry.Name()
			if embedDir != "." && embedDir != "" {
				relPath = embedDir + "/" + entry.Name()
			}
			content, err := fs.ReadFile(fsys, relPath)
			if err != nil {
				return nil, fmt.Errorf("error reading embedded file %s: %w", relPath, err)
			}
			sources = append(sources, moduleSourceFile{
				name:    entry.Name(),
				path:    pathPrefix + relPath,
				content: content,
			})
		}
	}
	return sources, nil
}

func readTargetFiles(target *resolvedModuleTarget) ([]moduleSourceFile, error) {
	if target.IsCore {
		coreDir, err := pkgmgr.FindCoreDiskDir("")
		if err != nil {
			return nil, err
		}
		if coreDir != "" {
			diskDir := coreDir
			if target.EmbedDir != "." {
				diskDir = filepath.Join(coreDir, filepath.FromSlash(target.EmbedDir))
			}
			if sources, diskErr := readDiskModuleFiles(diskDir); diskErr == nil && len(sources) > 0 {
				target.DiskDir = cleanRealPath(diskDir)
				return sources, nil
			}
		}

		sources, embedErr := readFSModuleFiles(core.FS, target.EmbedDir, "core/")
		if embedErr == nil {
			return sources, nil
		}
		return nil, fmt.Errorf("cannot load module %s: %w", target.DisplayName, embedErr)
	}

	if target.EmbedFS != nil {
		sources, embedErr := readFSModuleFiles(target.EmbedFS, target.EmbedDir, target.DisplayName+"/")
		if embedErr != nil {
			return nil, fmt.Errorf("cannot load module %s: %w", target.DisplayName, embedErr)
		}
		return sources, nil
	}

	sources, err := readDiskModuleFiles(target.DiskDir)
	if err != nil {
		return nil, fmt.Errorf("cannot load module %s: %w", target.DisplayName, err)
	}
	return sources, nil
}

// LoadModule loads and caches a module using the default caller ModuleContext
// (derived from ProcessContext and cwd).
func LoadModule(moduleName string) (*ast.Module, error) {
	return LoadModuleWithContext(moduleName, DefaultModuleContext())
}

// LoadModuleWithContext resolves rawPath relative to caller, enforces internal/
// visibility and remote package root bounds, detects import cycles cleanly, and
// caches the resulting *ast.Module by its canonical module key.
func LoadModuleWithContext(rawPath string, caller ModuleContext) (*ast.Module, error) {
	target, err := resolveModuleTarget(rawPath, caller)
	if err != nil {
		return nil, err
	}

	// Detect cyclic imports on this call chain BEFORE blocking on moduleInFlight,
	// preventing single-goroutine deadlocks on A -> B -> A.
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

	moduleMu.Lock()
	if cached, ok := moduleRegistery[target.CanonicalKey]; ok {
		moduleMu.Unlock()
		return cached, nil
	}
	if inflight, loading := moduleInFlight[target.CanonicalKey]; loading {
		moduleMu.Unlock()
		<-inflight.done
		return inflight.mod, inflight.err
	}
	call := &moduleLoadCall{done: make(chan struct{})}
	moduleInFlight[target.CanonicalKey] = call
	preload := nativeModulePreloads[target.CanonicalKey]
	if preload == nil && target.PreloadKey != "" {
		preload = nativeModulePreloads[target.PreloadKey]
	}
	moduleMu.Unlock()

	mod, err := loadModuleUncached(target, caller, preload)

	moduleMu.Lock()
	call.mod = mod
	call.err = err
	if err == nil {
		moduleRegistery[target.CanonicalKey] = mod
	}
	delete(moduleInFlight, target.CanonicalKey)
	close(call.done)
	moduleMu.Unlock()
	return mod, err
}

func loadModuleUncached(target *resolvedModuleTarget, caller ModuleContext, preload NativeModulePreloader) (*ast.Module, error) {
	sources, err := readTargetFiles(target)
	if err != nil {
		return nil, err
	}

	module := ast.NewModule(target.DisplayName)
	module.PackageID = target.PackageID
	module.ModuleKey = target.CanonicalKey
	module.Dir = target.DiskDir

	nextStack := make([]string, len(caller.CycleStack)+1)
	copy(nextStack, caller.CycleStack)
	nextStack[len(caller.CycleStack)] = target.CanonicalKey

	nextDisplay := make([]string, len(caller.CycleDisplay)+1)
	copy(nextDisplay, caller.CycleDisplay)
	nextDisplay[len(caller.CycleDisplay)] = target.DisplayName

	childCtx := ModuleContext{
		Graph:        caller.Graph,
		CurrentPkg:   target.PackageID,
		CurrentDir:   target.DiskDir,
		CycleStack:   nextStack,
		CycleDisplay: nextDisplay,
	}

	// Share one lexical environment across all .sr files in the module so exported
	// functions lexically capture module-private helpers and sibling-file bindings.
	modEnv := ast.NewEnvironment()
	if _, err := LoadBuiltins(modEnv); err != nil {
		return nil, err
	}
	if target.CanonicalKey != "core" {
		if err := loadCorePreludeWithContext(modEnv, childCtx); err != nil {
			return nil, err
		}
	}
	if preload != nil {
		if err := preload(modEnv); err != nil {
			return nil, fmt.Errorf("error preloading native module %s: %w", target.DisplayName, err)
		}
	}

	for _, src := range sources {
		p := parser.NewParser(string(src.content))
		p.Parse()
		if len(p.Errors) != 0 {
			return nil, fmt.Errorf("couldn't parse %s: %s", src.path, p.Errors[0].String())
		}
		if _, err := evalWithModuleCtx(p.Program, modEnv, module, nil, childCtx); err != nil {
			return nil, fmt.Errorf("error loading module %s (%s): %w", target.DisplayName, src.name, err)
		}
	}

	if target.CanonicalKey == "core" {
		module.Exports["Option"] = ast.OptionDef
		module.Exports["None"] = ast.NoneValue()
		module.Exports["Some"] = ast.SomeConstructor()
		module.Exports["Result"] = ast.ResultDef
		module.Exports["Ok"] = ast.OkConstructor()
		module.Exports["Error"] = ast.ErrorConstructor()
		module.Exports["Utf8Error"] = ast.Utf8ErrorType()
		module.Exports["MacroError"] = ast.MacroErrorType()
	}
	if target.CanonicalKey == "core/conc" {
		attachCoreConcExports(module)
	}

	// Module loading is finished: freeze modEnv so concurrent lookups across
	// goroutines skip RWMutex locking completely.
	modEnv.Freeze()

	return module, nil
}

// evalImport handles `import module`, `import module alias`,
// `import module [export1 export2]`, and quoted file-relative imports
// (`import "./utils"`), merging the module's protocol impls into env.
func evalImport(l *ast.List, env *ast.Environment, curModule *ast.Module) (*ast.Module, error) {
	imp, errTok, err := ast.ParseImportForm(l)
	if err != nil {
		return nil, &EvalError{Token: errTok, ErrorMsg: err.Error()}
	}

	caller := DefaultModuleContext()
	if curModule != nil {
		caller = ModuleContextForModule(curModule)
	}
	module, err := LoadModuleWithContext(imp.RawPath, caller)
	if err != nil {
		return nil, err
	}
	MergeModuleProtocols(env, module)

	if bindName := imp.BindingName(); bindName != "" {
		if existing, exists := env.GetLocal(bindName); exists {
			if existingMod, ok := existing.(*ast.Module); ok && existingMod.SameAs(module) {
				return module, nil
			}
			errTok := nodeToken(imp.AliasNode, imp.PathNode.GetToken())
			if existingMod, ok := existing.(*ast.Module); ok {
				return nil, &EvalError{
					Token: errTok,
					ErrorMsg: fmt.Sprintf("module binding '%s' already refers to module '%s'; add an explicit alias (e.g. 'import %s <alias>')",
						bindName, existingMod.String(), imp.RawPath),
				}
			}
			return nil, &EvalError{
				Token:    errTok,
				ErrorMsg: fmt.Sprintf("cannot bind imported module to '%s': already defined in this scope; add an explicit alias", bindName),
			}
		}
		env.Unset(bindName)
		env.Set(bindName, module)
		return module, nil
	}

	for _, sym := range imp.Selective {
		variableName := sym.Value
		exported, exists := module.Exports[variableName]
		if !exists {
			return nil, &EvalError{
				Token:    sym.GetToken(),
				ErrorMsg: fmt.Sprintf("module %s does not export '%s'", imp.RawPath, variableName),
			}
		}
		if p, isProto := exported.(*ast.Protocol); isProto {
			exported = ensureLocalRuntimeProtocol(env, p)
		}
		env.Unset(variableName)
		env.Set(variableName, exported)
		if doc, hasDoc := module.Docs[variableName]; hasDoc {
			env.SetBindingDoc(variableName, doc)
		}
	}
	return module, nil
}
