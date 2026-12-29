package workspace

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMultiMacroErrorsProduceSeparateSpannedLSPDiagnostics(t *testing.T) {
	dir := t.TempDir()
	code := `defmacro check_spec [..clauses]
    anno walk [(List Expr) (Vec MacroError)] (Result Expr (Vec MacroError))
    defn walk [xs errs]
        match xs
            (list)
                if (errs.empty?)
                    Ok Nil
                    Error errs
            (list (list 'ok (Symbol _)) ..more)
                walk more errs
            (list (list 'ref target) ..more)
                walk more (errs.conj (MacroError {:msg "unknown target" :at target}))
            (list bad ..more)
                walk more (errs.conj (MacroError {:msg "invalid clause" :at bad}))
    walk clauses []

check_spec
    ok valid_item
    ref worker.typo
    bogus_clause "oops"

def sibling_ok 42
`
	filePath := filepath.Join(dir, "spec.sr")
	require.NoError(t, os.WriteFile(filePath, []byte(code), 0o644))

	ws := New(dir)
	ws.DidOpen(context.Background(), filePath, 1, code)
	fi := ws.FileIndex(context.Background(), filePath)
	require.NotNil(t, fi)

	var macroDiags []Diag
	for _, d := range fi.Diagnostics {
		if d.Source == "sero-macro" {
			macroDiags = append(macroDiags, d)
		}
	}
	require.Len(t, macroDiags, 2, "expected 2 separate sero-macro diagnostics, got: %+v", fi.Diagnostics)

	// Diagnostic 1: `worker.typo` on line 19, cols 9..20
	assert.Equal(t, "unknown target", macroDiags[0].Message)
	assert.Equal(t, 19, macroDiags[0].Line)
	assert.Equal(t, 9, macroDiags[0].Col)
	assert.Equal(t, 19, macroDiags[0].EndLine)
	assert.Equal(t, 20, macroDiags[0].EndCol)

	// Diagnostic 2: `bogus_clause "oops"` on line 20, cols 5..24
	assert.Equal(t, "invalid clause", macroDiags[1].Message)
	assert.Equal(t, 20, macroDiags[1].Line)
	assert.Equal(t, 5, macroDiags[1].Col)
	assert.Equal(t, 20, macroDiags[1].EndLine)
	assert.Equal(t, 24, macroDiags[1].EndCol)

	// Sibling top-level definitions in the same file still analyze cleanly.
	foundSibling := false
	for _, def := range fi.Defs {
		if def.Name == "sibling_ok" {
			foundSibling = true
		}
	}
	assert.True(t, foundSibling, "expected sibling_ok to be analyzed despite macro error above")
}
