package ast

import "github.com/sero-lang/lm/tokens"

// BuiltinListHandlers holds optional Go-backed implementations for built-in `List`
// inherent messages. When nil (e.g. standalone static typechecker environments),
// only static signatures are registered.
type BuiltinListHandlers struct {
	Count   BuiltInEnvFn
	Nth     BuiltInEnvFn
	First   BuiltInEnvFn
	Rest    BuiltInEnvFn
	Last    BuiltInEnvFn
	Conj    BuiltInEnvFn
	Peek    BuiltInEnvFn
	Pop     BuiltInEnvFn
	Concat  BuiltInEnvFn
	Reverse BuiltInEnvFn
	Take    BuiltInEnvFn
	Drop    BuiltInEnvFn
	ToVec   BuiltInEnvFn
	Map     BuiltInCtxFn
	Filter  BuiltInCtxFn
	Reduce  BuiltInCtxFn
	Each    BuiltInCtxFn
}

// NewBuiltinListMethods builds the built-in inherent method table for `List`:
//   - count   : (Fn [(List a)] Int)
//   - nth     : (Fn [(List a) Int] (Option a))
//   - first   : (Fn [(List a)] (Option a))
//   - rest    : (Fn [(List a)] (List a))
//   - last    : (Fn [(List a)] (Option a))
//   - conj    : (Fn [(List a) a] (List a))
//   - peek    : (Fn [(List a)] (Option a))
//   - pop     : (Fn [(List a)] (Option (List a)))
//   - concat  : (Fn [(List a) (List a)] (List a))
//   - reverse : (Fn [(List a)] (List a))
//   - take    : (Fn [(List a) Int] (List a))
//   - drop    : (Fn [(List a) Int] (List a))
//   - to_vec  : (Fn [(List a)] (Vec a))
//   - map     : (Fn [(List a) (Fn [a] b)] (List b))
//   - filter  : (Fn [(List a) (Fn [a] Bool)] (List a))
//   - reduce  : (Fn [(List a) b (Fn [b a] b)] b)
//   - each    : (Fn [(List a) (Fn [a] Nil)] Nil)
func NewBuiltinListMethods(handlers *BuiltinListHandlers) map[string]*InherentMethod {
	ConnectCircularReferences()

	var h BuiltinListHandlers
	if handlers != nil {
		h = *handlers
	}

	tvA := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "a"}, Name: "a"}
	tvB := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "b"}, Name: "b"}
	listOfA := &ListType{Token: &tokens.Token{Type: "builtin", Literal: "List"}, ElementType: tvA}
	listOfB := &ListType{Token: &tokens.Token{Type: "builtin", Literal: "List"}, ElementType: tvB}
	vecOfA := &VecType{Token: &tokens.Token{Type: "builtin", Literal: "Vec"}, ElementType: tvA}
	optOfA := OptionOf(tvA)
	optListOfA := OptionOf(listOfA)
	fnTok := &tokens.Token{Type: "builtin", Literal: "Fn"}
	fnAtoB := &FnType{Token: fnTok, Args: []TypeAsserter{tvA}, ReturnType: tvB}
	fnAtoBool := &FnType{Token: fnTok, Args: []TypeAsserter{tvA}, ReturnType: ABoolType}
	fnBAtoB := &FnType{Token: fnTok, Args: []TypeAsserter{tvB, tvA}, ReturnType: tvB}
	fnAtoNil := &FnType{Token: fnTok, Args: []TypeAsserter{tvA}, ReturnType: ANilType}

	makeMethod := func(name string, sig *FnType, fn BuiltInEnvFn) *InherentMethod {
		tok := &tokens.Token{Type: "builtin", Literal: "List." + name}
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
		tok := &tokens.Token{Type: "builtin", Literal: "List." + name}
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
		"count": makeMethod("count", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{listOfA},
			ReturnType: AIntType,
		}, h.Count),
		"nth": makeMethod("nth", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{listOfA, AIntType},
			ReturnType: optOfA,
		}, h.Nth),
		"first": makeMethod("first", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{listOfA},
			ReturnType: optOfA,
		}, h.First),
		"rest": makeMethod("rest", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{listOfA},
			ReturnType: listOfA,
		}, h.Rest),
		"last": makeMethod("last", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{listOfA},
			ReturnType: optOfA,
		}, h.Last),
		"conj": makeMethod("conj", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{listOfA, tvA},
			ReturnType: listOfA,
		}, h.Conj),
		"peek": makeMethod("peek", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{listOfA},
			ReturnType: optOfA,
		}, h.Peek),
		"pop": makeMethod("pop", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{listOfA},
			ReturnType: optListOfA,
		}, h.Pop),
		"concat": makeMethod("concat", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{listOfA, listOfA},
			ReturnType: listOfA,
		}, h.Concat),
		"reverse": makeMethod("reverse", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{listOfA},
			ReturnType: listOfA,
		}, h.Reverse),
		"take": makeMethod("take", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{listOfA, AIntType},
			ReturnType: listOfA,
		}, h.Take),
		"drop": makeMethod("drop", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{listOfA, AIntType},
			ReturnType: listOfA,
		}, h.Drop),
		"to_vec": makeMethod("to_vec", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{listOfA},
			ReturnType: vecOfA,
		}, h.ToVec),
		"map": makeCtxMethod("map", &FnType{
			TypeParams: []string{"a", "b"},
			Args:       []TypeAsserter{listOfA, fnAtoB},
			ReturnType: listOfB,
		}, h.Map),
		"filter": makeCtxMethod("filter", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{listOfA, fnAtoBool},
			ReturnType: listOfA,
		}, h.Filter),
		"reduce": makeCtxMethod("reduce", &FnType{
			TypeParams: []string{"a", "b"},
			Args:       []TypeAsserter{listOfA, tvB, fnBAtoB},
			ReturnType: tvB,
		}, h.Reduce),
		"each": makeCtxMethod("each", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{listOfA, fnAtoNil},
			ReturnType: ANilType,
		}, h.Each),
	}
}
