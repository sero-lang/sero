package ast

import (
	"fmt"

	"github.com/sero-lang/sero/tokens"
)

type Boolean struct {
	Token *tokens.Token
	Value bool
	Type  TypeAsserter
}

func (b *Boolean) TokenLiteral() string {
	return b.Token.Literal
}

func (b *Boolean) String() string {
	return fmt.Sprintf("%t", b.Value)
}

func (b *Boolean) GetToken() *tokens.Token {
	return b.Token
}

func (b *Boolean) SetType(t TypeAsserter) {
	b.Type = t
}

func (b *Boolean) GetType() TypeAsserter {
	return b.Type
}

func (b *Boolean) Str() string {
	if b.Value {
		return "true"
	}
	return "false"
}
