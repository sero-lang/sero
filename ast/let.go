package ast

import "github.com/sero-lang/lm/tokens"

type Let struct {
	Token  *tokens.Token
	Symbol Node
	Value  Node
}

func (l *Let) TokenLiteral() string {
	return l.Token.Literal
}

func (l *Let) String() string {
	return l.Token.Literal
}

func (l *Let) GetToken() *tokens.Token {
	return l.Token
}
