package ast

import "github.com/sero-lang/lm/tokens"

// BuiltinBytesHandlers holds optional Go-backed implementations for built-in `Bytes`
// inherent messages. When nil (e.g. standalone static typechecker environments),
// only static signatures are registered.
type BuiltinBytesHandlers struct {
	Count       BuiltInEnvFn
	Nth         BuiltInEnvFn
	Slice       BuiltInEnvFn
	Concat      BuiltInEnvFn
	IndexOf     BuiltInEnvFn
	ToUtf8      BuiltInEnvFn
	ToUtf8Lossy BuiltInEnvFn
}

// NewBuiltinBytesMethods builds the built-in inherent method table for `Bytes`:
//   - count         : (Fn [Bytes] Int)
//   - nth           : (Fn [Bytes Int] (Option Int))
//   - slice         : (Fn [Bytes Int Int] (Option Bytes))
//   - concat        : (Fn [Bytes Bytes] Bytes)
//   - index_of      : (Fn [Bytes Bytes] (Option Int))
//   - to_utf8       : (Fn [Bytes] (Result Str Utf8Error))
//   - to_utf8_lossy : (Fn [Bytes] Str)
func NewBuiltinBytesMethods(handlers *BuiltinBytesHandlers) map[string]*InherentMethod {
	ConnectCircularReferences()

	var h BuiltinBytesHandlers
	if handlers != nil {
		h = *handlers
	}

	optInt := OptionOf(AIntType)
	optBytes := OptionOf(ABytesType)
	resUtf8 := ResultOf(AStrType, Utf8ErrorType())

	makeMethod := func(name string, sig *FnType, fn BuiltInEnvFn) *InherentMethod {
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
		return &InherentMethod{
			Token:   tok,
			Name:    name,
			BuiltIn: bi,
			Sig:     sig,
		}
	}

	return map[string]*InherentMethod{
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
func NewBuiltinUtf8ErrorMethods(handlers *BuiltinUtf8ErrorHandlers) map[string]*InherentMethod {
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
	return map[string]*InherentMethod{
		"message": {
			Token:   tok,
			Name:    "message",
			BuiltIn: bi,
			Sig:     sig,
		},
	}
}
