package ast

import (
	"sync"

	"github.com/sero-lang/sero/tokens"
)

var ExpType = &Union{
	Token:    &tokens.Token{Type: "builtin", Literal: "Expr"},
	Variants: []TypeAsserter{ANilType, AIntType, AFloatType, AStrType, ABoolType, ASymbolType, AKeywordType},
}
var ANilType = &NilType{Token: &tokens.Token{Literal: "Nil"}}
var AIntType = &IntType{Token: &tokens.Token{Literal: "Int"}}
var AFloatType = &FloatType{Token: &tokens.Token{Literal: "Float"}}
var AStrType = &StrType{Token: &tokens.Token{Literal: "Str"}}
var ABytesType = &BytesType{Token: &tokens.Token{Literal: "Bytes"}}
var ABoolType = &BoolType{Token: &tokens.Token{Literal: "Bool"}}
var ASymbolType = &SymbolType{Token: &tokens.Token{Literal: "Symbol"}}
var AKeywordType = &KeywordType{Token: &tokens.Token{Literal: "Keyword"}}
var AListType = &ListType{Token: &tokens.Token{Literal: "List"}, ElementType: ExpType}
var AEmptyListType = &ListType{Token: &tokens.Token{Literal: "List"}, ElementType: nil}
var AVecType = &VecType{Token: &tokens.Token{Literal: "Vec"}, ElementType: ExpType}
var AMapType = &MapType{Token: &tokens.Token{Literal: "Map"}}

// AnyStructType matches any struct (map/record)
var AAnyStructType = &StructType{Token: &tokens.Token{Literal: "Struct"}, Entries: nil}

var circularRefsOnce sync.Once

func ConnectCircularReferences() {
	circularRefsOnce.Do(func() {
		ExpType.Variants = append(ExpType.Variants, AListType, AVecType, AAnyStructType)
	})
}
