package ast

import (
	"github.com/sero-lang/lm/tokens"
)

type Fn struct {
	Token *tokens.Token
	Name  string
	Args  Node
	Body  *List
	// Module
	Type      TypeAsserter
	NormArgs  []string
	HasSpread bool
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

func (f *Fn) SetType(t TypeAsserter) {
	f.Type = t
}

func (f *Fn) GetType() TypeAsserter {
	return f.Type
}
