package ast

import (
	"github.com/sero-lang/lm/tokens"
)

type Fn struct {
	Token *tokens.Token
	Args  Node
	Body  *List
	// Module
	ArgTypes   []TypeAsserter
	ReturnType TypeAsserter
	// TODO: Type TypeAsserter
}

func (f *Fn) TokenLiteral() string {
	return f.Token.Literal
}

func (f *Fn) String() string {
	return "fn"
}

func (f *Fn) GetToken() *tokens.Token {
	return f.Token
}
