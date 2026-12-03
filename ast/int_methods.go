package ast

import "github.com/sero-lang/lm/tokens"

// BuiltinIntHandlers holds optional Go-backed implementations for built-in `Int`
// inherent messages (`+`, `-`, `<`, `<=`, `>`, `>=`).
type BuiltinIntHandlers struct {
	Add BuiltInEnvFn
	Sub BuiltInEnvFn
	Lt  BuiltInEnvFn
	Lte BuiltInEnvFn
	Gt  BuiltInEnvFn
	Gte BuiltInEnvFn
}

// NewBuiltinIntMethods builds the built-in inherent method table for `Int`:
//   - +  : (Fn [Int Int] Int)
//   - -  : (Fn [Int Int] Int)
//   - <  : (Fn [Int Int] Bool)
//   - <= : (Fn [Int Int] Bool)
//   - >  : (Fn [Int Int] Bool)
//   - >= : (Fn [Int Int] Bool)
func NewBuiltinIntMethods(handlers *BuiltinIntHandlers) map[string]*InherentMethod {
	ConnectCircularReferences()

	var h BuiltinIntHandlers
	if handlers != nil {
		h = *handlers
	}

	makeMethod := func(name string, ret TypeAsserter, fn BuiltInEnvFn) *InherentMethod {
		tok := &tokens.Token{Type: "builtin", Literal: "Int." + name}
		sig := &FnType{
			Token:      tok,
			Args:       []TypeAsserter{AIntType, AIntType},
			ReturnType: ret,
		}
		var bi *BuiltIn
		if fn != nil {
			bi = &BuiltIn{
				Token:     tok,
				EnvEvalFn: fn,
				Type:      sig,
			}
		}
		return &InherentMethod{
			Token:   tok,
			Name:    name,
			BuiltIn: bi,
			Sig:     sig,
		}
	}

	return map[string]*InherentMethod{
		"+":  makeMethod("+", AIntType, h.Add),
		"-":  makeMethod("-", AIntType, h.Sub),
		"<":  makeMethod("<", ABoolType, h.Lt),
		"<=": makeMethod("<=", ABoolType, h.Lte),
		">":  makeMethod(">", ABoolType, h.Gt),
		">=": makeMethod(">=", ABoolType, h.Gte),
	}
}
