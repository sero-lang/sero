package ast

import "github.com/sero-lang/sero/tokens"

// Built-in prelude macro diagnostic error type:
//
//	struct MacroError {
//	    :msg Str
//	    :at  Expr
//	}
//
// Registered in NewEnvironment() and typechecker.NewTypeEnv() so fallible
// `defmacro` definitions can return `(Result Expr (Vec MacroError))` without
// extra imports. Omitting `:at` leaves it as the zero-value `Nil` (zero source
// coordinates), which Phase 1 resolves to the macro call site (`&form`).
var MacroErrorDef *NominalDef

func init() {
	ConnectCircularReferences()
	tok := &tokens.Token{Type: "builtin", Literal: "MacroError"}
	msgKey := &Keyword{
		Token: &tokens.Token{Type: tokens.KEYWORD, Literal: ":msg"},
		Value: ":msg",
		Type:  AKeywordType,
	}
	atKey := &Keyword{
		Token: &tokens.Token{Type: tokens.KEYWORD, Literal: ":at"},
		Value: ":at",
		Type:  AKeywordType,
	}
	body := &StructType{
		Token: &tokens.Token{Type: tokens.STRUCT, Literal: "{}"},
		Entries: map[string]*FieldType{
			":msg": {Field: msgKey, Type: AStrType},
			":at":  {Field: atKey, Type: ExpType},
		},
	}
	MacroErrorDef = &NominalDef{
		Token:     tok,
		Name:      &Symbol{Token: tok, Value: "MacroError", Type: ASymbolType},
		Doc:       "Compile-time diagnostic returned inside `(Error [(MacroError {:msg Str :at Expr}) ...])` from a `defmacro`.",
		PackageID: "core",
		IsStruct:  true,
		Body:      body,
	}
	MacroErrorDef.ZeroType = &NominalType{
		Token: tok,
		Def:   MacroErrorDef,
	}
}

// MacroErrorType returns the canonical static NominalType `MacroError`.
func MacroErrorType() *NominalType {
	return MacroErrorDef.ZeroType
}

// NewMacroError constructs a runtime `MacroError` value with message msg and
// optional target AST node at (defaults to zero-token Nil when nil).
func NewMacroError(msg string, at Node) *NominalValue {
	if at == nil {
		at = NilValue()
	}
	msgKey := &Keyword{
		Token: &tokens.Token{Type: tokens.KEYWORD, Literal: ":msg"},
		Value: ":msg",
		Type:  AKeywordType,
	}
	atKey := &Keyword{
		Token: &tokens.Token{Type: tokens.KEYWORD, Literal: ":at"},
		Value: ":at",
		Type:  AKeywordType,
	}
	st := &Struct{
		Token: &tokens.Token{Type: tokens.STRUCT, Literal: "{}"},
		Entries: map[string]*StructField{
			":msg": {
				Key: msgKey,
				Value: &String{
					Token: &tokens.Token{Type: tokens.STRING, Literal: msg},
					Value: msg,
					Type:  AStrType,
				},
			},
			":at": {
				Key:   atKey,
				Value: at,
			},
		},
		Type: MacroErrorDef.Body,
	}
	return &NominalValue{
		Token: MacroErrorDef.Token,
		Def:   MacroErrorDef,
		Value: st,
		Type:  MacroErrorDef.ZeroType,
	}
}
