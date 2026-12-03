package ast

import "github.com/sero-lang/lm/tokens"

// BuiltinStructHandlers holds optional Go-backed implementations for built-in
// unnamed `Struct` inherent messages (`entries`).
type BuiltinStructHandlers struct {
	Entries BuiltInEnvFn
}

// NewBuiltinStructMethods builds the built-in inherent method table for unnamed `Struct`:
//   - entries : (Fn [Struct] (List [Keyword Any]))
func NewBuiltinStructMethods(handlers *BuiltinStructHandlers) map[string]*InherentMethod {
	ConnectCircularReferences()

	var h BuiltinStructHandlers
	if handlers != nil {
		h = *handlers
	}

	pairType := &VecLiteralType{
		Token:       &tokens.Token{Type: "builtin", Literal: "[]"},
		ElementType: []TypeAsserter{AKeywordType, AAnyType},
	}
	entriesType := &ListType{
		Token:       &tokens.Token{Type: "builtin", Literal: "List"},
		ElementType: pairType,
	}

	tok := &tokens.Token{Type: "builtin", Literal: "Struct.entries"}
	sig := &FnType{
		Token:      tok,
		Args:       []TypeAsserter{AAnyStructType},
		ReturnType: entriesType,
	}
	var bi *BuiltIn
	if h.Entries != nil {
		bi = &BuiltIn{
			Token:     tok,
			EnvEvalFn: h.Entries,
			Type:      sig,
		}
	}
	return map[string]*InherentMethod{
		"entries": {
			Token:   tok,
			Name:    "entries",
			BuiltIn: bi,
			Sig:     sig,
		},
	}
}
