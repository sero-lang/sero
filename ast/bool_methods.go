package ast

import "github.com/sero-lang/lm/tokens"

// BuiltinBoolHandlers holds optional Go-backed implementations for built-in `Bool`
// inherent messages (`not`).
type BuiltinBoolHandlers struct {
	Not BuiltInEnvFn
}

// NewBuiltinBoolMethods builds the built-in inherent method table for `Bool`:
//   - not : (Fn [Bool] Bool)
func NewBuiltinBoolMethods(handlers *BuiltinBoolHandlers) map[string]*InherentMethod {
	ConnectCircularReferences()

	var h BuiltinBoolHandlers
	if handlers != nil {
		h = *handlers
	}

	tok := &tokens.Token{Type: "builtin", Literal: "Bool.not"}
	sig := &FnType{
		Token:      tok,
		Args:       []TypeAsserter{ABoolType},
		ReturnType: ABoolType,
	}
	var bi *BuiltIn
	if h.Not != nil {
		bi = &BuiltIn{
			Token:     tok,
			EnvEvalFn: h.Not,
			Type:      sig,
		}
	}
	return map[string]*InherentMethod{
		"not": {
			Token:   tok,
			Name:    "not",
			BuiltIn: bi,
			Sig:     sig,
		},
	}
}
