package ast

import "github.com/sero-lang/sero/tokens"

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
	Map     BuiltInCtxFn
	Filter  BuiltInCtxFn
	Reduce  BuiltInCtxFn
	Each    BuiltInCtxFn
	Sort    BuiltInCtxFn
	SortBy  BuiltInCtxFn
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
//   - map     : (Fn [(Vec a) (Fn [a] b)] (Vec b))
//   - filter  : (Fn [(Vec a) (Fn [a] Bool)] (Vec a))
//   - reduce  : (Fn [(Vec a) b (Fn [b a] b)] b)
//   - each    : (Fn [(Vec a) (Fn [a] Nil)] Nil)
//   - sort    : (Fn [(Vec a)] (Vec a) where (Ord a))
//   - sort_by : (Fn [(Vec a) (Fn [a a] Ordering)] (Vec a))
func NewBuiltinVecMethods(ordProto *Protocol, handlers *BuiltinVecHandlers) map[string]*TypeFn {
	ConnectCircularReferences()

	var h BuiltinVecHandlers
	if handlers != nil {
		h = *handlers
	}

	tvA := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "a"}, Name: "a"}
	tvB := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "b"}, Name: "b"}
	vecOfA := &VecType{Token: &tokens.Token{Type: "builtin", Literal: "Vec"}, ElementType: tvA}
	vecOfB := &VecType{Token: &tokens.Token{Type: "builtin", Literal: "Vec"}, ElementType: tvB}
	listOfA := &ListType{Token: &tokens.Token{Type: "builtin", Literal: "List"}, ElementType: tvA}
	optOfA := OptionOf(tvA)
	optVecOfA := OptionOf(vecOfA)
	fnTok := &tokens.Token{Type: "builtin", Literal: "Fn"}
	fnAtoB := &FnType{Token: fnTok, Args: []TypeAsserter{tvA}, ReturnType: tvB}
	fnAtoBool := &FnType{Token: fnTok, Args: []TypeAsserter{tvA}, ReturnType: ABoolType}
	fnBAtoB := &FnType{Token: fnTok, Args: []TypeAsserter{tvB, tvA}, ReturnType: tvB}
	fnAtoNil := &FnType{Token: fnTok, Args: []TypeAsserter{tvA}, ReturnType: ANilType}
	fnAAtoOrd := &FnType{Token: fnTok, Args: []TypeAsserter{tvA, tvA}, ReturnType: OrderingType()}
	var ordConstraints []*TypeConstraint
	if ordProto != nil {
		ordConstraints = []*TypeConstraint{
			{
				Token:        &tokens.Token{Type: "builtin", Literal: "Ord"},
				ProtocolName: "Ord",
				Protocol:     ordProto,
				Args:         []TypeAsserter{tvA},
			},
		}
	}

	makeMethod := func(name string, sig *FnType, fn BuiltInEnvFn) *TypeFn {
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
		return &TypeFn{
			Token:   tok,
			Name:    name,
			BuiltIn: bi,
			Sig:     sig,
		}
	}

	makeCtxMethod := func(name string, sig *FnType, fn BuiltInCtxFn) *TypeFn {
		tok := &tokens.Token{Type: "builtin", Literal: "Vec." + name}
		sig.Token = tok
		var bi *BuiltIn
		if fn != nil {
			bi = &BuiltIn{
				Token:     tok,
				CtxEvalFn: fn,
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
		"map": makeCtxMethod("map", &FnType{
			TypeParams: []string{"a", "b"},
			Args:       []TypeAsserter{vecOfA, fnAtoB},
			ReturnType: vecOfB,
		}, h.Map),
		"filter": makeCtxMethod("filter", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{vecOfA, fnAtoBool},
			ReturnType: vecOfA,
		}, h.Filter),
		"reduce": makeCtxMethod("reduce", &FnType{
			TypeParams: []string{"a", "b"},
			Args:       []TypeAsserter{vecOfA, tvB, fnBAtoB},
			ReturnType: tvB,
		}, h.Reduce),
		"each": makeCtxMethod("each", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{vecOfA, fnAtoNil},
			ReturnType: ANilType,
		}, h.Each),
		"sort": makeCtxMethod("sort", &FnType{
			TypeParams:  []string{"a"},
			Constraints: ordConstraints,
			Args:        []TypeAsserter{vecOfA},
			ReturnType:  vecOfA,
		}, h.Sort),
		"sort_by": makeCtxMethod("sort_by", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{vecOfA, fnAAtoOrd},
			ReturnType: vecOfA,
		}, h.SortBy),
	}
}
