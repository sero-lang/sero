package ast

import (
	"github.com/sero-lang/lm/tokens"
)

type BuiltInFn = func(*List) (Node, error)

type BuiltIn struct {
	Token  *tokens.Token
	EvalFn BuiltInFn
	Type   TypeAsserter
}

func (b *BuiltIn) TokenLiteral() string {
	return b.Token.Literal
}

func (b *BuiltIn) String() string {
	return b.Token.Literal
}

func (b *BuiltIn) GetToken() *tokens.Token {
	return b.Token
}

func (b *BuiltIn) SetType(t TypeAsserter) {
	b.Type = t
}
func (b *BuiltIn) GetType() TypeAsserter {
	return b.Type
}
