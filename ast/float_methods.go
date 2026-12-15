package ast

import "github.com/sero-lang/sero/tokens"

// BuiltinFloatHandlers holds optional Go-backed implementations for built-in `Float`
// inherent methods (`+`, `-`, `*`, `/`, `abs`, `neg`, `floor`, `ceil`, `round`, `nan?`, `inf?`, `to_int`).
type BuiltinFloatHandlers struct {
	Add   BuiltInEnvFn
	Sub   BuiltInEnvFn
	Mul   BuiltInEnvFn
	Div   BuiltInEnvFn
	Abs   BuiltInEnvFn
	Neg   BuiltInEnvFn
	Floor BuiltInEnvFn
	Ceil  BuiltInEnvFn
	Round BuiltInEnvFn
	NaN   BuiltInEnvFn
	Inf   BuiltInEnvFn
	ToInt BuiltInEnvFn
}

// NewBuiltinFloatMethods builds the built-in inherent method table for `Float`:
//   - +      : (Fn [Float Float] Float)
//   - -      : (Fn [Float Float] Float)
//   - *      : (Fn [Float Float] Float)
//   - /      : (Fn [Float Float] Float)
//   - abs    : (Fn [Float] Float)
//   - neg    : (Fn [Float] Float)
//   - floor  : (Fn [Float] Float)
//   - ceil   : (Fn [Float] Float)
//   - round  : (Fn [Float] Float)
//   - nan?   : (Fn [Float] Bool)
//   - inf?   : (Fn [Float] Bool)
//   - to_int : (Fn [Float] (Option Int))
func NewBuiltinFloatMethods(handlers *BuiltinFloatHandlers) map[string]*TypeFn {
	ConnectCircularReferences()

	var h BuiltinFloatHandlers
	if handlers != nil {
		h = *handlers
	}

	optInt := OptionOf(AIntType)
	floatPair := []TypeAsserter{AFloatType, AFloatType}
	floatSingle := []TypeAsserter{AFloatType}

	makeMethod := func(name string, args []TypeAsserter, ret TypeAsserter, fn BuiltInEnvFn) *TypeFn {
		tok := &tokens.Token{Type: "builtin", Literal: "Float." + name}
		sig := &FnType{
			Token:      tok,
			Args:       args,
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
		return &TypeFn{
			Token:   tok,
			Name:    name,
			BuiltIn: bi,
			Sig:     sig,
		}
	}

	return map[string]*TypeFn{
		"+":      makeMethod("+", floatPair, AFloatType, h.Add),
		"-":      makeMethod("-", floatPair, AFloatType, h.Sub),
		"*":      makeMethod("*", floatPair, AFloatType, h.Mul),
		"/":      makeMethod("/", floatPair, AFloatType, h.Div),
		"abs":    makeMethod("abs", floatSingle, AFloatType, h.Abs),
		"neg":    makeMethod("neg", floatSingle, AFloatType, h.Neg),
		"floor":  makeMethod("floor", floatSingle, AFloatType, h.Floor),
		"ceil":   makeMethod("ceil", floatSingle, AFloatType, h.Ceil),
		"round":  makeMethod("round", floatSingle, AFloatType, h.Round),
		"nan?":   makeMethod("nan?", floatSingle, ABoolType, h.NaN),
		"inf?":   makeMethod("inf?", floatSingle, ABoolType, h.Inf),
		"to_int": makeMethod("to_int", floatSingle, optInt, h.ToInt),
	}
}
