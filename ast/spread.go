package ast

import (
	"github.com/sero-lang/sero/tokens"
)

type Spread struct {
	Token *tokens.Token
	Value string
}

func (s *Spread) TokenLiteral() string {
	return s.Token.Literal
}

func (s *Spread) String() string {
	return s.Token.Literal
}

func (s *Spread) GetToken() *tokens.Token {
	return s.Token
}

func (s *Spread) SetType(t TypeAsserter) {
	// do nothing
}

func (s *Spread) GetType() TypeAsserter {
	return nil
}
