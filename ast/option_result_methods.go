package ast

import "github.com/sero-lang/lm/tokens"

// BuiltinOptionHandlers holds optional Go-backed implementations for built-in `Option`
// inherent messages (`some?`, `none?`, `unwrap_or`). When nil (e.g. standalone static
// typechecker environments), only static signatures are registered.
type BuiltinOptionHandlers struct {
	Some     BuiltInEnvFn
	None     BuiltInEnvFn
	UnwrapOr BuiltInEnvFn
}

// BuiltinResultHandlers holds optional Go-backed implementations for built-in `Result`
// inherent messages (`ok?`, `error?`, `unwrap_or`, `map_err`). When nil (e.g. standalone
// static typechecker environments), only static signatures are registered.
type BuiltinResultHandlers struct {
	Ok       BuiltInEnvFn
	Error    BuiltInEnvFn
	UnwrapOr BuiltInEnvFn
	MapErr   BuiltInCtxFn
}

// NewBuiltinOptionMethods builds the built-in inherent method table for `Option`:
//   - some?     : (Fn [(Option a)] Bool)
//   - none?     : (Fn [(Option a)] Bool)
//   - unwrap_or : (Fn [(Option a) a] a)
func NewBuiltinOptionMethods(handlers *BuiltinOptionHandlers) map[string]*InherentMethod {
	ConnectCircularReferences()

	var h BuiltinOptionHandlers
	if handlers != nil {
		h = *handlers
	}

	tvA := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "a"}, Name: "a"}
	optOfA := OptionOf(tvA)

	makeMethod := func(name string, sig *FnType, fn BuiltInEnvFn) *InherentMethod {
		tok := &tokens.Token{Type: "builtin", Literal: "Option." + name}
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
		"some?": makeMethod("some?", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{optOfA},
			ReturnType: ABoolType,
		}, h.Some),
		"none?": makeMethod("none?", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{optOfA},
			ReturnType: ABoolType,
		}, h.None),
		"unwrap_or": makeMethod("unwrap_or", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{optOfA, tvA},
			ReturnType: tvA,
		}, h.UnwrapOr),
	}
}

// NewBuiltinResultMethods builds the built-in inherent method table for `Result`:
//   - ok?       : (Fn [(Result t e)] Bool)
//   - error?    : (Fn [(Result t e)] Bool)
//   - unwrap_or : (Fn [(Result t e) t] t)
//   - map_err   : (Fn [(Result t e) (Fn [e] f)] (Result t f))
func NewBuiltinResultMethods(handlers *BuiltinResultHandlers) map[string]*InherentMethod {
	ConnectCircularReferences()

	var h BuiltinResultHandlers
	if handlers != nil {
		h = *handlers
	}

	tvT := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "t"}, Name: "t"}
	tvE := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "e"}, Name: "e"}
	tvF := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "f"}, Name: "f"}
	resOfTE := ResultOf(tvT, tvE)
	resOfTF := ResultOf(tvT, tvF)
	errMapper := &FnType{
		Token:      &tokens.Token{Type: "builtin", Literal: "Fn"},
		Args:       []TypeAsserter{tvE},
		ReturnType: tvF,
	}

	makeMethod := func(name string, sig *FnType, fn BuiltInEnvFn) *InherentMethod {
		tok := &tokens.Token{Type: "builtin", Literal: "Result." + name}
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

	makeCtxMethod := func(name string, sig *FnType, fn BuiltInCtxFn) *InherentMethod {
		tok := &tokens.Token{Type: "builtin", Literal: "Result." + name}
		sig.Token = tok
		var bi *BuiltIn
		if fn != nil {
			bi = &BuiltIn{
				Token:     tok,
				CtxEvalFn: fn,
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
		"ok?": makeMethod("ok?", &FnType{
			TypeParams: []string{"t", "e"},
			Args:       []TypeAsserter{resOfTE},
			ReturnType: ABoolType,
		}, h.Ok),
		"error?": makeMethod("error?", &FnType{
			TypeParams: []string{"t", "e"},
			Args:       []TypeAsserter{resOfTE},
			ReturnType: ABoolType,
		}, h.Error),
		"unwrap_or": makeMethod("unwrap_or", &FnType{
			TypeParams: []string{"t", "e"},
			Args:       []TypeAsserter{resOfTE, tvT},
			ReturnType: tvT,
		}, h.UnwrapOr),
		"map_err": makeCtxMethod("map_err", &FnType{
			TypeParams: []string{"t", "e", "f"},
			Args:       []TypeAsserter{resOfTE, errMapper},
			ReturnType: resOfTF,
		}, h.MapErr),
	}
}
