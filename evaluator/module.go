package evaluator

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/parser"
)

// NativeModulePreloader injects module-private native bindings into a module's
// lexical environment before its `.x` files are evaluated. Preloaded bindings
// live only in modEnv (never in module.Exports).
type NativeModulePreloader func(modEnv *ast.Environment) error

var moduleRegistery map[string]*ast.Module
var nativeModulePreloads = make(map[string]NativeModulePreloader)

func init() {
	moduleRegistery = make(map[string]*ast.Module)
}

// RegisterNativeModulePreloader registers a hook invoked by LoadModule for
// moduleName after LoadBuiltins(modEnv) and before evaluating `.x` files.
// Stored separately from moduleRegistery so WithIsolatedModules re-invokes it.
func RegisterNativeModulePreloader(moduleName string, fn NativeModulePreloader) {
	nativeModulePreloads[moduleName] = fn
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
	saved := moduleRegistery
	moduleRegistery = make(map[string]*ast.Module)
	defer func() {
		moduleRegistery = saved
	}()
	fn()
}

// LoadModule loads and caches a directory-based module relative to GetProjectRoot().
// Every non-test `.x` file (skipping `*_test.x`) in the directory is evaluated in a
// single shared lexical environment so exported functions can capture sibling helpers.
// Results are cached globally in moduleRegistery (shared across tests and REPL sessions).
func LoadModule(moduleName string) (*ast.Module, error) {
	if cached, ok := moduleRegistery[moduleName]; ok {
		return cached, nil
	}

	projectRoot, err := GetProjectRoot()
	if err != nil {
		return nil, err
	}

	module := ast.NewModule(moduleName)
	files, err := os.ReadDir(filepath.Join(projectRoot, moduleName))
	if err != nil {
		return nil, fmt.Errorf("cannot load module %s: %w", moduleName, err)
	}

	// Share one lexical environment across all .x files in the module so exported
	// functions lexically capture module-private helpers and sibling-file bindings.
	modEnv := ast.NewEnvironment()
	if _, err := LoadBuiltins(modEnv); err != nil {
		return nil, err
	}
	if preload, ok := nativeModulePreloads[moduleName]; ok {
		if err := preload(modEnv); err != nil {
			return nil, fmt.Errorf("error preloading native module %s: %w", moduleName, err)
		}
	}

	for _, file := range files {
		if !file.IsDir() && strings.HasSuffix(file.Name(), ".x") && !strings.HasSuffix(file.Name(), "_test.x") {
			filePath := filepath.Join(projectRoot, moduleName, file.Name())
			content, err := os.ReadFile(filePath)
			if err != nil {
				return nil, fmt.Errorf("error reading file %s: %w", file.Name(), err)
			}

			p := parser.NewParser(string(content))
			p.Parse()
			if len(p.Errors) != 0 {
				return nil, fmt.Errorf("couldn't parse %s: %s", filePath, p.Errors[0].String())
			}
			if _, err := Eval(p.Program, modEnv, module); err != nil {
				return nil, fmt.Errorf("error loading module %s (%s): %w", moduleName, file.Name(), err)
			}
		}
	}

	moduleRegistery[moduleName] = module
	return module, nil
}

// evalImport handles `import module`, `import module alias`, and
// `import module [export1 export2]`, merging the module's protocol impls into env.
func evalImport(l *ast.List, env *ast.Environment) (*ast.Module, error) {
	// import <module>
	moduleName := ast.Car(l).String()
	module, ok := moduleRegistery[moduleName]
	if !ok {
		loadedModule, err := LoadModule(moduleName)
		if err != nil {
			return nil, err
		}
		moduleRegistery[moduleName] = loadedModule
		module = loadedModule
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
		}
	default:
		return nil, &EvalError{
			Token:    aliasNode.GetToken(),
			ErrorMsg: fmt.Sprintf("Expected a symbol or a vector of symbols, got %T", aliasNode),
		}
	}
	return module, nil
}
