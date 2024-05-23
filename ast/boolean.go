package ast

import (
	"fmt"

	"github.com/sero-lang/lm/tokens"
)

type Boolean struct {
	Token *tokens.Token
	Value bool
}

func (b *Boolean) TokenLiteral() string {
	return b.Token.Literal
}

func (b *Boolean) String() string {
	return fmt.Sprintf("%t", b.Value)
}
