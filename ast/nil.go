package ast

import "github.com/sero-lang/lm/tokens"

// TODO: rename these to literals?
// NilLiteral, NumberLiteral, StringLiteral, BooleanLiteral, etc
type Nil struct {
	Token *tokens.Token
	Type  TypeAsserter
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

func (n *Nil) SetType(t TypeAsserter) {
	n.Type = t
}

func (n *Nil) GetType() TypeAsserter {
	return n.Type
}
