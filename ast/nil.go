package ast

import "github.com/sero-lang/sero/tokens"

// Nil is the sole runtime value (`Nil`) of the 1-value Nil type, used for
// side-effecting / void expressions (e.g. println, 1-armed if, empty do).
type Nil struct {
	Token *tokens.Token
	Type  TypeAsserter
}

// NilValue returns a fresh *Nil value node.
func NilValue() *Nil {
	return &Nil{
		Token: &tokens.Token{Type: tokens.NIL, Literal: tokens.NIL},
		Type:  ANilType,
	}
}

func (n *Nil) TokenLiteral() string {
	if n.Token != nil && n.Token.Literal != "" {
		return n.Token.Literal
	}
	return tokens.NIL
}

func (n *Nil) String() string {
	return n.TokenLiteral()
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
