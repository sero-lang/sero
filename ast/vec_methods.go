package ast

import "github.com/sero-lang/lm/tokens"

// BuiltinVecHandlers holds optional Go-backed implementations for built-in `Vec`
// inherent messages. When nil (e.g. standalone static typechecker environments),
// only static signatures are registered.
type BuiltinVecHandlers struct {
	Count   BuiltInEnvFn
	Nth     BuiltInEnvFn
	Assoc   BuiltInEnvFn
	Conj    BuiltInEnvFn
	First   BuiltInEnvFn
	Rest    BuiltInEnvFn
	Last    BuiltInEnvFn
	Peek    BuiltInEnvFn
	Pop     BuiltInEnvFn
	Concat  BuiltInEnvFn
	Reverse BuiltInEnvFn
	Take    BuiltInEnvFn
	Drop    BuiltInEnvFn
	Subvec  BuiltInEnvFn
	ToList  BuiltInEnvFn
}

// NewBuiltinVecMethods builds the built-in inherent method table for `Vec`:
//   - count   : (Fn [(Vec a)] Int)
//   - nth     : (Fn [(Vec a) Int] (Option a))
//   - assoc   : (Fn [(Vec a) Int a] (Option (Vec a)))
//   - conj    : (Fn [(Vec a) a] (Vec a))
//   - first   : (Fn [(Vec a)] (Option a))
//   - rest    : (Fn [(Vec a)] (Vec a))
//   - last    : (Fn [(Vec a)] (Option a))
//   - peek    : (Fn [(Vec a)] (Option a))
//   - pop     : (Fn [(Vec a)] (Option (Vec a)))
//   - concat  : (Fn [(Vec a) (Vec a)] (Vec a))
//   - reverse : (Fn [(Vec a)] (Vec a))
//   - take    : (Fn [(Vec a) Int] (Vec a))
//   - drop    : (Fn [(Vec a) Int] (Vec a))
//   - subvec  : (Fn [(Vec a) Int Int] (Option (Vec a)))
//   - to_list : (Fn [(Vec a)] (List a))
func NewBuiltinVecMethods(handlers *BuiltinVecHandlers) map[string]*InherentMethod {
	ConnectCircularReferences()

	var h BuiltinVecHandlers
	if handlers != nil {
		h = *handlers
	}

	tvA := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "a"}, Name: "a"}
	vecOfA := &VecType{Token: &tokens.Token{Type: "builtin", Literal: "Vec"}, ElementType: tvA}
	listOfA := &ListType{Token: &tokens.Token{Type: "builtin", Literal: "List"}, ElementType: tvA}
	optOfA := OptionOf(tvA)
	optVecOfA := OptionOf(vecOfA)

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
		"count": makeMethod("count", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{vecOfA},
			ReturnType: AIntType,
		}, h.Count),
		"nth": makeMethod("nth", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{vecOfA, AIntType},
			ReturnType: optOfA,
		}, h.Nth),
		"assoc": makeMethod("assoc", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{vecOfA, AIntType, tvA},
			ReturnType: optVecOfA,
		}, h.Assoc),
		"conj": makeMethod("conj", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{vecOfA, tvA},
			ReturnType: vecOfA,
		}, h.Conj),
		"first": makeMethod("first", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{vecOfA},
			ReturnType: optOfA,
		}, h.First),
		"rest": makeMethod("rest", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{vecOfA},
			ReturnType: vecOfA,
		}, h.Rest),
		"last": makeMethod("last", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{vecOfA},
			ReturnType: optOfA,
		}, h.Last),
		"peek": makeMethod("peek", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{vecOfA},
			ReturnType: optOfA,
		}, h.Peek),
		"pop": makeMethod("pop", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{vecOfA},
			ReturnType: optVecOfA,
		}, h.Pop),
		"concat": makeMethod("concat", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{vecOfA, vecOfA},
			ReturnType: vecOfA,
		}, h.Concat),
		"reverse": makeMethod("reverse", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{vecOfA},
			ReturnType: vecOfA,
		}, h.Reverse),
		"take": makeMethod("take", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{vecOfA, AIntType},
			ReturnType: vecOfA,
		}, h.Take),
		"drop": makeMethod("drop", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{vecOfA, AIntType},
			ReturnType: vecOfA,
		}, h.Drop),
		"subvec": makeMethod("subvec", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{vecOfA, AIntType, AIntType},
			ReturnType: optVecOfA,
		}, h.Subvec),
		"to_list": makeMethod("to_list", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{vecOfA},
			ReturnType: listOfA,
		}, h.ToList),
	}
}
