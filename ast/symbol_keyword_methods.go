package ast

import "github.com/sero-lang/lm/tokens"

// BuiltinSymbolHandlers holds optional Go-backed implementations for built-in
// `Symbol` inherent messages (`name`).
type BuiltinSymbolHandlers struct {
	Name BuiltInEnvFn
}

// NewBuiltinSymbolMethods builds the built-in inherent method table for `Symbol`:
//   - name : (Fn [Symbol] Str)
func NewBuiltinSymbolMethods(handlers *BuiltinSymbolHandlers) map[string]*InherentMethod {
	ConnectCircularReferences()

	var h BuiltinSymbolHandlers
	if handlers != nil {
		h = *handlers
	}

	tok := &tokens.Token{Type: "builtin", Literal: "Symbol.name"}
	sig := &FnType{
		Token:      tok,
		Args:       []TypeAsserter{ASymbolType},
		ReturnType: AStrType,
	}
	var bi *BuiltIn
	if h.Name != nil {
		bi = &BuiltIn{
			Token:     tok,
			EnvEvalFn: h.Name,
			Type:      sig,
		}
	}
	return map[string]*InherentMethod{
		"name": {
			Token:   tok,
			Name:    "name",
			BuiltIn: bi,
			Sig:     sig,
		},
	}
}

// BuiltinKeywordHandlers holds optional Go-backed implementations for built-in
// `Keyword` inherent messages (`name`).
type BuiltinKeywordHandlers struct {
	Name BuiltInEnvFn
}

// NewBuiltinKeywordMethods builds the built-in inherent method table for `Keyword`:
//   - name : (Fn [Keyword] Str)
func NewBuiltinKeywordMethods(handlers *BuiltinKeywordHandlers) map[string]*InherentMethod {
	ConnectCircularReferences()

	var h BuiltinKeywordHandlers
	if handlers != nil {
		h = *handlers
	}

	tok := &tokens.Token{Type: "builtin", Literal: "Keyword.name"}
	sig := &FnType{
		Token:      tok,
		Args:       []TypeAsserter{AKeywordType},
		ReturnType: AStrType,
	}
	var bi *BuiltIn
	if h.Name != nil {
		bi = &BuiltIn{
			Token:     tok,
			EnvEvalFn: h.Name,
			Type:      sig,
		}
	}
	return map[string]*InherentMethod{
		"name": {
			Token:   tok,
			Name:    "name",
			BuiltIn: bi,
			Sig:     sig,
		},
	}
}
