package ast

import "github.com/sero-lang/lm/tokens"

type Quote struct {
	Token *tokens.Token
	// rename it to Value?
	Value Node
}

func (q *Quote) TokenLiteral() string {
	return q.Token.Literal
}

func (q *Quote) String() string {
	return q.Token.Literal
}
