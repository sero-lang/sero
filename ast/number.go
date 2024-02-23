package ast

import "github.com/sero-lang/lm/tokens"

type Number struct {
	Token *tokens.Token
	Value int64
}

func (n *Number) TokenLiteral() string {
	return n.Token.Literal
}

func (n *Number) String() string {
	return n.Token.Literal
}
