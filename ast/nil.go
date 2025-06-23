package ast

import "github.com/sero-lang/lm/tokens"

type Nil struct {
	Token *tokens.Token
	Type  *TypeAsserter
}

func (n *Nil) TokenLiteral() string {
	return n.Token.Literal
}

func (n *Nil) String() string {
	return n.Token.Literal
}

func (n *Nil) GetToken() *tokens.Token {
	return n.Token
}
