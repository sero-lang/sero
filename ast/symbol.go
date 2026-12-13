package ast

import "github.com/sero-lang/sero/tokens"

type Symbol struct {
	Token *tokens.Token
	Value string
	Type  TypeAsserter
}

func (s *Symbol) TokenLiteral() string {
	return s.Token.Literal
}

func (s *Symbol) String() string {
	return s.Token.Literal
}

func (s *Symbol) GetToken() *tokens.Token {
	return s.Token
}

func (s *Symbol) SetType(t TypeAsserter) {
	s.Type = t
}
func (s *Symbol) GetType() TypeAsserter {
	return s.Type
}
