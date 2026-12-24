package ast

import "github.com/sero-lang/sero/tokens"

// BuiltinOrdHandlers holds optional Go-backed implementations for the built-in
// `Ord` protocol. When nil (e.g. standalone static typechecker environments),
// only static signatures, impl rules, and default markers are registered.
type BuiltinOrdHandlers struct {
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
	Struct    ProtocolNativeFn
	Option    ProtocolNativeFn
	Result    ProtocolNativeFn
	Ordering  ProtocolNativeFn
	Utf8Error ProtocolNativeFn

	DefaultLt  ProtocolNativeFn
	DefaultLte ProtocolNativeFn
	DefaultGt  ProtocolNativeFn
	DefaultGte ProtocolNativeFn
	DefaultMin ProtocolNativeFn
	DefaultMax ProtocolNativeFn
}

// NewBuiltinOrdProtocol constructs a fresh built-in `Ord` protocol:
//
//	protocol Ord [a]
//	    where (Eq a)
//	    anno cmp [a a] Ordering
//	    anno <   [a a] Bool      ; default via cmp
//	    anno <=  [a a] Bool      ; default via cmp
//	    anno >   [a a] Bool      ; default via cmp
//	    anno >=  [a a] Bool      ; default via cmp
//	    anno min [a a] a         ; default via cmp
//	    anno max [a a] a         ; default via cmp
//
// pre-populated with built-in implementations for Int, Float (total order with NaN < -Inf),
// Str, Bytes, Bool, Nil, Symbol, Keyword, Ordering, Utf8Error, SendError,
// (List a), (Vec a), Struct, (Option a), (Result t e), and (TimeoutError e).
func NewBuiltinOrdProtocol(eqProto *Protocol, handlers *BuiltinOrdHandlers) *Protocol {
	ConnectCircularReferences()

	ordTok := &tokens.Token{Type: "builtin", Literal: "Ord"}
	aTok := &tokens.Token{Type: "builtin", Literal: "a"}
	boolTok := &tokens.Token{Type: "builtin", Literal: "Bool"}
	orderingTok := &tokens.Token{Type: "builtin", Literal: "Ordering"}

	paramSym := &Symbol{Token: aTok, Value: "a", Type: ASymbolType}
	tvA := &TypeVar{Token: aTok, Name: "a"}

	var h BuiltinOrdHandlers
	if handlers != nil {
		h = *handlers
	}
	// Provide non-nil sentinel default handlers even in static-only typechecker envs so
	// spec.HasDefault() reports true when checking user `impl Ord MyType` blocks.
	noopDefault := func(*ProtocolFn, []Node, *Environment) (Node, error) { return nil, nil }
	defaultOrNoop := func(fn ProtocolNativeFn) ProtocolNativeFn {
		if fn != nil {
			return fn
		}
		return noopDefault
	}

	makeSpec := func(name string, rawRet Node, defFn ProtocolNativeFn) *ProtocolMethodSpec {
		tok := &tokens.Token{Type: "builtin", Literal: name}
		return &ProtocolMethodSpec{
			Name:            name,
			RawArgs:         &Vector{Token: tok, Value: []Node{paramSym, paramSym}, Type: AVecType},
			RawReturn:       rawRet,
			DispatchIndices: []int{0, 1},
			MinArity:        2,
			IsVariadic:      false,
			DefaultNativeFn: defFn,
		}
	}

	rawOrdering := &Symbol{Token: orderingTok, Value: "Ordering", Type: ASymbolType}
	rawBool := &Symbol{Token: boolTok, Value: "Bool", Type: ASymbolType}

	cmpSpec := makeSpec("cmp", rawOrdering, nil)
	ltSpec := makeSpec("<", rawBool, defaultOrNoop(h.DefaultLt))
	lteSpec := makeSpec("<=", rawBool, defaultOrNoop(h.DefaultLte))
	gtSpec := makeSpec(">", rawBool, defaultOrNoop(h.DefaultGt))
	gteSpec := makeSpec(">=", rawBool, defaultOrNoop(h.DefaultGte))
	minSpec := makeSpec("min", paramSym, defaultOrNoop(h.DefaultMin))
	maxSpec := makeSpec("max", paramSym, defaultOrNoop(h.DefaultMax))

	specs := []*ProtocolMethodSpec{cmpSpec, ltSpec, lteSpec, gtSpec, gteSpec, minSpec, maxSpec}

	var superConstraints []*TypeConstraint
	if eqProto != nil {
		superConstraints = []*TypeConstraint{
			{
				Token:        ordTok,
				ProtocolName: "Eq",
				Protocol:     eqProto,
				Args:         []TypeAsserter{tvA},
			},
		}
	}

	proto := &Protocol{
		Token:            ordTok,
		Name:             &Symbol{Token: ordTok, Value: "Ord", Type: ASymbolType},
		PackageID:        "core",
		TypeParams:       []*Symbol{paramSym},
		SuperConstraints: superConstraints,
		MethodList:       specs,
		Methods:          make(map[string]*ProtocolMethodSpec, len(specs)),
		Fns:              make(map[string]*ProtocolFn, len(specs)),
		ExactTypes:       make(map[string]bool),
		ImplTypeKeys:     make(map[string]bool),
		IsBuiltinOrd:     true,
	}
	for _, spec := range specs {
		proto.Methods[spec.Name] = spec
		proto.Fns[spec.Name] = NewProtocolFn(&tokens.Token{Type: "builtin", Literal: spec.Name}, proto, spec)
	}

	addAllMethods := func(typeParams []string, constraints []*TypeConstraint, target TypeAsserter, cmpNative ProtocolNativeFn) {
		addOne := func(spec *ProtocolMethodSpec, ret TypeAsserter, native ProtocolNativeFn) {
			pf := proto.Fns[spec.Name]
			sig := &FnType{
				Token:       pf.Token,
				TypeParams:  typeParams,
				Constraints: constraints,
				Args:        []TypeAsserter{target, target},
				ReturnType:  ret,
			}
			impl := pf.BuildProtocolImpl(nil, sig)
			impl.NativeFn = native
			_ = pf.AddImpl(impl)
		}
		addOne(cmpSpec, OrderingType(), cmpNative)
		addOne(ltSpec, ABoolType, ltSpec.DefaultNativeFn)
		addOne(lteSpec, ABoolType, lteSpec.DefaultNativeFn)
		addOne(gtSpec, ABoolType, gtSpec.DefaultNativeFn)
		addOne(gteSpec, ABoolType, gteSpec.DefaultNativeFn)
		addOne(minSpec, target, minSpec.DefaultNativeFn)
		addOne(maxSpec, target, maxSpec.DefaultNativeFn)
	}

	registerConcrete := func(t TypeAsserter, cmpNative ProtocolNativeFn) {
		addAllMethods(nil, nil, t, cmpNative)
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
	registerConcrete(OrderingType(), h.Ordering)
	registerConcrete(AAnyStructType, h.Struct)
	registerConcrete(Utf8ErrorType(), h.Utf8Error)
	registerConcrete(SendErrorType(), h.Option)

	registerBlanket := func(container TypeAsserter, elemVar *TypeVar, cmpNative ProtocolNativeFn) {
		cs := []*TypeConstraint{
			{
				Token:        ordTok,
				ProtocolName: "Ord",
				Protocol:     proto,
				Args:         []TypeAsserter{elemVar},
			},
		}
		addAllMethods([]string{elemVar.Name}, cs, container, cmpNative)
		proto.RegisterImplRule([]string{elemVar.Name}, []TypeAsserter{container}, cs)
	}

	tvList := &TypeVar{Token: aTok, Name: "a"}
	registerBlanket(&ListType{Token: &tokens.Token{Type: "builtin", Literal: "List"}, ElementType: tvList}, tvList, h.List)

	tvVec := &TypeVar{Token: aTok, Name: "a"}
	registerBlanket(&VecType{Token: &tokens.Token{Type: "builtin", Literal: "Vec"}, ElementType: tvVec}, tvVec, h.Vec)

	tvOption := &TypeVar{Token: aTok, Name: "a"}
	registerBlanket(OptionOf(tvOption), tvOption, h.Option)

	// (Result t e) where (Ord t) (Ord e)
	tTok := &tokens.Token{Type: "builtin", Literal: "t"}
	eTok := &tokens.Token{Type: "builtin", Literal: "e"}
	tvT := &TypeVar{Token: tTok, Name: "t"}
	tvE := &TypeVar{Token: eTok, Name: "e"}
	resType := ResultOf(tvT, tvE)
	resConstraints := []*TypeConstraint{
		{Token: ordTok, ProtocolName: "Ord", Protocol: proto, Args: []TypeAsserter{tvT}},
		{Token: ordTok, ProtocolName: "Ord", Protocol: proto, Args: []TypeAsserter{tvE}},
	}
	addAllMethods([]string{"t", "e"}, resConstraints, resType, h.Result)
	proto.RegisterImplRule([]string{"t", "e"}, []TypeAsserter{resType}, resConstraints)

	// (TimeoutError e) where (Ord e)
	tvTimeoutErr := &TypeVar{Token: eTok, Name: "e"}
	registerBlanket(TimeoutErrorOf(tvTimeoutErr), tvTimeoutErr, h.Option)

	ApplyBuiltinProtocolDocs(proto)
	return proto
}
