package ast

import "github.com/sero-lang/sero/tokens"

type If struct {
	Token     *tokens.Token
	Predicate Node
	IfTrue    Node
	Else      Node
}

func (i *If) TokenLiteral() string {
	return i.Token.Literal
}

func (i *If) String() string {
	return i.Token.Literal
}

func (i *If) GetToken() *tokens.Token {
	return i.Token
}
