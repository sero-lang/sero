package ast

import "github.com/sero-lang/sero/tokens"

// BuiltinEqHandlers holds optional Go-backed implementations for the built-in
// `Eq` protocol. When nil (e.g. standalone static typechecker environments),
// only static signatures and impl rules are registered.
type BuiltinEqHandlers struct {
	Int       ProtocolNativeFn
	Float     ProtocolNativeFn
	Str       ProtocolNativeFn
	Bytes     ProtocolNativeFn
	Bool      ProtocolNativeFn
	Nil       ProtocolNativeFn
	Symbol    ProtocolNativeFn
	Keyword   ProtocolNativeFn
	List      ProtocolNativeFn
	Vec       ProtocolNativeFn
	Map       ProtocolNativeFn
	Struct    ProtocolNativeFn
	Option    ProtocolNativeFn
	Result    ProtocolNativeFn
	Utf8Error ProtocolNativeFn
}

// NewBuiltinEqProtocol constructs a fresh built-in `Eq` protocol:
//
//	protocol Eq [a]
//	    anno = [a a] Bool
//
// pre-populated with built-in implementations for Int, Str, Bool, Nil, Symbol,
// Keyword, (List a) where (Eq a), (Vec a) where (Eq a), Struct, (Option a), and (Result t e).
func NewBuiltinEqProtocol(handlers *BuiltinEqHandlers) *Protocol {
	ConnectCircularReferences()

	eqTok := &tokens.Token{Type: "builtin", Literal: "Eq"}
	opTok := &tokens.Token{Type: "builtin", Literal: "="}
	aTok := &tokens.Token{Type: "builtin", Literal: "a"}
	boolTok := &tokens.Token{Type: "builtin", Literal: "Bool"}

	paramSym := &Symbol{Token: aTok, Value: "a", Type: ASymbolType}
	rawArgs := &Vector{
		Token: opTok,
		Value: []Node{paramSym, paramSym},
		Type:  AVecType,
	}
	rawReturn := &Symbol{Token: boolTok, Value: "Bool", Type: ASymbolType}

	spec := &ProtocolMethodSpec{
		Name:              "=",
		RawArgs:           rawArgs,
		RawReturn:         rawReturn,
		DispatchIndices:   []int{0, 1},
		MinArity:          2,
		IsVariadic:        false,
		CrossVariantFalse: true,
	}

	proto := &Protocol{
		Token:        eqTok,
		Name:         &Symbol{Token: eqTok, Value: "Eq", Type: ASymbolType},
		PackageID:    "core",
		TypeParams:   []*Symbol{paramSym},
		MethodList:   []*ProtocolMethodSpec{spec},
		Methods:      map[string]*ProtocolMethodSpec{"=": spec},
		Fns:          make(map[string]*ProtocolFn, 1),
		ExactTypes:   make(map[string]bool),
		ImplTypeKeys: make(map[string]bool),
		IsBuiltinEq:  true,
	}
	pf := NewProtocolFn(opTok, proto, spec)
	proto.Fns["="] = pf

	var h BuiltinEqHandlers
	if handlers != nil {
		h = *handlers
	}

	registerConcrete := func(t TypeAsserter, native ProtocolNativeFn) {
		sig := &FnType{
			Token:      opTok,
			Args:       []TypeAsserter{t, t},
			ReturnType: ABoolType,
		}
		impl := pf.BuildProtocolImpl(nil, sig)
		impl.NativeFn = native
		_ = pf.AddImpl(impl)
		proto.RegisterImplRule(nil, []TypeAsserter{t}, nil)
	}

	registerConcrete(AIntType, h.Int)
	registerConcrete(AFloatType, h.Float)
	registerConcrete(AStrType, h.Str)
	registerConcrete(ABytesType, h.Bytes)
	registerConcrete(ABoolType, h.Bool)
	registerConcrete(ANilType, h.Nil)
	registerConcrete(ASymbolType, h.Symbol)
	registerConcrete(AKeywordType, h.Keyword)
	registerConcrete(AAnyStructType, h.Struct)
	registerConcrete(Utf8ErrorType(), h.Utf8Error)

	registerBlanket := func(container TypeAsserter, elemVar *TypeVar, native ProtocolNativeFn) {
		constraint := &TypeConstraint{
			Token:        eqTok,
			ProtocolName: "Eq",
			Protocol:     proto,
			Args:         []TypeAsserter{elemVar},
		}
		sig := &FnType{
			Token:       opTok,
			TypeParams:  []string{elemVar.Name},
			Constraints: []*TypeConstraint{constraint},
			Args:        []TypeAsserter{container, container},
			ReturnType:  ABoolType,
		}
		impl := pf.BuildProtocolImpl(nil, sig)
		impl.NativeFn = native
		_ = pf.AddImpl(impl)
		proto.RegisterImplRule([]string{elemVar.Name}, []TypeAsserter{container}, []*TypeConstraint{constraint})
	}

	tvList := &TypeVar{Token: aTok, Name: "a"}
	registerBlanket(&ListType{Token: &tokens.Token{Type: "builtin", Literal: "List"}, ElementType: tvList}, tvList, h.List)

	tvVec := &TypeVar{Token: aTok, Name: "a"}
	registerBlanket(&VecType{Token: &tokens.Token{Type: "builtin", Literal: "Vec"}, ElementType: tvVec}, tvVec, h.Vec)

	tvOption := &TypeVar{Token: aTok, Name: "a"}
	registerBlanket(OptionOf(tvOption), tvOption, h.Option)

	// (Result t e) where (Eq t) (Eq e)
	tTok := &tokens.Token{Type: "builtin", Literal: "t"}
	eTok := &tokens.Token{Type: "builtin", Literal: "e"}
	tvT := &TypeVar{Token: tTok, Name: "t"}
	tvE := &TypeVar{Token: eTok, Name: "e"}
	resType := ResultOf(tvT, tvE)
	resConstraints := []*TypeConstraint{
		{Token: eqTok, ProtocolName: "Eq", Protocol: proto, Args: []TypeAsserter{tvT}},
		{Token: eqTok, ProtocolName: "Eq", Protocol: proto, Args: []TypeAsserter{tvE}},
	}
	resSig := &FnType{
		Token:       opTok,
		TypeParams:  []string{"t", "e"},
		Constraints: resConstraints,
		Args:        []TypeAsserter{resType, resType},
		ReturnType:  ABoolType,
	}
	resImpl := pf.BuildProtocolImpl(nil, resSig)
	resImpl.NativeFn = h.Result
	_ = pf.AddImpl(resImpl)
	proto.RegisterImplRule([]string{"t", "e"}, []TypeAsserter{resType}, resConstraints)

	// (Map k v) where (Eq k) (Eq v)
	kTok := &tokens.Token{Type: "builtin", Literal: "k"}
	vTok := &tokens.Token{Type: "builtin", Literal: "v"}
	tvK := &TypeVar{Token: kTok, Name: "k"}
	tvV := &TypeVar{Token: vTok, Name: "v"}
	mapType := &MapType{Token: &tokens.Token{Type: "builtin", Literal: "Map"}, KeyType: tvK, ValueType: tvV}
	mapConstraints := []*TypeConstraint{
		{Token: eqTok, ProtocolName: "Eq", Protocol: proto, Args: []TypeAsserter{tvK}},
		{Token: eqTok, ProtocolName: "Eq", Protocol: proto, Args: []TypeAsserter{tvV}},
	}
	mapSig := &FnType{
		Token:       opTok,
		TypeParams:  []string{"k", "v"},
		Constraints: mapConstraints,
		Args:        []TypeAsserter{mapType, mapType},
		ReturnType:  ABoolType,
	}
	mapImpl := pf.BuildProtocolImpl(nil, mapSig)
	mapImpl.NativeFn = h.Map
	_ = pf.AddImpl(mapImpl)
	proto.RegisterImplRule([]string{"k", "v"}, []TypeAsserter{mapType}, mapConstraints)

	// Ordering, SendError, and (TimeoutError e) where (Eq e)
	registerConcrete(OrderingType(), h.Option)
	registerConcrete(SendErrorType(), h.Option)
	tvTimeoutErr := &TypeVar{Token: eTok, Name: "e"}
	registerBlanket(TimeoutErrorOf(tvTimeoutErr), tvTimeoutErr, h.Option)

	return proto
}

// NewBuiltinEqFnType returns the constrained variadic polymorphic signature of top-level `=`:
//
//	(Fn [a a ..a] Bool where (Eq a))
func NewBuiltinEqFnType(eqProto *Protocol) *FnType {
	opTok := &tokens.Token{Type: "builtin", Literal: "="}
	eqTok := &tokens.Token{Type: "builtin", Literal: "Eq"}
	spreadTok := &tokens.Token{Type: "builtin", Literal: ".."}
	tvA := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "a"}, Name: "a"}
	return &FnType{
		Token:      opTok,
		TypeParams: []string{"a"},
		Constraints: []*TypeConstraint{
			{
				Token:        eqTok,
				ProtocolName: "Eq",
				Protocol:     eqProto,
				Args:         []TypeAsserter{tvA},
			},
		},
		Args: []TypeAsserter{
			tvA,
			tvA,
			&VariadicType{Token: spreadTok, ElementType: tvA},
		},
		ReturnType: ABoolType,
	}
}

// MergeBuiltinProtocolImpls copies any non-duplicate implementations and rules
// from src into dst (remapping constraint protocol pointers from src to dst).
// Used when importing modules that register additional impls on built-in `Eq`.
func MergeBuiltinProtocolImpls(dst, src *Protocol) {
	if dst == nil || src == nil || dst == src {
		return
	}
	remapConstraints := func(cs []*TypeConstraint) []*TypeConstraint {
		if len(cs) == 0 {
			return nil
		}
		out := make([]*TypeConstraint, len(cs))
		for i, c := range cs {
			if c != nil && c.Protocol == src {
				cp := *c
				cp.Protocol = dst
				out[i] = &cp
			} else {
				out[i] = c
			}
		}
		return out
	}

	for name, srcPF := range src.Fns {
		dstPF, ok := dst.Fns[name]
		if !ok {
			continue
		}
		for _, impl := range srcPF.AllImpls {
			if dstPF.HasDispatchKey(impl.DispatchKey) {
				continue
			}
			cpImpl := *impl
			if impl.Sig != nil && len(impl.Sig.Constraints) > 0 {
				cpSig := *impl.Sig
				cpSig.Constraints = remapConstraints(impl.Sig.Constraints)
				cpImpl.Sig = &cpSig
			}
			_ = dstPF.AddImpl(&cpImpl)
		}
	}

	for _, rule := range src.ImplRules {
		if dst.ImplTypeKeys[rule.TupleKey] {
			continue
		}
		dst.RegisterImplRule(rule.TypeParams, rule.Args, remapConstraints(rule.Constraints))
	}
}
