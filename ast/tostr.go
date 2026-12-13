package ast

import "github.com/sero-lang/sero/tokens"

// BuiltinToStrHandlers holds optional Go-backed implementations for the built-in
// `ToStr` protocol. When nil (e.g. standalone static typechecker environments),
// only static signatures and impl rules are registered.
type BuiltinToStrHandlers struct {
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
	Utf8Error ProtocolNativeFn
}

// NewBuiltinToStrProtocol constructs a fresh built-in `ToStr` protocol:
//
//	protocol ToStr [a]
//	    anno to_str [a] Str
//
// pre-populated with built-in implementations for Int, Str, Bool, Nil, Symbol,
// Keyword, (List a) where (ToStr a), (Vec a) where (ToStr a), Struct,
// (Option a) where (ToStr a), (Result t e) where (ToStr t) (ToStr e),
// SendError, and (TimeoutError e) where (ToStr e).
func NewBuiltinToStrProtocol(handlers *BuiltinToStrHandlers) *Protocol {
	ConnectCircularReferences()

	toStrTok := &tokens.Token{Type: "builtin", Literal: "ToStr"}
	msgTok := &tokens.Token{Type: "builtin", Literal: "to_str"}
	aTok := &tokens.Token{Type: "builtin", Literal: "a"}
	strTok := &tokens.Token{Type: "builtin", Literal: "Str"}

	paramSym := &Symbol{Token: aTok, Value: "a", Type: ASymbolType}
	rawArgs := &Vector{
		Token: msgTok,
		Value: []Node{paramSym},
		Type:  AVecType,
	}
	rawReturn := &Symbol{Token: strTok, Value: "Str", Type: ASymbolType}

	spec := &ProtocolMethodSpec{
		Name:            "to_str",
		RawArgs:         rawArgs,
		RawReturn:       rawReturn,
		DispatchIndices: []int{0},
		MinArity:        1,
		IsVariadic:      false,
	}

	proto := &Protocol{
		Token:          toStrTok,
		Name:           &Symbol{Token: toStrTok, Value: "ToStr", Type: ASymbolType},
		PackageID:      "core",
		TypeParams:     []*Symbol{paramSym},
		MethodList:     []*ProtocolMethodSpec{spec},
		Methods:        map[string]*ProtocolMethodSpec{"to_str": spec},
		Fns:            make(map[string]*ProtocolFn, 1),
		ExactTypes:     make(map[string]bool),
		ImplTypeKeys:   make(map[string]bool),
		IsBuiltinToStr: true,
	}
	pf := NewProtocolFn(msgTok, proto, spec)
	proto.Fns["to_str"] = pf

	var h BuiltinToStrHandlers
	if handlers != nil {
		h = *handlers
	}

	registerConcrete := func(t TypeAsserter, native ProtocolNativeFn) {
		sig := &FnType{
			Token:      msgTok,
			Args:       []TypeAsserter{t},
			ReturnType: AStrType,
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
	registerConcrete(AAnyStructType, h.Struct)
	registerConcrete(Utf8ErrorType(), h.Utf8Error)

	registerBlanket := func(container TypeAsserter, elemVar *TypeVar, native ProtocolNativeFn) {
		constraint := &TypeConstraint{
			Token:        toStrTok,
			ProtocolName: "ToStr",
			Protocol:     proto,
			Args:         []TypeAsserter{elemVar},
		}
		sig := &FnType{
			Token:       msgTok,
			TypeParams:  []string{elemVar.Name},
			Constraints: []*TypeConstraint{constraint},
			Args:        []TypeAsserter{container},
			ReturnType:  AStrType,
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

	// (Result t e) where (ToStr t) (ToStr e)
	tTok := &tokens.Token{Type: "builtin", Literal: "t"}
	eTok := &tokens.Token{Type: "builtin", Literal: "e"}
	tvT := &TypeVar{Token: tTok, Name: "t"}
	tvE := &TypeVar{Token: eTok, Name: "e"}
	resType := ResultOf(tvT, tvE)
	resConstraints := []*TypeConstraint{
		{Token: toStrTok, ProtocolName: "ToStr", Protocol: proto, Args: []TypeAsserter{tvT}},
		{Token: toStrTok, ProtocolName: "ToStr", Protocol: proto, Args: []TypeAsserter{tvE}},
	}
	resSig := &FnType{
		Token:       msgTok,
		TypeParams:  []string{"t", "e"},
		Constraints: resConstraints,
		Args:        []TypeAsserter{resType},
		ReturnType:  AStrType,
	}
	resImpl := pf.BuildProtocolImpl(nil, resSig)
	resImpl.NativeFn = h.Result
	_ = pf.AddImpl(resImpl)
	proto.RegisterImplRule([]string{"t", "e"}, []TypeAsserter{resType}, resConstraints)

	// SendError and (TimeoutError e) where (ToStr e)
	registerConcrete(SendErrorType(), h.Option)
	tvTimeoutErr := &TypeVar{Token: eTok, Name: "e"}
	registerBlanket(TimeoutErrorOf(tvTimeoutErr), tvTimeoutErr, h.Option)

	return proto
}
