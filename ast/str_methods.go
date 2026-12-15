package ast

import "github.com/sero-lang/sero/tokens"

// BuiltinStrHandlers holds optional Go-backed implementations for built-in `Str`
// inherent messages. When nil (e.g. standalone static typechecker environments),
// only static signatures are registered.
type BuiltinStrHandlers struct {
	Count         BuiltInEnvFn
	StartsWith    BuiltInEnvFn
	EndsWith      BuiltInEnvFn
	Includes      BuiltInEnvFn
	Trim          BuiltInEnvFn
	TrimPrefix    BuiltInEnvFn
	TrimSuffix    BuiltInEnvFn
	Replace       BuiltInEnvFn
	Split         BuiltInEnvFn
	SplitOnce     BuiltInEnvFn
	SplitLines    BuiltInEnvFn
	Subs          BuiltInEnvFn
	UpperCase     BuiltInEnvFn
	LowerCase     BuiltInEnvFn
	ParseInt      BuiltInEnvFn
	ParseFloat    BuiltInEnvFn
	Concat        BuiltInEnvFn
	Blank         BuiltInEnvFn
	IndexOf       BuiltInEnvFn
	Join          BuiltInEnvFn
	Reverse       BuiltInEnvFn
	ToBytes       BuiltInEnvFn
	FromCodepoint BuiltInEnvFn
}

// NewBuiltinStrMethods builds the built-in inherent method table for `Str`.
func NewBuiltinStrMethods(handlers *BuiltinStrHandlers) map[string]*TypeFn {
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
	optStrPair := OptionOf(strPair)
	optStr := OptionOf(AStrType)
	optInt := OptionOf(AIntType)
	optFloat := OptionOf(AFloatType)

	makeMethod := func(name string, sig *FnType, fn BuiltInEnvFn) *TypeFn {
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
		return &TypeFn{
			Token:   tok,
			Name:    name,
			BuiltIn: bi,
			Sig:     sig,
		}
	}

	return map[string]*TypeFn{
		"count": makeMethod("count", &FnType{
			Args:       []TypeAsserter{AStrType},
			ReturnType: AIntType,
		}, h.Count),
		"starts_with?": makeMethod("starts_with?", &FnType{
			Args:       []TypeAsserter{AStrType, AStrType},
			ReturnType: ABoolType,
		}, h.StartsWith),
		"ends_with?": makeMethod("ends_with?", &FnType{
			Args:       []TypeAsserter{AStrType, AStrType},
			ReturnType: ABoolType,
		}, h.EndsWith),
		"includes?": makeMethod("includes?", &FnType{
			Args:       []TypeAsserter{AStrType, AStrType},
			ReturnType: ABoolType,
		}, h.Includes),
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
			ReturnType: optStrPair,
		}, h.SplitOnce),
		"split_lines": makeMethod("split_lines", &FnType{
			Args:       []TypeAsserter{AStrType},
			ReturnType: vecStr,
		}, h.SplitLines),
		"subs": makeMethod("subs", &FnType{
			Args:       []TypeAsserter{AStrType, AIntType, AIntType},
			ReturnType: optStr,
		}, h.Subs),
		"upper_case": makeMethod("upper_case", &FnType{
			Args:       []TypeAsserter{AStrType},
			ReturnType: AStrType,
		}, h.UpperCase),
		"lower_case": makeMethod("lower_case", &FnType{
			Args:       []TypeAsserter{AStrType},
			ReturnType: AStrType,
		}, h.LowerCase),
		"parse_int": makeMethod("parse_int", &FnType{
			Args:       []TypeAsserter{AStrType},
			ReturnType: optInt,
		}, h.ParseInt),
		"parse_float": makeMethod("parse_float", &FnType{
			Args:       []TypeAsserter{AStrType},
			ReturnType: optFloat,
		}, h.ParseFloat),
		"concat": makeMethod("concat", &FnType{
			Args:       []TypeAsserter{AStrType, AStrType},
			ReturnType: AStrType,
		}, h.Concat),
		"blank?": makeMethod("blank?", &FnType{
			Args:       []TypeAsserter{AStrType},
			ReturnType: ABoolType,
		}, h.Blank),
		"index_of": makeMethod("index_of", &FnType{
			Args:       []TypeAsserter{AStrType, AStrType},
			ReturnType: optInt,
		}, h.IndexOf),
		"join": makeMethod("join", &FnType{
			Args:       []TypeAsserter{AStrType, vecStr},
			ReturnType: AStrType,
		}, h.Join),
		"reverse": makeMethod("reverse", &FnType{
			Args:       []TypeAsserter{AStrType},
			ReturnType: AStrType,
		}, h.Reverse),
		"to_bytes": makeMethod("to_bytes", &FnType{
			Args:       []TypeAsserter{AStrType},
			ReturnType: ABytesType,
		}, h.ToBytes),
		"from_codepoint": func() *TypeFn {
			m := makeMethod("from_codepoint", &FnType{
				Args:       []TypeAsserter{AIntType},
				ReturnType: optStr,
			}, h.FromCodepoint)
			m.IsAssociated = true
			return m
		}(),
	}
}
