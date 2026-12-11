package ast

import "github.com/sero-lang/lm/tokens"

// BuiltinStructHandlers holds optional Go-backed implementations for built-in
// unnamed `Struct` inherent messages (`entries`, `count`).
type BuiltinStructHandlers struct {
	Entries BuiltInEnvFn
	Count   BuiltInEnvFn
}

// NewBuiltinStructMethods builds the built-in inherent method table for unnamed `Struct`:
//   - entries : (Fn [Struct] (List [Keyword Expr]))
//   - count   : (Fn [Struct] Int)
func NewBuiltinStructMethods(handlers *BuiltinStructHandlers) map[string]*InherentMethod {
	ConnectCircularReferences()

	var h BuiltinStructHandlers
	if handlers != nil {
		h = *handlers
	}

	pairType := &VecLiteralType{
		Token:       &tokens.Token{Type: "builtin", Literal: "[]"},
		ElementType: []TypeAsserter{AKeywordType, ExpType},
	}
	entriesType := &ListType{
		Token:       &tokens.Token{Type: "builtin", Literal: "List"},
		ElementType: pairType,
	}

	makeMethod := func(name string, ret TypeAsserter, fn BuiltInEnvFn) *InherentMethod {
		tok := &tokens.Token{Type: "builtin", Literal: "Struct." + name}
		sig := &FnType{
			Token:      tok,
			Args:       []TypeAsserter{AAnyStructType},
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
		"entries": makeMethod("entries", entriesType, h.Entries),
		"count":   makeMethod("count", AIntType, h.Count),
	}
}
