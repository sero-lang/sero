package ast

import "github.com/sero-lang/sero/tokens"

// BuiltinBytesHandlers holds optional Go-backed implementations for built-in `Bytes`
// inherent messages. When nil (e.g. standalone static typechecker environments),
// only static signatures are registered.
type BuiltinBytesHandlers struct {
	FromVec     BuiltInEnvFn
	Count       BuiltInEnvFn
	Nth         BuiltInEnvFn
	Slice       BuiltInEnvFn
	Concat      BuiltInEnvFn
	IndexOf     BuiltInEnvFn
	ToUtf8      BuiltInEnvFn
	ToUtf8Lossy BuiltInEnvFn
}

// NewBuiltinBytesMethods builds the built-in inherent & associated method table for `Bytes`:
//   - from_vec      : (Fn [(Vec Int)] (Result Bytes Str))  [associated]
//   - count         : (Fn [Bytes] Int)
//   - nth           : (Fn [Bytes Int] (Option Int))
//   - slice         : (Fn [Bytes Int Int] (Option Bytes))
//   - concat        : (Fn [Bytes Bytes] Bytes)
//   - index_of      : (Fn [Bytes Bytes] (Option Int))
//   - to_utf8       : (Fn [Bytes] (Result Str Utf8Error))
//   - to_utf8_lossy : (Fn [Bytes] Str)
func NewBuiltinBytesMethods(handlers *BuiltinBytesHandlers) map[string]*TypeFn {
	ConnectCircularReferences()

	var h BuiltinBytesHandlers
	if handlers != nil {
		h = *handlers
	}

	optInt := OptionOf(AIntType)
	optBytes := OptionOf(ABytesType)
	resUtf8 := ResultOf(AStrType, Utf8ErrorType())
	vecInt := &VecType{Token: &tokens.Token{Type: "builtin", Literal: "Vec"}, ElementType: AIntType}
	resBytesStr := ResultOf(ABytesType, AStrType)

	makeMethod := func(name string, sig *FnType, fn BuiltInEnvFn) *TypeFn {
		tok := &tokens.Token{Type: "builtin", Literal: "Bytes." + name}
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
		"from_vec": func() *TypeFn {
			m := makeMethod("from_vec", &FnType{
				Args:       []TypeAsserter{vecInt},
				ReturnType: resBytesStr,
			}, h.FromVec)
			m.IsAssociated = true
			return m
		}(),
		"count": makeMethod("count", &FnType{
			Args:       []TypeAsserter{ABytesType},
			ReturnType: AIntType,
		}, h.Count),
		"nth": makeMethod("nth", &FnType{
			Args:       []TypeAsserter{ABytesType, AIntType},
			ReturnType: optInt,
		}, h.Nth),
		"slice": makeMethod("slice", &FnType{
			Args:       []TypeAsserter{ABytesType, AIntType, AIntType},
			ReturnType: optBytes,
		}, h.Slice),
		"concat": makeMethod("concat", &FnType{
			Args:       []TypeAsserter{ABytesType, ABytesType},
			ReturnType: ABytesType,
		}, h.Concat),
		"index_of": makeMethod("index_of", &FnType{
			Args:       []TypeAsserter{ABytesType, ABytesType},
			ReturnType: optInt,
		}, h.IndexOf),
		"to_utf8": makeMethod("to_utf8", &FnType{
			Args:       []TypeAsserter{ABytesType},
			ReturnType: resUtf8,
		}, h.ToUtf8),
		"to_utf8_lossy": makeMethod("to_utf8_lossy", &FnType{
			Args:       []TypeAsserter{ABytesType},
			ReturnType: AStrType,
		}, h.ToUtf8Lossy),
	}
}

// BuiltinUtf8ErrorHandlers holds optional Go-backed implementations for built-in
// `Utf8Error` inherent messages.
type BuiltinUtf8ErrorHandlers struct {
	Message BuiltInEnvFn
}

// NewBuiltinUtf8ErrorMethods builds the built-in inherent method table for `Utf8Error`:
//   - message : (Fn [Utf8Error] Str)
func NewBuiltinUtf8ErrorMethods(handlers *BuiltinUtf8ErrorHandlers) map[string]*TypeFn {
	ConnectCircularReferences()

	var h BuiltinUtf8ErrorHandlers
	if handlers != nil {
		h = *handlers
	}

	tok := &tokens.Token{Type: "builtin", Literal: "Utf8Error.message"}
	sig := &FnType{
		Token:      tok,
		Args:       []TypeAsserter{Utf8ErrorType()},
		ReturnType: AStrType,
	}
	var bi *BuiltIn
	if h.Message != nil {
		bi = &BuiltIn{
			Token:     tok,
			EnvEvalFn: h.Message,
			Type:      sig,
		}
	}
	return map[string]*TypeFn{
		"message": {
			Token:   tok,
			Name:    "message",
			BuiltIn: bi,
			Sig:     sig,
		},
	}
}
