package ast

import "github.com/sero-lang/sero/tokens"

// BuiltinHashHandlers holds optional Go-backed implementations for the built-in
// `Hash` protocol. When nil (e.g. standalone static typechecker environments),
// only static signatures and impl rules are registered.
type BuiltinHashHandlers struct {
	Int       ProtocolNativeFn
	Str       ProtocolNativeFn
	Bytes     ProtocolNativeFn
	Bool      ProtocolNativeFn
	Nil       ProtocolNativeFn
	Symbol    ProtocolNativeFn
	Keyword   ProtocolNativeFn
	List      ProtocolNativeFn
	Vec       ProtocolNativeFn
	Struct    ProtocolNativeFn
	Option    ProtocolNativeFn
	Result    ProtocolNativeFn
	Ordering  ProtocolNativeFn
	Utf8Error ProtocolNativeFn
}

// NewBuiltinHashProtocol constructs a fresh built-in `Hash` protocol:
//
//	protocol Hash [a]
//	    where (Eq a)
//	    anno hash [a] Int
//
// pre-populated with built-in implementations for Int, Str, Bytes, Bool, Nil,
// Symbol, Keyword, Ordering, Utf8Error, SendError, (List a), (Vec a), Struct,
// (Option a), (Result t e), and (TimeoutError e). Float and Map intentionally do
// not implement Hash.
func NewBuiltinHashProtocol(eqProto *Protocol, handlers *BuiltinHashHandlers) *Protocol {
	ConnectCircularReferences()

	hashTok := &tokens.Token{Type: "builtin", Literal: "Hash"}
	msgTok := &tokens.Token{Type: "builtin", Literal: "hash"}
	aTok := &tokens.Token{Type: "builtin", Literal: "a"}
	intTok := &tokens.Token{Type: "builtin", Literal: "Int"}

	paramSym := &Symbol{Token: aTok, Value: "a", Type: ASymbolType}
	tvA := &TypeVar{Token: aTok, Name: "a"}
	rawArgs := &Vector{
		Token: msgTok,
		Value: []Node{paramSym},
		Type:  AVecType,
	}
	rawReturn := &Symbol{Token: intTok, Value: "Int", Type: ASymbolType}

	spec := &ProtocolMethodSpec{
		Name:            "hash",
		RawArgs:         rawArgs,
		RawReturn:       rawReturn,
		DispatchIndices: []int{0},
		MinArity:        1,
		IsVariadic:      false,
	}

	var superConstraints []*TypeConstraint
	if eqProto != nil {
		superConstraints = []*TypeConstraint{
			{
				Token:        hashTok,
				ProtocolName: "Eq",
				Protocol:     eqProto,
				Args:         []TypeAsserter{tvA},
			},
		}
	}

	proto := &Protocol{
		Token:            hashTok,
		Name:             &Symbol{Token: hashTok, Value: "Hash", Type: ASymbolType},
		PackageID:        "core",
		TypeParams:       []*Symbol{paramSym},
		SuperConstraints: superConstraints,
		MethodList:       []*ProtocolMethodSpec{spec},
		Methods:          map[string]*ProtocolMethodSpec{"hash": spec},
		Fns:              make(map[string]*ProtocolFn, 1),
		ExactTypes:       make(map[string]bool),
		ImplTypeKeys:     make(map[string]bool),
		IsBuiltinHash:    true,
	}
	pf := NewProtocolFn(msgTok, proto, spec)
	proto.Fns["hash"] = pf

	var h BuiltinHashHandlers
	if handlers != nil {
		h = *handlers
	}

	registerConcrete := func(t TypeAsserter, native ProtocolNativeFn) {
		sig := &FnType{
			Token:      msgTok,
			Args:       []TypeAsserter{t},
			ReturnType: AIntType,
		}
		impl := pf.BuildProtocolImpl(nil, sig)
		impl.NativeFn = native
		_ = pf.AddImpl(impl)
		proto.RegisterImplRule(nil, []TypeAsserter{t}, nil)
	}

	registerConcrete(AIntType, h.Int)
	registerConcrete(AStrType, h.Str)
	registerConcrete(ABytesType, h.Bytes)
	registerConcrete(ABoolType, h.Bool)
	registerConcrete(ANilType, h.Nil)
	registerConcrete(ASymbolType, h.Symbol)
	registerConcrete(AKeywordType, h.Keyword)
	registerConcrete(OrderingType(), h.Ordering)
	registerConcrete(AAnyStructType, h.Struct)
	registerConcrete(Utf8ErrorType(), h.Utf8Error)
	registerConcrete(SendErrorType(), h.Option)

	registerBlanket := func(container TypeAsserter, elemVar *TypeVar, native ProtocolNativeFn) {
		constraint := &TypeConstraint{
			Token:        hashTok,
			ProtocolName: "Hash",
			Protocol:     proto,
			Args:         []TypeAsserter{elemVar},
		}
		sig := &FnType{
			Token:       msgTok,
			TypeParams:  []string{elemVar.Name},
			Constraints: []*TypeConstraint{constraint},
			Args:        []TypeAsserter{container},
			ReturnType:  AIntType,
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

	// (Result t e) where (Hash t) (Hash e)
	tTok := &tokens.Token{Type: "builtin", Literal: "t"}
	eTok := &tokens.Token{Type: "builtin", Literal: "e"}
	tvT := &TypeVar{Token: tTok, Name: "t"}
	tvE := &TypeVar{Token: eTok, Name: "e"}
	resType := ResultOf(tvT, tvE)
	resConstraints := []*TypeConstraint{
		{Token: hashTok, ProtocolName: "Hash", Protocol: proto, Args: []TypeAsserter{tvT}},
		{Token: hashTok, ProtocolName: "Hash", Protocol: proto, Args: []TypeAsserter{tvE}},
	}
	resSig := &FnType{
		Token:       msgTok,
		TypeParams:  []string{"t", "e"},
		Constraints: resConstraints,
		Args:        []TypeAsserter{resType},
		ReturnType:  AIntType,
	}
	resImpl := pf.BuildProtocolImpl(nil, resSig)
	resImpl.NativeFn = h.Result
	_ = pf.AddImpl(resImpl)
	proto.RegisterImplRule([]string{"t", "e"}, []TypeAsserter{resType}, resConstraints)

	// (TimeoutError e) where (Hash e)
	tvTimeoutErr := &TypeVar{Token: eTok, Name: "e"}
	registerBlanket(TimeoutErrorOf(tvTimeoutErr), tvTimeoutErr, h.Option)

	ApplyBuiltinProtocolDocs(proto)
	return proto
}
