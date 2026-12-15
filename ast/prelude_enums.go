package ast

import "github.com/sero-lang/sero/tokens"

// Built-in prelude algebraic data types:
//
//	enum Option [a]
//	    None
//	    Some a
//
//	enum Result [t e]
//	    Ok t
//	    Error e
//
//	enum Ordering
//	    Less
//	    Equal
//	    Greater
//
// Registered in NewEnvironment() and typechecker.NewTypeEnv() along with their
// variant constructors (`None`, `Some`, `Ok`, `Error`, `Less`, `Equal`, `Greater`) so builtins
// and user macros always have them in scope.
var (
	OptionDef   *EnumDef
	ResultDef   *EnumDef
	OrderingDef *EnumDef

	optionNoneVariant      *EnumVariant
	optionSomeVariant      *EnumVariant
	resultOkVariant        *EnumVariant
	resultErrorVariant     *EnumVariant
	orderingLessVariant    *EnumVariant
	orderingEqualVariant   *EnumVariant
	orderingGreaterVariant *EnumVariant
)

func init() {
	optionTok := &tokens.Token{Type: "builtin", Literal: "Option"}
	noneTok := &tokens.Token{Type: "builtin", Literal: "None"}
	someTok := &tokens.Token{Type: "builtin", Literal: "Some"}
	tvA := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "a"}, Name: "a"}

	optionNoneVariant = &EnumVariant{Token: noneTok, Name: "None"}
	optionSomeVariant = &EnumVariant{Token: someTok, Name: "Some", Payloads: []TypeAsserter{tvA}}
	OptionDef = &EnumDef{
		Token:      optionTok,
		Name:       &Symbol{Token: optionTok, Value: "Option", Type: ASymbolType},
		PackageID:  "core",
		TypeParams: []string{"a"},
		Variants:   []*EnumVariant{optionNoneVariant, optionSomeVariant},
		VariantByName: map[string]*EnumVariant{
			"None": optionNoneVariant,
			"Some": optionSomeVariant,
		},
	}

	resultTok := &tokens.Token{Type: "builtin", Literal: "Result"}
	okTok := &tokens.Token{Type: "builtin", Literal: "Ok"}
	errTok := &tokens.Token{Type: "builtin", Literal: "Error"}
	tvT := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "t"}, Name: "t"}
	tvE := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "e"}, Name: "e"}

	resultOkVariant = &EnumVariant{Token: okTok, Name: "Ok", Payloads: []TypeAsserter{tvT}}
	resultErrorVariant = &EnumVariant{Token: errTok, Name: "Error", Payloads: []TypeAsserter{tvE}}
	ResultDef = &EnumDef{
		Token:      resultTok,
		Name:       &Symbol{Token: resultTok, Value: "Result", Type: ASymbolType},
		PackageID:  "core",
		TypeParams: []string{"t", "e"},
		Variants:   []*EnumVariant{resultOkVariant, resultErrorVariant},
		VariantByName: map[string]*EnumVariant{
			"Ok":    resultOkVariant,
			"Error": resultErrorVariant,
		},
	}

	ordTok := &tokens.Token{Type: "builtin", Literal: "Ordering"}
	lessTok := &tokens.Token{Type: "builtin", Literal: "Less"}
	equalTok := &tokens.Token{Type: "builtin", Literal: "Equal"}
	greaterTok := &tokens.Token{Type: "builtin", Literal: "Greater"}

	orderingLessVariant = &EnumVariant{Token: lessTok, Name: "Less"}
	orderingEqualVariant = &EnumVariant{Token: equalTok, Name: "Equal"}
	orderingGreaterVariant = &EnumVariant{Token: greaterTok, Name: "Greater"}
	OrderingDef = &EnumDef{
		Token:     ordTok,
		Name:      &Symbol{Token: ordTok, Value: "Ordering", Type: ASymbolType},
		PackageID: "core",
		Variants:  []*EnumVariant{orderingLessVariant, orderingEqualVariant, orderingGreaterVariant},
		VariantByName: map[string]*EnumVariant{
			"Less":    orderingLessVariant,
			"Equal":   orderingEqualVariant,
			"Greater": orderingGreaterVariant,
		},
	}
	OrderingDef.ZeroType = &EnumType{Token: ordTok, Def: OrderingDef}
}

// OptionOf constructs the static type `(Option elem)` (pass nil for `(Option _)`).
func OptionOf(elem TypeAsserter) *EnumType {
	return &EnumType{
		Token:    OptionDef.Token,
		Def:      OptionDef,
		TypeArgs: []TypeAsserter{elem},
	}
}

// ResultOf constructs the static type `(Result okType errType)`.
func ResultOf(okType, errType TypeAsserter) *EnumType {
	return &EnumType{
		Token:    ResultDef.Token,
		Def:      ResultDef,
		TypeArgs: []TypeAsserter{okType, errType},
	}
}

// NoneValue returns a runtime `None` *EnumValue.
func NoneValue() *EnumValue {
	return &EnumValue{
		Token:   optionNoneVariant.Token,
		Def:     OptionDef,
		Variant: "None",
		Type:    OptionDef.WildcardType(),
	}
}

// SomeValue wraps val in a runtime `(Some val)` *EnumValue.
func SomeValue(val Node) *EnumValue {
	return &EnumValue{
		Token:   optionSomeVariant.Token,
		Def:     OptionDef,
		Variant: "Some",
		Args:    []Node{val},
	}
}

// SomeConstructor returns the first-class `Some` variant constructor.
func SomeConstructor() *EnumConstructor {
	return &EnumConstructor{
		Token:   optionSomeVariant.Token,
		Def:     OptionDef,
		Variant: optionSomeVariant,
		Type:    OptionDef.VariantConstructorFnType(optionSomeVariant),
	}
}

// OkValue wraps okVal in a runtime `(Ok okVal)` *EnumValue.
func OkValue(okVal Node) *EnumValue {
	return &EnumValue{
		Token:   resultOkVariant.Token,
		Def:     ResultDef,
		Variant: "Ok",
		Args:    []Node{okVal},
	}
}

// ErrorValue wraps errVal in a runtime `(Error errVal)` *EnumValue.
func ErrorValue(errVal Node) *EnumValue {
	return &EnumValue{
		Token:   resultErrorVariant.Token,
		Def:     ResultDef,
		Variant: "Error",
		Args:    []Node{errVal},
	}
}

// OkConstructor returns the first-class `Ok` variant constructor.
func OkConstructor() *EnumConstructor {
	return &EnumConstructor{
		Token:   resultOkVariant.Token,
		Def:     ResultDef,
		Variant: resultOkVariant,
		Type:    ResultDef.VariantConstructorFnType(resultOkVariant),
	}
}

// ErrorConstructor returns the first-class `Error` variant constructor.
func ErrorConstructor() *EnumConstructor {
	return &EnumConstructor{
		Token:   resultErrorVariant.Token,
		Def:     ResultDef,
		Variant: resultErrorVariant,
		Type:    ResultDef.VariantConstructorFnType(resultErrorVariant),
	}
}

// OrderingType returns the concrete static EnumType `Ordering`.
func OrderingType() *EnumType {
	return OrderingDef.ZeroType
}

// LessValue returns a runtime `Less` *EnumValue of type `Ordering`.
func LessValue() *EnumValue {
	return &EnumValue{
		Token:   orderingLessVariant.Token,
		Def:     OrderingDef,
		Variant: "Less",
		Type:    OrderingDef.ZeroType,
	}
}

// EqualValue returns a runtime `Equal` *EnumValue of type `Ordering`.
func EqualValue() *EnumValue {
	return &EnumValue{
		Token:   orderingEqualVariant.Token,
		Def:     OrderingDef,
		Variant: "Equal",
		Type:    OrderingDef.ZeroType,
	}
}

// GreaterValue returns a runtime `Greater` *EnumValue of type `Ordering`.
func GreaterValue() *EnumValue {
	return &EnumValue{
		Token:   orderingGreaterVariant.Token,
		Def:     OrderingDef,
		Variant: "Greater",
		Type:    OrderingDef.ZeroType,
	}
}

// OrderingFromCmp converts a standard three-way int comparison result (<0, 0, >0)
// into the corresponding `Ordering` variant (`Less`, `Equal`, `Greater`).
func OrderingFromCmp(c int) *EnumValue {
	switch {
	case c < 0:
		return LessValue()
	case c > 0:
		return GreaterValue()
	default:
		return EqualValue()
	}
}
