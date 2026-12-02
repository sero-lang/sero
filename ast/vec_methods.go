package ast

import "github.com/sero-lang/lm/tokens"

// BuiltinVecHandlers holds optional Go-backed implementations for built-in `Vec`
// inherent messages (`len`, `get`, `set`, `push`). When nil (e.g. standalone static
// typechecker environments), only static signatures are registered.
type BuiltinVecHandlers struct {
	Len  BuiltInEnvFn
	Get  BuiltInEnvFn
	Set  BuiltInEnvFn
	Push BuiltInEnvFn
}

// NewBuiltinVecMethods builds the built-in inherent method table for `Vec`:
//   - len  : (Fn [(Vec a)] Int)
//   - get  : (Fn [(Vec a) Int] (Maybe a))
//   - set  : (Fn [(Vec a) Int a] (Maybe (Vec a)))
//   - push : (Fn [(Vec a) a] (Vec a))
func NewBuiltinVecMethods(handlers *BuiltinVecHandlers) map[string]*InherentMethod {
	ConnectCircularReferences()

	var h BuiltinVecHandlers
	if handlers != nil {
		h = *handlers
	}

	tvA := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "a"}, Name: "a"}
	vecOfA := &VecType{Token: &tokens.Token{Type: "builtin", Literal: "Vec"}, ElementType: tvA}
	maybeOfA := &Union{Token: &tokens.Token{Type: "builtin", Literal: "Union"}, Variants: []TypeAsserter{ANilType, tvA}}
	maybeVecOfA := &Union{Token: &tokens.Token{Type: "builtin", Literal: "Union"}, Variants: []TypeAsserter{ANilType, vecOfA}}

	makeMethod := func(name string, sig *FnType, fn BuiltInEnvFn) *InherentMethod {
		tok := &tokens.Token{Type: "builtin", Literal: "Vec." + name}
		sig.Token = tok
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
		"len": makeMethod("len", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{vecOfA},
			ReturnType: AIntType,
		}, h.Len),
		"get": makeMethod("get", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{vecOfA, AIntType},
			ReturnType: maybeOfA,
		}, h.Get),
		"set": makeMethod("set", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{vecOfA, AIntType, tvA},
			ReturnType: maybeVecOfA,
		}, h.Set),
		"push": makeMethod("push", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{vecOfA, tvA},
			ReturnType: vecOfA,
		}, h.Push),
	}
}
