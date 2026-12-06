package ast

import "github.com/sero-lang/lm/tokens"

// Built-in prelude algebraic data types:
//
//	enum Maybe [a]
//	    None
//	    Some a
//
//	enum Result [e t]
//	    Err e
//	    Ok t
//
// Registered in NewEnvironment() and typechecker.NewTypeEnv() along with bare
// variant aliases (`None`, `Some`, `Err`, `Ok`) so builtins (`car`, `Vec.get`,
// `Str.*`, `os.env`, ...) and user macros always have them in scope.
var (
	MaybeDef  *EnumDef
	ResultDef *EnumDef

	maybeNoneVariant *EnumVariant
	maybeSomeVariant *EnumVariant
	resultErrVariant *EnumVariant
	resultOkVariant  *EnumVariant
)

func init() {
	maybeTok := &tokens.Token{Type: "builtin", Literal: "Maybe"}
	noneTok := &tokens.Token{Type: "builtin", Literal: "None"}
	someTok := &tokens.Token{Type: "builtin", Literal: "Some"}
	tvA := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "a"}, Name: "a"}

	maybeNoneVariant = &EnumVariant{Token: noneTok, Name: "None"}
	maybeSomeVariant = &EnumVariant{Token: someTok, Name: "Some", Payloads: []TypeAsserter{tvA}}
	MaybeDef = &EnumDef{
		Token:      maybeTok,
		Name:       &Symbol{Token: maybeTok, Value: "Maybe", Type: ASymbolType},
		TypeParams: []string{"a"},
		Variants:   []*EnumVariant{maybeNoneVariant, maybeSomeVariant},
		VariantByName: map[string]*EnumVariant{
			"None": maybeNoneVariant,
			"Some": maybeSomeVariant,
		},
	}

	resultTok := &tokens.Token{Type: "builtin", Literal: "Result"}
	errTok := &tokens.Token{Type: "builtin", Literal: "Err"}
	okTok := &tokens.Token{Type: "builtin", Literal: "Ok"}
	tvE := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "e"}, Name: "e"}
	tvT := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "t"}, Name: "t"}

	resultErrVariant = &EnumVariant{Token: errTok, Name: "Err", Payloads: []TypeAsserter{tvE}}
	resultOkVariant = &EnumVariant{Token: okTok, Name: "Ok", Payloads: []TypeAsserter{tvT}}
	ResultDef = &EnumDef{
		Token:      resultTok,
		Name:       &Symbol{Token: resultTok, Value: "Result", Type: ASymbolType},
		TypeParams: []string{"e", "t"},
		Variants:   []*EnumVariant{resultErrVariant, resultOkVariant},
		VariantByName: map[string]*EnumVariant{
			"Err": resultErrVariant,
			"Ok":  resultOkVariant,
		},
	}
}

// MaybeOf constructs the static type `(Maybe elem)` (pass nil for `(Maybe _)`).
func MaybeOf(elem TypeAsserter) *EnumType {
	return &EnumType{
		Token:    MaybeDef.Token,
		Def:      MaybeDef,
		TypeArgs: []TypeAsserter{elem},
	}
}

// ResultOf constructs the static type `(Result errType okType)`.
func ResultOf(errType, okType TypeAsserter) *EnumType {
	return &EnumType{
		Token:    ResultDef.Token,
		Def:      ResultDef,
		TypeArgs: []TypeAsserter{errType, okType},
	}
}

// NoneValue returns a runtime `None` *EnumValue.
func NoneValue() *EnumValue {
	return &EnumValue{
		Token:   maybeNoneVariant.Token,
		Def:     MaybeDef,
		Variant: "None",
		Type:    MaybeDef.WildcardType(),
	}
}

// SomeValue wraps val in a runtime `(Some val)` *EnumValue.
func SomeValue(val Node) *EnumValue {
	return &EnumValue{
		Token:   maybeSomeVariant.Token,
		Def:     MaybeDef,
		Variant: "Some",
		Args:    []Node{val},
	}
}

// SomeConstructor returns the first-class `Some` variant constructor.
func SomeConstructor() *EnumConstructor {
	return &EnumConstructor{
		Token:   maybeSomeVariant.Token,
		Def:     MaybeDef,
		Variant: maybeSomeVariant,
		Type:    MaybeDef.VariantConstructorFnType(maybeSomeVariant),
	}
}

// ErrValue wraps errVal in a runtime `(Err errVal)` *EnumValue.
func ErrValue(errVal Node) *EnumValue {
	return &EnumValue{
		Token:   resultErrVariant.Token,
		Def:     ResultDef,
		Variant: "Err",
		Args:    []Node{errVal},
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

// ErrConstructor returns the first-class `Err` variant constructor.
func ErrConstructor() *EnumConstructor {
	return &EnumConstructor{
		Token:   resultErrVariant.Token,
		Def:     ResultDef,
		Variant: resultErrVariant,
		Type:    ResultDef.VariantConstructorFnType(resultErrVariant),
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
