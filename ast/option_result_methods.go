package ast

import "github.com/sero-lang/lm/tokens"

// BuiltinOptionHandlers holds optional Go-backed implementations for built-in `Option`
// inherent messages (`some?`, `none?`, `unwrap_or`, `map`, `and_then`, `ok_or`). When nil
// (e.g. standalone static typechecker environments), only static signatures are registered.
type BuiltinOptionHandlers struct {
	Some     BuiltInEnvFn
	None     BuiltInEnvFn
	UnwrapOr BuiltInEnvFn
	Map      BuiltInCtxFn
	AndThen  BuiltInCtxFn
	OkOr     BuiltInEnvFn
}

// BuiltinResultHandlers holds optional Go-backed implementations for built-in `Result`
// inherent messages (`ok?`, `error?`, `unwrap_or`, `map`, `and_then`, `map_err`). When nil
// (e.g. standalone static typechecker environments), only static signatures are registered.
type BuiltinResultHandlers struct {
	Ok       BuiltInEnvFn
	Error    BuiltInEnvFn
	UnwrapOr BuiltInEnvFn
	Map      BuiltInCtxFn
	AndThen  BuiltInCtxFn
	MapErr   BuiltInCtxFn
}

// NewBuiltinOptionMethods builds the built-in inherent method table for `Option`:
//   - some?     : (Fn [(Option a)] Bool)
//   - none?     : (Fn [(Option a)] Bool)
//   - unwrap_or : (Fn [(Option a) a] a)
//   - map       : (Fn [(Option a) (Fn [a] b)] (Option b))
//   - and_then  : (Fn [(Option a) (Fn [a] (Option b))] (Option b))
//   - ok_or     : (Fn [(Option a) e] (Result a e))
func NewBuiltinOptionMethods(handlers *BuiltinOptionHandlers) map[string]*InherentMethod {
	ConnectCircularReferences()

	var h BuiltinOptionHandlers
	if handlers != nil {
		h = *handlers
	}

	tvA := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "a"}, Name: "a"}
	tvB := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "b"}, Name: "b"}
	tvE := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "e"}, Name: "e"}
	optOfA := OptionOf(tvA)
	optOfB := OptionOf(tvB)
	resOfAE := ResultOf(tvA, tvE)
	mapper := &FnType{
		Token:      &tokens.Token{Type: "builtin", Literal: "Fn"},
		Args:       []TypeAsserter{tvA},
		ReturnType: tvB,
	}
	flatMapper := &FnType{
		Token:      &tokens.Token{Type: "builtin", Literal: "Fn"},
		Args:       []TypeAsserter{tvA},
		ReturnType: optOfB,
	}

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

	makeCtxMethod := func(name string, sig *FnType, fn BuiltInCtxFn) *InherentMethod {
		tok := &tokens.Token{Type: "builtin", Literal: "Option." + name}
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
		"map": makeCtxMethod("map", &FnType{
			TypeParams: []string{"a", "b"},
			Args:       []TypeAsserter{optOfA, mapper},
			ReturnType: optOfB,
		}, h.Map),
		"and_then": makeCtxMethod("and_then", &FnType{
			TypeParams: []string{"a", "b"},
			Args:       []TypeAsserter{optOfA, flatMapper},
			ReturnType: optOfB,
		}, h.AndThen),
		"ok_or": makeMethod("ok_or", &FnType{
			TypeParams: []string{"a", "e"},
			Args:       []TypeAsserter{optOfA, tvE},
			ReturnType: resOfAE,
		}, h.OkOr),
	}
}

// NewBuiltinResultMethods builds the built-in inherent method table for `Result`:
//   - ok?       : (Fn [(Result t e)] Bool)
//   - error?    : (Fn [(Result t e)] Bool)
//   - unwrap_or : (Fn [(Result t e) t] t)
//   - map       : (Fn [(Result t e) (Fn [t] u)] (Result u e))
//   - and_then  : (Fn [(Result t e) (Fn [t] (Result u e))] (Result u e))
//   - map_err   : (Fn [(Result t e) (Fn [e] f)] (Result t f))
func NewBuiltinResultMethods(handlers *BuiltinResultHandlers) map[string]*InherentMethod {
	ConnectCircularReferences()

	var h BuiltinResultHandlers
	if handlers != nil {
		h = *handlers
	}

	tvT := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "t"}, Name: "t"}
	tvU := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "u"}, Name: "u"}
	tvE := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "e"}, Name: "e"}
	tvF := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "f"}, Name: "f"}
	resOfTE := ResultOf(tvT, tvE)
	resOfUE := ResultOf(tvU, tvE)
	resOfTF := ResultOf(tvT, tvF)
	okMapper := &FnType{
		Token:      &tokens.Token{Type: "builtin", Literal: "Fn"},
		Args:       []TypeAsserter{tvT},
		ReturnType: tvU,
	}
	okFlatMapper := &FnType{
		Token:      &tokens.Token{Type: "builtin", Literal: "Fn"},
		Args:       []TypeAsserter{tvT},
		ReturnType: resOfUE,
	}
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
		"map": makeCtxMethod("map", &FnType{
			TypeParams: []string{"t", "e", "u"},
			Args:       []TypeAsserter{resOfTE, okMapper},
			ReturnType: resOfUE,
		}, h.Map),
		"and_then": makeCtxMethod("and_then", &FnType{
			TypeParams: []string{"t", "e", "u"},
			Args:       []TypeAsserter{resOfTE, okFlatMapper},
			ReturnType: resOfUE,
		}, h.AndThen),
		"map_err": makeCtxMethod("map_err", &FnType{
			TypeParams: []string{"t", "e", "f"},
			Args:       []TypeAsserter{resOfTE, errMapper},
			ReturnType: resOfTF,
		}, h.MapErr),
	}
}
