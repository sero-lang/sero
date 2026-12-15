package ast

import "github.com/sero-lang/sero/tokens"

// BuiltinMapHandlers holds optional Go-backed implementations for built-in `Map`
// associated and inherent methods. When nil (e.g. standalone static typechecker environments),
// only static signatures are registered.
type BuiltinMapHandlers struct {
	Empty   BuiltInEnvFn
	From    BuiltInCtxFn
	Get     BuiltInCtxFn
	Has     BuiltInCtxFn
	Assoc   BuiltInCtxFn
	Dissoc  BuiltInCtxFn
	Entries BuiltInEnvFn
	Keys    BuiltInEnvFn
	Values  BuiltInEnvFn
	Count   BuiltInEnvFn
	Merge   BuiltInCtxFn
}

// NewBuiltinMapMethods builds the built-in method table for `Map`:
//   - empty   : (Fn [] (Map k v))                                    [associated]
//   - from    : (Fn [(Vec [k v])] (Map k v) where (Hash k))          [associated]
//   - get     : (Fn [(Map k v) k] (Option v) where (Hash k))
//   - has?    : (Fn [(Map k v) k] Bool where (Hash k))
//   - assoc   : (Fn [(Map k v) k v] (Map k v) where (Hash k))
//   - dissoc  : (Fn [(Map k v) k] (Map k v) where (Hash k))
//   - entries : (Fn [(Map k v)] (Vec [k v]))
//   - keys    : (Fn [(Map k v)] (Vec k))
//   - values  : (Fn [(Map k v)] (Vec v))
//   - count   : (Fn [(Map k v)] Int)
//   - merge   : (Fn [(Map k v) (Map k v)] (Map k v) where (Hash k))
func NewBuiltinMapMethods(hashProto *Protocol, handlers *BuiltinMapHandlers) map[string]*TypeFn {
	ConnectCircularReferences()

	var h BuiltinMapHandlers
	if handlers != nil {
		h = *handlers
	}

	tvK := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "k"}, Name: "k"}
	tvV := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "v"}, Name: "v"}
	mapKV := &MapType{Token: &tokens.Token{Type: "builtin", Literal: "Map"}, KeyType: tvK, ValueType: tvV}
	pairKV := &VecLiteralType{
		Token:       &tokens.Token{Type: "builtin", Literal: "[]"},
		ElementType: []TypeAsserter{tvK, tvV},
	}
	vecPairKV := &VecType{Token: &tokens.Token{Type: "builtin", Literal: "Vec"}, ElementType: pairKV}
	vecK := &VecType{Token: &tokens.Token{Type: "builtin", Literal: "Vec"}, ElementType: tvK}
	vecV := &VecType{Token: &tokens.Token{Type: "builtin", Literal: "Vec"}, ElementType: tvV}
	optV := OptionOf(tvV)

	var hashKeyConstraints []*TypeConstraint
	if hashProto != nil {
		hashKeyConstraints = []*TypeConstraint{
			{
				Token:        &tokens.Token{Type: "builtin", Literal: "Hash"},
				ProtocolName: "Hash",
				Protocol:     hashProto,
				Args:         []TypeAsserter{tvK},
			},
		}
	}

	makeEnvMethod := func(name string, sig *FnType, fn BuiltInEnvFn, associated bool) *TypeFn {
		tok := &tokens.Token{Type: "builtin", Literal: "Map." + name}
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
			Token:        tok,
			Name:         name,
			IsAssociated: associated,
			BuiltIn:      bi,
			Sig:          sig,
		}
	}

	makeCtxMethod := func(name string, sig *FnType, fn BuiltInCtxFn, associated bool) *TypeFn {
		tok := &tokens.Token{Type: "builtin", Literal: "Map." + name}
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
			Token:        tok,
			Name:         name,
			IsAssociated: associated,
			BuiltIn:      bi,
			Sig:          sig,
		}
	}

	return map[string]*TypeFn{
		"empty": makeEnvMethod("empty", &FnType{
			TypeParams: []string{"k", "v"},
			Args:       []TypeAsserter{},
			ReturnType: mapKV,
		}, h.Empty, true),
		"from": makeCtxMethod("from", &FnType{
			TypeParams:  []string{"k", "v"},
			Constraints: hashKeyConstraints,
			Args:        []TypeAsserter{vecPairKV},
			ReturnType:  mapKV,
		}, h.From, true),
		"get": makeCtxMethod("get", &FnType{
			TypeParams:  []string{"k", "v"},
			Constraints: hashKeyConstraints,
			Args:        []TypeAsserter{mapKV, tvK},
			ReturnType:  optV,
		}, h.Get, false),
		"has?": makeCtxMethod("has?", &FnType{
			TypeParams:  []string{"k", "v"},
			Constraints: hashKeyConstraints,
			Args:        []TypeAsserter{mapKV, tvK},
			ReturnType:  ABoolType,
		}, h.Has, false),
		"assoc": makeCtxMethod("assoc", &FnType{
			TypeParams:  []string{"k", "v"},
			Constraints: hashKeyConstraints,
			Args:        []TypeAsserter{mapKV, tvK, tvV},
			ReturnType:  mapKV,
		}, h.Assoc, false),
		"dissoc": makeCtxMethod("dissoc", &FnType{
			TypeParams:  []string{"k", "v"},
			Constraints: hashKeyConstraints,
			Args:        []TypeAsserter{mapKV, tvK},
			ReturnType:  mapKV,
		}, h.Dissoc, false),
		"entries": makeEnvMethod("entries", &FnType{
			TypeParams: []string{"k", "v"},
			Args:       []TypeAsserter{mapKV},
			ReturnType: vecPairKV,
		}, h.Entries, false),
		"keys": makeEnvMethod("keys", &FnType{
			TypeParams: []string{"k", "v"},
			Args:       []TypeAsserter{mapKV},
			ReturnType: vecK,
		}, h.Keys, false),
		"values": makeEnvMethod("values", &FnType{
			TypeParams: []string{"k", "v"},
			Args:       []TypeAsserter{mapKV},
			ReturnType: vecV,
		}, h.Values, false),
		"count": makeEnvMethod("count", &FnType{
			TypeParams: []string{"k", "v"},
			Args:       []TypeAsserter{mapKV},
			ReturnType: AIntType,
		}, h.Count, false),
		"merge": makeCtxMethod("merge", &FnType{
			TypeParams:  []string{"k", "v"},
			Constraints: hashKeyConstraints,
			Args:        []TypeAsserter{mapKV, mapKV},
			ReturnType:  mapKV,
		}, h.Merge, false),
	}
}
