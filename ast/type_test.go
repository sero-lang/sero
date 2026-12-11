package ast

import (
	"testing"

	"github.com/sero-lang/lm/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestNominal(name string, body TypeAsserter, isStruct bool) *NominalType {
	def := &NominalDef{
		Name:     &Symbol{Value: name},
		IsStruct: isStruct,
		Body:     body,
	}
	nt := &NominalType{Def: def}
	def.ZeroType = nt
	return nt
}

func TestTypeKeyAndCycleSafety(t *testing.T) {
	ConnectCircularReferences()

	assert.Equal(t, "Int", TypeKey(AIntType))
	assert.Equal(t, "Keyword", TypeKey(AKeywordType))
	assert.Equal(t, "Any", TypeKey(AAnyType))
	assert.Equal(t, "Expr", TypeKey(ExpType))
	assert.Equal(t, "(List Expr)", TypeKey(AListType))
	assert.Equal(t, "(Vec Expr)", TypeKey(AVecType))
	assert.Equal(t, "Struct", TypeKey(AAnyStructType))

	// Union ordering is canonicalized regardless of variant order
	u1 := &Union{Variants: []TypeAsserter{AStrType, AIntType}}
	u2 := &Union{Variants: []TypeAsserter{AIntType, AStrType}}
	assert.Equal(t, TypeKey(u1), TypeKey(u2))

	// Recursive union does not infinite-loop
	rec := &Union{}
	rec.Variants = []TypeAsserter{AIntType, &ListType{ElementType: rec}}
	assert.NotEmpty(t, TypeKey(rec))
}

func TestIsAssignableTo(t *testing.T) {
	ConnectCircularReferences()

	myInt := newTestNominal("MyInt", AIntType, false)
	yourInt := newTestNominal("YourInt", AIntType, false)

	// Strict nominal isolation (no silent coercion to underlying primitive)
	assert.True(t, IsAssignableTo(myInt, myInt))
	assert.False(t, IsAssignableTo(yourInt, myInt))
	assert.False(t, IsAssignableTo(AIntType, myInt))
	assert.False(t, IsAssignableTo(myInt, AIntType))

	// Any vs Expr separation
	assert.True(t, IsAssignableTo(AIntType, ExpType))
	assert.True(t, IsAssignableTo(AKeywordType, ExpType))
	assert.True(t, IsAssignableTo(AIntType, AAnyType))
	assert.True(t, IsAssignableTo(myInt, AAnyType))
	assert.False(t, IsAssignableTo(myInt, ExpType))
	assert.False(t, IsAssignableTo(AAnyType, ExpType))
	assert.True(t, IsAssignableTo(ExpType, AAnyType))
	assert.True(t, IsAssignableTo(&ListType{ElementType: AIntType}, ExpType))
	assert.False(t, IsAssignableTo(&ListType{ElementType: myInt}, ExpType))
	assert.True(t, IsAssignableTo(&ListType{ElementType: myInt}, &ListType{ElementType: AAnyType}))

	// Unions
	errType := newTestNominal("Err", AStrType, false)
	resultType := &Union{Variants: []TypeAsserter{errType, AStrType}}
	flippedUnion := &Union{Variants: []TypeAsserter{AStrType, errType}}
	assert.True(t, IsAssignableTo(AStrType, resultType))
	assert.True(t, IsAssignableTo(errType, resultType))
	assert.True(t, IsAssignableTo(flippedUnion, resultType))
	assert.False(t, IsAssignableTo(resultType, AStrType))

	// VecLiteralType -> VecType
	vecIntLit := &VecLiteralType{ElementType: []TypeAsserter{AIntType, AIntType}}
	vecInt := &VecType{ElementType: AIntType}
	vecStr := &VecType{ElementType: AStrType}
	assert.True(t, IsAssignableTo(vecIntLit, vecInt))
	assert.False(t, IsAssignableTo(vecIntLit, vecStr))
	assert.True(t, IsAssignableTo(&VecLiteralType{}, vecStr)) // empty vec matches any Vec T

	// Unnamed structural structs vs nominal structs
	cfgStruct := &StructType{
		Entries: map[string]*FieldType{
			":dir": {Field: &Keyword{Value: ":dir", Token: &tokens.Token{Literal: ":dir"}}, Type: AStrType},
		},
	}
	namedConfig := newTestNominal("Config", cfgStruct, true)
	emptyStruct := &StructType{Entries: map[string]*FieldType{}}
	exactStruct := &StructType{Entries: map[string]*FieldType{
		":dir": {Field: &Keyword{Value: ":dir", Token: &tokens.Token{Literal: ":dir"}}, Type: AStrType},
	}}
	badField := &StructType{Entries: map[string]*FieldType{
		":dir": {Field: &Keyword{Value: ":dir", Token: &tokens.Token{Literal: ":dir"}}, Type: AIntType},
	}}
	unknownField := &StructType{Entries: map[string]*FieldType{
		":oops": {Field: &Keyword{Value: ":oops", Token: &tokens.Token{Literal: ":oops"}}, Type: AStrType},
	}}
	// Structural match requires exact field set
	assert.True(t, IsAssignableTo(exactStruct, cfgStruct))
	assert.False(t, IsAssignableTo(emptyStruct, cfgStruct))
	assert.False(t, IsAssignableTo(badField, cfgStruct))
	assert.False(t, IsAssignableTo(unknownField, cfgStruct))
	// Nominal struct is distinct from unnamed struct
	assert.False(t, IsAssignableTo(exactStruct, namedConfig))
	assert.False(t, IsAssignableTo(namedConfig, cfgStruct))
	assert.False(t, IsAssignableTo(namedConfig, AAnyStructType))
	assert.True(t, IsAssignableTo(exactStruct, AAnyStructType))
	assert.True(t, IsAssignableTo(exactStruct, ExpType))
	assert.False(t, IsAssignableTo(namedConfig, ExpType))
	assert.True(t, IsAssignableTo(namedConfig, AAnyType))
	// Non-Expr unnamed struct cannot widen to bare Struct or Expr (prevents nominal leakage into Expr)
	nonExprStruct := &StructType{Entries: map[string]*FieldType{
		":cfg": {Field: &Keyword{Value: ":cfg", Token: &tokens.Token{Literal: ":cfg"}}, Type: namedConfig},
	}}
	assert.False(t, IsAssignableTo(nonExprStruct, AAnyStructType))
	assert.False(t, IsAssignableTo(nonExprStruct, ExpType))

	// Variadic FnType satisfies fixed-arity FnType
	addType := &FnType{Args: []TypeAsserter{&VariadicType{ElementType: AIntType}}, ReturnType: AIntType}
	binInt := &FnType{Args: []TypeAsserter{AIntType, AIntType}, ReturnType: AIntType}
	binStr := &FnType{Args: []TypeAsserter{AStrType, AStrType}, ReturnType: AStrType}
	assert.True(t, IsAssignableTo(addType, binInt))
	assert.False(t, IsAssignableTo(addType, binStr))
}

func TestNominalValueImmutabilityAndMatchesValue(t *testing.T) {
	ConnectCircularReferences()

	myInt := newTestNominal("MyInt", AIntType, false)
	num := &Number{Value: 42, Type: AIntType}
	wrapped, err := myInt.ConstructValue(num, nil)
	require.NoError(t, err)
	assert.Equal(t, AIntType, num.GetType(), "ConstructValue must never mutate inner node")
	assert.Equal(t, myInt, wrapped.GetType())

	// Strict nominal runtime matching
	assert.False(t, MatchesValue(AIntType, wrapped))
	assert.True(t, MatchesValue(myInt, wrapped))
	assert.True(t, MatchesValue(AAnyType, wrapped))
	assert.False(t, MatchesValue(ExpType, wrapped))

	// Nested nominal wrappers preserve both layers
	wrapDef := &NominalDef{
		Name:       &Symbol{Value: "Wrap"},
		TypeParams: []string{"t"},
		Body:       &TypeVar{Name: "t"},
	}
	wrapMyInt := &NominalType{Def: wrapDef, TypeArgs: []TypeAsserter{myInt}}
	outerWrapped, err := wrapMyInt.ConstructValue(wrapped, nil)
	require.NoError(t, err)
	assert.True(t, MatchesValue(wrapMyInt, outerWrapped))
	assert.False(t, MatchesValue(&NominalType{Def: wrapDef, TypeArgs: []TypeAsserter{AIntType}}, outerWrapped))
	assert.Equal(t, wrapped, outerWrapped.Value)

	// Struct construction creates a fresh copy with defaults without mutating input
	st := &StructType{
		Entries: map[string]*FieldType{
			":name": {Field: &Keyword{Value: ":name", Token: &tokens.Token{Literal: ":name"}}, Type: AStrType},
		},
	}
	userType := newTestNominal("User", st, true)
	empty := &Struct{Entries: map[string]*StructField{}, Type: AAnyStructType}
	userVal, err := userType.ConstructValue(empty, nil)
	require.NoError(t, err)
	assert.Empty(t, empty.Entries, "input struct must not be mutated")
	innerStruct, ok := userVal.Value.(*Struct)
	require.True(t, ok)
	assert.Equal(t, "", innerStruct.Entries[":name"].Value.String())
}

func TestProtocolDispatchStrictNominalP1(t *testing.T) {
	ConnectCircularReferences()

	proto := &Protocol{
		Token:      &tokens.Token{Literal: "protocol"},
		Name:       &Symbol{Value: "Printable"},
		TypeParams: []*Symbol{{Value: "a"}},
		Methods:    make(map[string]*ProtocolMethodSpec),
		Fns:        make(map[string]*ProtocolFn),
	}
	spec := &ProtocolMethodSpec{
		Name:            "show",
		DispatchIndices: []int{0},
		MinArity:        1,
	}
	pf := NewProtocolFn(&tokens.Token{Literal: "show"}, proto, spec)
	proto.Methods["show"] = spec
	proto.Fns["show"] = pf

	intSig := &FnType{Args: []TypeAsserter{AIntType}, ReturnType: AStrType}
	intImpl := pf.BuildProtocolImpl(&Fn{Name: "show", Type: intSig}, intSig)
	require.NoError(t, pf.AddImpl(intImpl))
	proto.RegisterImplType([]TypeAsserter{AIntType})

	// Exact Int hit in O(1)
	matched, err := pf.Dispatch([]Node{&Number{Value: 7, Type: AIntType}})
	require.NoError(t, err)
	assert.Equal(t, intImpl, matched)

	// Strict nominal: SecretId wrapping Int does NOT inherit Int's impl
	secretId := newTestNominal("SecretId", AIntType, false)
	secretVal, err := secretId.ConstructValue(&Number{Value: 7, Type: AIntType}, nil)
	require.NoError(t, err)
	_, err = pf.Dispatch([]Node{secretVal})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no implementation of protocol Printable for SecretId")
	assert.False(t, proto.HasImplForType(secretId))
	assert.False(t, proto.HasImplForValue(secretVal))

	// Duplicate impl rejected
	err = pf.AddImpl(pf.BuildProtocolImpl(&Fn{Name: "show", Type: intSig}, intSig))
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "duplicate implementation")

	// Clone isolates state
	cloned := proto.Clone()
	secretSig := &FnType{Args: []TypeAsserter{secretId}, ReturnType: AStrType}
	require.NoError(t, cloned.Fns["show"].AddImpl(cloned.Fns["show"].BuildProtocolImpl(&Fn{Name: "show", Type: secretSig}, secretSig)))
	cloned.RegisterImplType([]TypeAsserter{secretId})
	assert.True(t, cloned.HasImplForType(secretId))
	assert.False(t, proto.HasImplForType(secretId), "mutating cloned Protocol must not affect original")
}

func TestGenericsHelpersAndCyclicUnionSubstitute(t *testing.T) {
	ConnectCircularReferences()

	tvA := &TypeVar{Name: "a"}
	listA := &ListType{ElementType: tvA}
	unionA := &Union{Variants: []TypeAsserter{ANilType, tvA}}

	assert.Equal(t, []string{"a"}, CollectTypeVars(unionA))
	assert.True(t, ContainsTypeVar(listA))
	assert.False(t, ContainsTypeVar(AIntType))

	// Substitution replaces TypeVars cleanly and simplifies Unions
	subInt := SubstituteType(unionA, map[string]TypeAsserter{"a": AIntType})
	assert.Equal(t, "(Union Nil Int)", TypeName(subInt))
	subExpr := SubstituteType(unionA, map[string]TypeAsserter{"a": ExpType})
	assert.Equal(t, ExpType, subExpr)

	// Cyclic parameterized union substitution (e.g. Tree [a] = Union a (List (Tree a)))
	treeA := &Union{Token: &tokens.Token{Literal: "Union"}}
	treeA.Variants = []TypeAsserter{tvA, &ListType{ElementType: treeA}}
	treeInt := SubstituteType(treeA, map[string]TypeAsserter{"a": AIntType})
	assert.True(t, IsAssignableTo(AIntType, treeInt))
	assert.True(t, IsAssignableTo(&ListType{ElementType: AIntType}, treeInt))
	assert.True(t, IsAssignableTo(&ListType{ElementType: &ListType{ElementType: AIntType}}, treeInt))
	assert.False(t, IsAssignableTo(AStrType, treeInt))
	assert.False(t, ContainsTypeVar(treeInt))

	// Empty list () subsumed by parameterized (List a) in CombineTypes
	combined := CombineTypes(AEmptyListType, listA)
	assert.Equal(t, "(List a)", TypeName(combined))

	// Identifier capitalization & built-in typo checks
	assert.True(t, IsUppercaseIdent("Maybe"))
	assert.False(t, IsUppercaseIdent("maybe"))
	assert.True(t, IsLowercaseIdent("item"))
	assert.False(t, IsLowercaseIdent("Item"))
	correct, isTypo := IsBuiltinTypeTypo("int")
	assert.True(t, isTypo)
	assert.Equal(t, "Int", correct)
	correct, isTypo = IsBuiltinTypeTypo("any")
	assert.True(t, isTypo)
	assert.Equal(t, "Any", correct)
	_, isTypo = IsBuiltinTypeTypo("a")
	assert.False(t, isTypo)
}

func TestBuiltinVecMethodsAndStripReceiverFnType(t *testing.T) {
	ConnectCircularReferences()

	methods := NewBuiltinVecMethods(nil)
	require.Contains(t, methods, "count")
	require.Contains(t, methods, "nth")
	require.Contains(t, methods, "assoc")
	require.Contains(t, methods, "conj")

	// StripReceiverFnType prunes unreferenced TypeParams (e.g. count : (Fn [(Vec a)] Int) -> (Fn [] Int))
	strippedCount := StripReceiverFnType(methods["count"].Sig)
	assert.Empty(t, strippedCount.TypeParams)
	assert.Equal(t, "(Fn [] Int)", TypeName(strippedCount))

	// StripReceiverFnType preserves still-referenced TypeParams (e.g. conj : (Fn [(Vec a) a] (Vec a)) -> (Fn [a] (Vec a)))
	strippedConj := StripReceiverFnType(methods["conj"].Sig)
	assert.Equal(t, []string{"a"}, strippedConj.TypeParams)
	assert.Equal(t, "(Fn [a] (Vec a))", TypeName(strippedConj))

	// Environment built-in method registration walks outward through parent frames
	root := NewEnvironment()
	root.RegisterBuiltinMethods("Vec", methods)
	child := ExtendEnvironment(root)
	m, ok := child.GetBuiltinMethod("Vec", "conj")
	require.True(t, ok)
	assert.Equal(t, "(Fn [(Vec a) a] (Vec a))", TypeName(m.Sig))
	_, ok = child.GetBuiltinMethod("Vec", "missing")
	assert.False(t, ok)
}
