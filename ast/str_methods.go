package ast

import "github.com/sero-lang/lm/tokens"

// BuiltinStrHandlers holds optional Go-backed implementations for built-in `Str`
// inherent messages. When nil (e.g. standalone static typechecker environments),
// only static signatures are registered.
type BuiltinStrHandlers struct {
	Len        BuiltInEnvFn
	StartsWith BuiltInEnvFn
	EndsWith   BuiltInEnvFn
	Contains   BuiltInEnvFn
	Trim       BuiltInEnvFn
	TrimPrefix BuiltInEnvFn
	TrimSuffix BuiltInEnvFn
	Replace    BuiltInEnvFn
	Split      BuiltInEnvFn
	SplitOnce  BuiltInEnvFn
	Slice      BuiltInEnvFn
	Upper      BuiltInEnvFn
	Lower      BuiltInEnvFn
	ParseInt   BuiltInEnvFn
}

// NewBuiltinStrMethods builds the built-in inherent method table for `Str`.
func NewBuiltinStrMethods(handlers *BuiltinStrHandlers) map[string]*InherentMethod {
	ConnectCircularReferences()

	var h BuiltinStrHandlers
	if handlers != nil {
		h = *handlers
	}

	vecStr := &VecType{Token: &tokens.Token{Type: "builtin", Literal: "Vec"}, ElementType: AStrType}
	strPair := &VecLiteralType{
		Token:       &tokens.Token{Type: "builtin", Literal: "[]"},
		ElementType: []TypeAsserter{AStrType, AStrType},
	}
	maybeStrPair := &Union{
		Token:    &tokens.Token{Type: "builtin", Literal: "Union"},
		Variants: []TypeAsserter{ANilType, strPair},
	}
	maybeStr := &Union{
		Token:    &tokens.Token{Type: "builtin", Literal: "Union"},
		Variants: []TypeAsserter{ANilType, AStrType},
	}
	maybeInt := &Union{
		Token:    &tokens.Token{Type: "builtin", Literal: "Union"},
		Variants: []TypeAsserter{ANilType, AIntType},
	}

	makeMethod := func(name string, sig *FnType, fn BuiltInEnvFn) *InherentMethod {
		tok := &tokens.Token{Type: "builtin", Literal: "Str." + name}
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
			Args:       []TypeAsserter{AStrType},
			ReturnType: AIntType,
		}, h.Len),
		"starts_with?": makeMethod("starts_with?", &FnType{
			Args:       []TypeAsserter{AStrType, AStrType},
			ReturnType: ABoolType,
		}, h.StartsWith),
		"ends_with?": makeMethod("ends_with?", &FnType{
			Args:       []TypeAsserter{AStrType, AStrType},
			ReturnType: ABoolType,
		}, h.EndsWith),
		"contains?": makeMethod("contains?", &FnType{
			Args:       []TypeAsserter{AStrType, AStrType},
			ReturnType: ABoolType,
		}, h.Contains),
		"trim": makeMethod("trim", &FnType{
			Args:       []TypeAsserter{AStrType},
			ReturnType: AStrType,
		}, h.Trim),
		"trim_prefix": makeMethod("trim_prefix", &FnType{
			Args:       []TypeAsserter{AStrType, AStrType},
			ReturnType: AStrType,
		}, h.TrimPrefix),
		"trim_suffix": makeMethod("trim_suffix", &FnType{
			Args:       []TypeAsserter{AStrType, AStrType},
			ReturnType: AStrType,
		}, h.TrimSuffix),
		"replace": makeMethod("replace", &FnType{
			Args:       []TypeAsserter{AStrType, AStrType, AStrType},
			ReturnType: AStrType,
		}, h.Replace),
		"split": makeMethod("split", &FnType{
			Args:       []TypeAsserter{AStrType, AStrType},
			ReturnType: vecStr,
		}, h.Split),
		"split_once": makeMethod("split_once", &FnType{
			Args:       []TypeAsserter{AStrType, AStrType},
			ReturnType: maybeStrPair,
		}, h.SplitOnce),
		"slice": makeMethod("slice", &FnType{
			Args:       []TypeAsserter{AStrType, AIntType, AIntType},
			ReturnType: maybeStr,
		}, h.Slice),
		"upper": makeMethod("upper", &FnType{
			Args:       []TypeAsserter{AStrType},
			ReturnType: AStrType,
		}, h.Upper),
		"lower": makeMethod("lower", &FnType{
			Args:       []TypeAsserter{AStrType},
			ReturnType: AStrType,
		}, h.Lower),
		"parse_int": makeMethod("parse_int", &FnType{
			Args:       []TypeAsserter{AStrType},
			ReturnType: maybeInt,
		}, h.ParseInt),
	}
}
