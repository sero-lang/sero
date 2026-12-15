package ast

import "github.com/sero-lang/sero/tokens"

// BuiltinIntHandlers holds optional Go-backed implementations for built-in `Int`
// inherent messages (`+`, `-`, `*`, `quot`, `rem`, `mod`, `<`, `<=`, `>`, `>=`, `abs`, `neg`).
type BuiltinIntHandlers struct {
	Add     BuiltInEnvFn
	Sub     BuiltInEnvFn
	Mul     BuiltInEnvFn
	Quot    BuiltInEnvFn
	Rem     BuiltInEnvFn
	Mod     BuiltInEnvFn
	Lt      BuiltInEnvFn
	Lte     BuiltInEnvFn
	Gt      BuiltInEnvFn
	Gte     BuiltInEnvFn
	Abs     BuiltInEnvFn
	Neg     BuiltInEnvFn
	ToFloat BuiltInEnvFn
}

// NewBuiltinIntMethods builds the built-in inherent method table for `Int`:
//   - +    : (Fn [Int Int] Int)
//   - -    : (Fn [Int Int] Int)
//   - *    : (Fn [Int Int] Int)
//   - quot : (Fn [Int Int] (Option Int))
//   - rem  : (Fn [Int Int] (Option Int))
//   - mod  : (Fn [Int Int] (Option Int))
//   - <    : (Fn [Int Int] Bool)
//   - <=   : (Fn [Int Int] Bool)
//   - >    : (Fn [Int Int] Bool)
//   - >=   : (Fn [Int Int] Bool)
//   - abs  : (Fn [Int] Int)
//   - neg  : (Fn [Int] Int)
func NewBuiltinIntMethods(handlers *BuiltinIntHandlers) map[string]*TypeFn {
	ConnectCircularReferences()

	var h BuiltinIntHandlers
	if handlers != nil {
		h = *handlers
	}

	optInt := OptionOf(AIntType)

	makeMethod := func(name string, args []TypeAsserter, ret TypeAsserter, fn BuiltInEnvFn) *TypeFn {
		tok := &tokens.Token{Type: "builtin", Literal: "Int." + name}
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

	intPair := []TypeAsserter{AIntType, AIntType}
	intSingle := []TypeAsserter{AIntType}

	return map[string]*TypeFn{
		"+":        makeMethod("+", intPair, AIntType, h.Add),
		"-":        makeMethod("-", intPair, AIntType, h.Sub),
		"*":        makeMethod("*", intPair, AIntType, h.Mul),
		"quot":     makeMethod("quot", intPair, optInt, h.Quot),
		"rem":      makeMethod("rem", intPair, optInt, h.Rem),
		"mod":      makeMethod("mod", intPair, optInt, h.Mod),
		"<":        makeMethod("<", intPair, ABoolType, h.Lt),
		"<=":       makeMethod("<=", intPair, ABoolType, h.Lte),
		">":        makeMethod(">", intPair, ABoolType, h.Gt),
		">=":       makeMethod(">=", intPair, ABoolType, h.Gte),
		"abs":      makeMethod("abs", intSingle, AIntType, h.Abs),
		"neg":      makeMethod("neg", intSingle, AIntType, h.Neg),
		"to_float": makeMethod("to_float", intSingle, AFloatType, h.ToFloat),
	}
}
