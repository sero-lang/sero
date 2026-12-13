package evaluator

import (
	goast "go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func findRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	require.NoError(t, err)
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not locate go.mod repo root")
		}
		dir = parent
	}
}

// extractTokenLiteralSwitchCases parses Go source at relPath, locates funcName,
// and returns the sorted list of string case literals from its
// `switch sym.TokenLiteral()` statement.
func extractTokenLiteralSwitchCases(t *testing.T, relPath, funcName string) []string {
	t.Helper()

	root := findRepoRoot(t)
	fullPath := filepath.Join(root, relPath)

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, fullPath, nil, 0)
	require.NoError(t, err)

	var fnDecl *goast.FuncDecl
	for _, decl := range file.Decls {
		if d, ok := decl.(*goast.FuncDecl); ok && d.Name.Name == funcName {
			fnDecl = d
			break
		}
	}
	require.NotNil(t, fnDecl, "function %s not found in %s", funcName, relPath)

	var cases []string
	foundSwitch := false
	goast.Inspect(fnDecl.Body, func(n goast.Node) bool {
		sw, ok := n.(*goast.SwitchStmt)
		if !ok {
			return true
		}
		call, ok := sw.Tag.(*goast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*goast.SelectorExpr)
		if !ok || sel.Sel.Name != "TokenLiteral" {
			return true
		}
		foundSwitch = true
		for _, stmt := range sw.Body.List {
			cc, ok := stmt.(*goast.CaseClause)
			if !ok {
				continue
			}
			for _, expr := range cc.List {
				lit, ok := expr.(*goast.BasicLit)
				require.True(t, ok && lit.Kind == token.STRING,
					"%s %s: expected string literal in TokenLiteral switch, got %T", relPath, funcName, expr)
				val, err := strconv.Unquote(lit.Value)
				require.NoError(t, err)
				cases = append(cases, val)
			}
		}
		return false
	})
	require.True(t, foundSwitch, "switch on TokenLiteral() not found in %s (%s)", funcName, relPath)

	sort.Strings(cases)
	return cases
}

// TestSpecialFormSwitchesInSync ensures that the special-form dispatch switches in
// Phase 1 (evaluator/macro_expand.go), Phase 2 (typechecker/checker.go), and
// Phase 3 (evaluator/eval.go) stay in sync with ast.SpecialForms.
func TestSpecialFormSwitchesInSync(t *testing.T) {
	expected := append([]string(nil), ast.SpecialForms...)
	sort.Strings(expected)

	evalCases := extractTokenLiteralSwitchCases(t, "evaluator/eval.go", "evalRuntime")
	assert.Equal(t, expected, evalCases,
		"evaluator/eval.go evalRuntime switch drifted from ast.SpecialForms")

	checkerCases := extractTokenLiteralSwitchCases(t, "typechecker/checker.go", "Check")
	assert.Equal(t, expected, checkerCases,
		"typechecker/checker.go Check switch drifted from ast.SpecialForms")

	macroCases := extractTokenLiteralSwitchCases(t, "evaluator/macro_expand.go", "macroExpandRec")
	macroSet := make(map[string]bool, len(macroCases))
	for _, c := range macroCases {
		macroSet[c] = true
	}
	for _, pt := range ast.MacroExpandPassThroughForms {
		assert.False(t, macroSet[pt],
			"form %q is listed in both ast.MacroExpandPassThroughForms and evaluator/macro_expand.go", pt)
	}
	combined := append(append([]string(nil), macroCases...), ast.MacroExpandPassThroughForms...)
	sort.Strings(combined)
	assert.Equal(t, expected, combined,
		"evaluator/macro_expand.go macroExpandRec cases + ast.MacroExpandPassThroughForms drifted from ast.SpecialForms")
}
