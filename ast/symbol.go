package ast

import "github.com/sero-lang/lm/tokens"

type Symbol struct {
	Token *tokens.Token
	Value string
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
	// do nothing
}
func (s *Symbol) GetType() TypeAsserter {
	return nil
}
