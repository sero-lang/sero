package ast

import "github.com/sero-lang/lm/tokens"

type String struct {
	Token *tokens.Token
	Value string
}

func (s *String) TokenLiteral() string {
	return s.Token.Literal
}

func (s *String) String() string {
	return s.Token.Literal
}
