package ast

import "github.com/sero-lang/lm/tokens"

type Fn struct {
	Token *tokens.Token
	Value *List
}

func (f *Fn) TokenLiteral() string {
	return f.Token.Literal
}

func (f *Fn) String() string {
	return f.Token.Literal
}
