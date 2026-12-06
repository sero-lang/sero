package ast

import (
	"sync"

	"github.com/sero-lang/lm/tokens"
)

var AAnyType = &AnyType{Token: &tokens.Token{Type: "builtin", Literal: "Any"}}
var ExpType = &Union{
	Token:    &tokens.Token{Type: "builtin", Literal: "Expr"},
	Variants: []TypeAsserter{AUnitType, AIntType, AStrType, ABoolType, ASymbolType, AKeywordType},
}
var AUnitType = &UnitType{Token: &tokens.Token{Literal: "Unit"}}
var AIntType = &IntType{Token: &tokens.Token{Literal: "Int"}}
var AStrType = &StrType{Token: &tokens.Token{Literal: "Str"}}
var ABoolType = &BoolType{Token: &tokens.Token{Literal: "Bool"}}
var ASymbolType = &SymbolType{Token: &tokens.Token{Literal: "Symbol"}}
var AKeywordType = &KeywordType{Token: &tokens.Token{Literal: "Keyword"}}
var AListType = &ListType{Token: &tokens.Token{Literal: "List"}, ElementType: ExpType}
var AEmptyListType = &ListType{Token: &tokens.Token{Literal: "List"}, ElementType: nil}
var AVecType = &VecType{Token: &tokens.Token{Literal: "Vec"}, ElementType: ExpType}

// AnyStructType matches any struct (map/record)
var AAnyStructType = &StructType{Token: &tokens.Token{Literal: "Struct"}, Entries: nil}

var circularRefsOnce sync.Once

func ConnectCircularReferences() {
	circularRefsOnce.Do(func() {
		ExpType.Variants = append(ExpType.Variants, AListType, AVecType, AAnyStructType)
	})
}
