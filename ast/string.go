package ast

import (
	"fmt"

	"github.com/sero-lang/sero/tokens"
)

type String struct {
	Token *tokens.Token
	Value string
	Type  TypeAsserter
}

func (s *String) TokenLiteral() string {
	return s.Token.Literal
}

func (s *String) String() string {
	return s.Value
}

func (s *String) GetToken() *tokens.Token {
	return s.Token
}

func (s *String) SetType(t TypeAsserter) {
	s.Type = t
}

func (s *String) GetType() TypeAsserter {
	return s.Type
}

func Concat(a Node, b Node) Node {
	strA, ok := a.(*String)
	if !ok {
		panic("expected string")
	}
	strB, ok := b.(*String)
	if !ok {
		panic("expected string")
	}
	return &String{Value: fmt.Sprintf("%s%s", strA.Value, strB.Value)}
}
