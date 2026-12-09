package ast

// SpecialForms is the canonical list of all core special forms dispatched by head
// symbol across the pipeline (Phase 1 evaluator.macroExpandRec, Phase 2
// typechecker.Checker.Check, and Phase 3 evaluator.evalRuntime).
//
// Kept in sync automatically by evaluator/special_forms_test.go.
var SpecialForms = []string{
	".",
	"`",
	"alias",
	"anno",
	"defmacro",
	"defn",
	"do",
	"enum",
	"eval",
	"fn",
	"if",
	"impl",
	"import",
	"let",
	"list",
	"local",
	"match",
	"protocol",
	"quote",
	"struct",
	"type",
	"unwrap",
}

// MacroExpandPassThroughForms lists the subset of SpecialForms that intentionally
// omit an explicit case in evaluator.macroExpandRec because they neither quote
// subforms nor bind names — their arguments simply expand via the default list path.
var MacroExpandPassThroughForms = []string{
	"eval",
	"if",
	"list",
	"unwrap",
}

var specialFormSet = func() map[string]bool {
	m := make(map[string]bool, len(SpecialForms))
	for _, s := range SpecialForms {
		m[s] = true
	}
	return m
}()

// IsSpecialForm reports whether name is one of the canonical core SpecialForms.
func IsSpecialForm(name string) bool {
	return specialFormSet[name]
}
