package ast

import "github.com/sero-lang/lm/tokens"

type BuiltInFn = func(*List, *Environment) Node

type BuiltIn struct {
	Token  *tokens.Token
	EvalFn BuiltInFn
}

func (b *BuiltIn) TokenLiteral() string {
	return b.Token.Literal
}

func (b *BuiltIn) String() string {
	return b.Token.Literal
}
