package ast

import (
	"testing"

	"github.com/sero-lang/lm/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTypeKeyAndCycleSafety(t *testing.T) {
	ConnectCircularReferences()

	assert.Equal(t, "Int", TypeKey(AIntType))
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

	myInt := &CustomType{Name: &Symbol{Value: "MyInt"}, Def: AIntType}
	yourInt := &CustomType{Name: &Symbol{Value: "YourInt"}, Def: AIntType}

	// Nominal isolation
	assert.True(t, IsAssignableTo(myInt, myInt, false))
	assert.False(t, IsAssignableTo(yourInt, myInt, false))
	assert.False(t, IsAssignableTo(AIntType, myInt, false))

	// Option P1: strictNominal blocks CustomType -> underlying primitive
	assert.True(t, IsAssignableTo(myInt, AIntType, false))
	assert.False(t, IsAssignableTo(myInt, AIntType, true))

	// Unions
	errType := &CustomType{Name: &Symbol{Value: "Err"}, Def: AStrType}
	resultType := &Union{Variants: []TypeAsserter{errType, AStrType}}
	flippedUnion := &Union{Variants: []TypeAsserter{AStrType, errType}}
	assert.True(t, IsAssignableTo(AStrType, resultType, false))
	assert.True(t, IsAssignableTo(errType, resultType, false))
	assert.True(t, IsAssignableTo(flippedUnion, resultType, false))
	assert.False(t, IsAssignableTo(resultType, AStrType, false))

	// Named union (e.g. ExecResult)
	execResult := &CustomType{Name: &Symbol{Value: "ExecResult"}, Def: resultType}
	assert.True(t, IsAssignableTo(AStrType, execResult, false))
	assert.True(t, IsAssignableTo(errType, execResult, false))
	assert.True(t, IsAssignableTo(execResult, resultType, false))
	assert.False(t, IsAssignableTo(execResult, AStrType, false))

	// VecLiteralType -> VecType
	vecIntLit := &VecLiteralType{ElementType: []TypeAsserter{AIntType, AIntType}}
	vecInt := &VecType{ElementType: AIntType}
	vecStr := &VecType{ElementType: AStrType}
	assert.True(t, IsAssignableTo(vecIntLit, vecInt, false))
	assert.False(t, IsAssignableTo(vecIntLit, vecStr, false))
	assert.True(t, IsAssignableTo(&VecLiteralType{}, vecStr, false)) // empty vec matches any Vec T

	// Anonymous Struct -> CustomType(StructType) allowed only when !strictNominal
	cfgStruct := &StructType{
		Entries: map[string]*FieldType{
			":dir": {Field: &Keyword{Value: ":dir"}, Type: AStrType},
		},
	}
	execConfig := &CustomType{Name: &Symbol{Value: "ExecConfig"}, Def: cfgStruct}
	emptyStruct := &StructType{Entries: map[string]*FieldType{}}
	validPartial := &StructType{Entries: map[string]*FieldType{
		":dir": {Field: &Keyword{Value: ":dir"}, Type: AStrType},
	}}
	badField := &StructType{Entries: map[string]*FieldType{
		":dir": {Field: &Keyword{Value: ":dir"}, Type: AIntType},
	}}
	unknownField := &StructType{Entries: map[string]*FieldType{
		":oops": {Field: &Keyword{Value: ":oops"}, Type: AStrType},
	}}
	assert.True(t, IsAssignableTo(emptyStruct, execConfig, false))
	assert.True(t, IsAssignableTo(validPartial, execConfig, false))
	assert.False(t, IsAssignableTo(badField, execConfig, false))
	assert.False(t, IsAssignableTo(unknownField, execConfig, false))
	assert.False(t, IsAssignableTo(validPartial, execConfig, true)) // Option P1 strict nominal

	// Variadic FnType satisfies fixed-arity FnType
	addType := &FnType{Args: []TypeAsserter{&VariadicType{ElementType: AIntType}}, ReturnType: AIntType}
	binInt := &FnType{Args: []TypeAsserter{AIntType, AIntType}, ReturnType: AIntType}
	binStr := &FnType{Args: []TypeAsserter{AStrType, AStrType}, ReturnType: AStrType}
	assert.True(t, IsAssignableTo(addType, binInt, false))
	assert.False(t, IsAssignableTo(addType, binStr, false))
}

func TestNonMutatingAssertAndMatchesValue(t *testing.T) {
	ConnectCircularReferences()

	myInt := &CustomType{Name: &Symbol{Value: "MyInt"}, Def: AIntType}
	num := &Number{Value: 42, Type: AIntType}
	require.NoError(t, myInt.ConstructType(num))
	assert.Equal(t, myInt, num.GetType())

	// AssertType on IntType must NOT strip MyInt tag
	_, err := AIntType.AssertType(num)
	require.NoError(t, err)
	assert.Equal(t, myInt, num.GetType())

	// MatchesValue respects strictNominal Option P1
	assert.True(t, MatchesValue(AIntType, num, false))
	assert.False(t, MatchesValue(AIntType, num, true))
	assert.True(t, MatchesValue(myInt, num, true))

	// StructType.AssertType must NOT mutate empty struct entries
	st := &StructType{
		Entries: map[string]*FieldType{
			":name": {Field: &Keyword{Value: ":name"}, Type: AStrType},
		},
	}
	empty := &Struct{Entries: map[string]*StructField{}, Type: AAnyStructType}
	_, err = st.AssertType(empty)
	require.NoError(t, err)
	assert.Empty(t, empty.Entries)

	// CustomType wrapping Union preserves inner variant tag
	stdOut := &CustomType{Name: &Symbol{Value: "StdOut"}, Def: AStrType}
	execRes := &CustomType{Name: &Symbol{Value: "ExecResult"}, Def: &Union{Variants: []TypeAsserter{stdOut}}}
	outVal := &String{Value: "hello", Type: AStrType}
	require.NoError(t, stdOut.ConstructType(outVal))
	require.NoError(t, execRes.ConstructType(outVal))
	assert.Equal(t, stdOut, outVal.GetType(), "ConstructType on Union CustomType must preserve inner StdOut tag")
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

	// Option P1: SecretId wrapping Int does NOT inherit Int's impl
	secretId := &CustomType{Name: &Symbol{Value: "SecretId"}, Def: AIntType}
	secretVal := &Number{Value: 7, Type: secretId}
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

func TestGenericsHelpersAndEmptyListCombine(t *testing.T) {
	ConnectCircularReferences()

	tvA := &TypeVar{Name: "a"}
	listA := &ListType{ElementType: tvA}
	maybeA := &Union{Variants: []TypeAsserter{ANilType, tvA}}

	assert.Equal(t, []string{"a"}, CollectTypeVars(maybeA))
	assert.True(t, ContainsTypeVar(listA))
	assert.False(t, ContainsTypeVar(AIntType))

	// Substitution replaces TypeVars cleanly and simplifies Unions
	subInt := SubstituteType(maybeA, map[string]TypeAsserter{"a": AIntType})
	assert.Equal(t, "(Union Nil Int)", TypeName(subInt))
	subExpr := SubstituteType(maybeA, map[string]TypeAsserter{"a": ExpType})
	assert.Equal(t, ExpType, subExpr)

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
	_, isTypo = IsBuiltinTypeTypo("a")
	assert.False(t, isTypo)
}
