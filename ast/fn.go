package ast

import "github.com/sero-lang/lm/tokens"

type Fn struct {
	Token *tokens.Token
	Args  Node
	Body  *List
	// Module
}

func (f *Fn) TokenLiteral() string {
	return "fn"
}

func (f *Fn) String() string {
	return "fn"
}
