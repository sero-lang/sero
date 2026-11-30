package evaluator

import (
	"testing"

	"github.com/sero-lang/lm/ast"
)

// mustLoadBuiltins is a test helper that loads builtins or fails the test.
func mustLoadBuiltins(t *testing.T, env *ast.Environment) {
	t.Helper()
	if _, err := LoadBuiltins(env); err != nil {
		t.Fatalf("failed to load builtins: %v", err)
	}
}

// setupTestEnv creates an environment with core module loaded.
// Use this for tests that need Maybe, Result, or other core exports.
func setupTestEnv(t *testing.T) *ast.Environment {
	t.Helper()

	module, err := LoadModule("core")
	if err != nil {
		t.Fatalf("Failed to load core module: %s", err)
	}

	env := ast.NewEnvironment()
	mustLoadBuiltins(t, env)

	// Load core exports
	for _, name := range []string{"cond", "Maybe", "Result", "Ok", "Err"} {
		if exp, ok := module.Exports[name]; ok {
			env.Set(name, exp)
		}
	}
	MergeModuleProtocols(env, module)

	return env
}
