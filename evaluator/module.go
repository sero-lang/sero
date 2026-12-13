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

var (
	moduleMu             sync.RWMutex
	moduleRegistery      map[string]*ast.Module
	moduleInFlight       map[string]*moduleLoadCall
	nativeModulePreloads = make(map[string]NativeModulePreloader)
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

// GetProjectRoot walks up from the current working directory until it finds main.go.
// LoadModule resolves all module directories relative to this root.
func GetProjectRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}

	for {
		mainGoPath := filepath.Join(dir, "main.go")
		if _, err := os.Stat(mainGoPath); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			// Reached root directory
			break
		}
		dir = parent
	}
	return "", nil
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

func moduleSearchBases() ([]string, error) {
	bases := make([]string, 0, 3)
	addBase := func(dir string) {
		if dir == "" {
			return
		}
		clean := filepath.Clean(dir)
		for _, existing := range bases {
			if existing == clean {
				return
			}
		}
		bases = append(bases, clean)
	}

	if scriptDir := currentScriptDir(); scriptDir != "" {
		addBase(scriptDir)
	}
	projectRoot, err := GetProjectRoot()
	if err != nil {
		return nil, err
	}
	if projectRoot != "" {
		addBase(projectRoot)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	addBase(cwd)
	return bases, nil
}

func readModuleFiles(moduleName string) ([]moduleSourceFile, error) {
	isCore := moduleName == "core" || strings.HasPrefix(moduleName, "core/")

	if isCore {
		projectRoot, err := GetProjectRoot()
		if err != nil {
			return nil, err
		}
		if projectRoot != "" {
			diskDir := filepath.Join(projectRoot, moduleName)
			if sources, diskErr := readDiskModuleFiles(diskDir); diskErr == nil && len(sources) > 0 {
				return sources, nil
			}
		}

		embedDir := "."
		if strings.HasPrefix(moduleName, "core/") {
			embedDir = strings.TrimPrefix(moduleName, "core/")
		}
		entries, embedErr := fs.ReadDir(core.FS, embedDir)
		if embedErr == nil {
			sources := make([]moduleSourceFile, 0, len(entries))
			for _, entry := range entries {
				if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sr") && !strings.HasSuffix(entry.Name(), "_test.sr") {
					relPath := entry.Name()
					if embedDir != "." {
						relPath = embedDir + "/" + entry.Name()
					}
					content, err := fs.ReadFile(core.FS, relPath)
					if err != nil {
						return nil, fmt.Errorf("error reading embedded file %s: %w", relPath, err)
					}
					sources = append(sources, moduleSourceFile{
						name:    entry.Name(),
						path:    "core/" + relPath,
						content: content,
					})
				}
			}
			return sources, nil
		}
		return nil, fmt.Errorf("cannot load module %s: %w", moduleName, embedErr)
	}

	bases, err := moduleSearchBases()
	if err != nil {
		return nil, err
	}
	var lastErr error
	for _, base := range bases {
		diskDir := filepath.Join(base, moduleName)
		sources, diskErr := readDiskModuleFiles(diskDir)
		if diskErr == nil {
			return sources, nil
		}
		lastErr = diskErr
	}

	return nil, fmt.Errorf("cannot load module %s: %w", moduleName, lastErr)
}

// LoadModule loads and caches a directory-based module relative to GetProjectRoot(),
// falling back to embedded core/ sources when core/... is not present on disk.
// Every non-test `.sr` file (skipping `*_test.sr`) in the directory is evaluated in a
// single shared lexical environment so exported functions can capture sibling helpers.
// Results are cached globally in moduleRegistery (shared across tests and REPL sessions).
func LoadModule(moduleName string) (*ast.Module, error) {
	moduleMu.Lock()
	if cached, ok := moduleRegistery[moduleName]; ok {
		moduleMu.Unlock()
		return cached, nil
	}
	if inflight, loading := moduleInFlight[moduleName]; loading {
		moduleMu.Unlock()
		<-inflight.done
		return inflight.mod, inflight.err
	}
	call := &moduleLoadCall{done: make(chan struct{})}
	moduleInFlight[moduleName] = call
	preload := nativeModulePreloads[moduleName]
	moduleMu.Unlock()

	mod, err := loadModuleUncached(moduleName, preload)

	moduleMu.Lock()
	call.mod = mod
	call.err = err
	if err == nil {
		moduleRegistery[moduleName] = mod
	}
	delete(moduleInFlight, moduleName)
	close(call.done)
	moduleMu.Unlock()
	return mod, err
}

func loadModuleUncached(moduleName string, preload NativeModulePreloader) (*ast.Module, error) {
	sources, err := readModuleFiles(moduleName)
	if err != nil {
		return nil, err
	}

	module := ast.NewModule(moduleName)

	// Share one lexical environment across all .sr files in the module so exported
	// functions lexically capture module-private helpers and sibling-file bindings.
	modEnv := ast.NewEnvironment()
	if _, err := LoadBuiltins(modEnv); err != nil {
		return nil, err
	}
	if preload != nil {
		if err := preload(modEnv); err != nil {
			return nil, fmt.Errorf("error preloading native module %s: %w", moduleName, err)
		}
	}

	for _, src := range sources {
		p := parser.NewParser(string(src.content))
		p.Parse()
		if len(p.Errors) != 0 {
			return nil, fmt.Errorf("couldn't parse %s: %s", src.path, p.Errors[0].String())
		}
		if _, err := Eval(p.Program, modEnv, module); err != nil {
			return nil, fmt.Errorf("error loading module %s (%s): %w", moduleName, src.name, err)
		}
	}

	if moduleName == "core" {
		module.Exports["Option"] = ast.OptionDef
		module.Exports["None"] = ast.NoneValue()
		module.Exports["Some"] = ast.SomeConstructor()
		module.Exports["Result"] = ast.ResultDef
		module.Exports["Ok"] = ast.OkConstructor()
		module.Exports["Error"] = ast.ErrorConstructor()
		module.Exports["Utf8Error"] = ast.Utf8ErrorType()
	}
	if moduleName == "core/conc" {
		attachCoreConcExports(module)
	}

	return module, nil
}

// evalImport handles `import module`, `import module alias`, and
// `import module [export1 export2]`, merging the module's protocol impls into env.
func evalImport(l *ast.List, env *ast.Environment) (*ast.Module, error) {
	// import <module>
	moduleName := ast.Car(l).String()
	module, err := LoadModule(moduleName)
	if err != nil {
		return nil, err
	}
	MergeModuleProtocols(env, module)

	// import module <alias|exports>
	alias := ast.Cdr(l)
	if alias == nil || len(alias.Value) == 0 {
		env.Unset(moduleName)
		env.Set(moduleName, module)
		return module, nil
	}

	switch aliasNode := ast.Car(alias).(type) {
	case *ast.Symbol:
		env.Unset(aliasNode.Value)
		env.Set(aliasNode.Value, module)
		return module, nil
	case *ast.Vector:
		// import module [export1 export2]
		if len(aliasNode.Value) == 0 {
			env.Unset(moduleName)
			env.Set(moduleName, module)
			return module, nil
		}

		for _, val := range aliasNode.Value {
			variableName := val.String()
			exported, exists := module.Exports[variableName]
			if !exists {
				return nil, &EvalError{
					Token:    val.GetToken(),
					ErrorMsg: fmt.Sprintf("module %s does not export '%s'", moduleName, variableName),
				}
			}
			env.Unset(variableName)
			env.Set(variableName, exported)
			if doc, hasDoc := module.Docs[variableName]; hasDoc {
				env.SetBindingDoc(variableName, doc)
			}
		}
	default:
		return nil, &EvalError{
			Token:    aliasNode.GetToken(),
			ErrorMsg: fmt.Sprintf("Expected a symbol or a vector of symbols, got %T", aliasNode),
		}
	}
	return module, nil
}
