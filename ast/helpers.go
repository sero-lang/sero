package ast

import (
	"github.com/sero-lang/lm/tokens"
)

var ExpType = &Union{
	Token:    &tokens.Token{Type: "builtin", Literal: "Expr"},
	Variants: []TypeAsserter{ANilType, AIntType, AStrType, ABoolType, ASymbolType},
}
var ANilType = &NilType{Token: &tokens.Token{Literal: "Nil"}}
var AIntType = &IntType{Token: &tokens.Token{Literal: "Int"}}
var AStrType = &StrType{Token: &tokens.Token{Literal: "Str"}}
var ABoolType = &BoolType{Token: &tokens.Token{Literal: "Bool"}}
var ASymbolType = &SymbolType{Token: &tokens.Token{Literal: "Symbol"}}
var AListType = &ListType{Token: &tokens.Token{Literal: "List"}, ElementType: ExpType}
var AVecType = &VecType{Token: &tokens.Token{Literal: "Vec"}, ElementType: ExpType}

// AnyStructType matches any struct (map/record)
var AAnyStructType = &StructType{Token: &tokens.Token{Literal: "Struct"}, Entries: nil}

func ConnectCircularReferences() {
	ExpType.Variants = append(ExpType.Variants, AListType, AVecType, AAnyStructType)
}
