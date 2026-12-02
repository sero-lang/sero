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

	// Load core exports (cloning non-builtin protocols so tests stay isolated)
	ImportCoreModulePresets(env, module, []string{"cond", "Maybe", "Result", "Err", "Empty"})

	return env
}
