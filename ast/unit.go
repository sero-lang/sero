package ast

import "github.com/sero-lang/lm/tokens"

// Unit is the sole runtime value (`unit`) of the 1-value Unit type, used for
// side-effecting / void expressions (e.g. println, 1-armed if, empty do).
type Unit struct {
	Token *tokens.Token
	Type  TypeAsserter
}

// UnitValue returns a fresh *Unit value node.
func UnitValue() *Unit {
	return &Unit{
		Token: &tokens.Token{Type: tokens.UNIT, Literal: tokens.UNIT},
		Type:  AUnitType,
	}
}

func (u *Unit) TokenLiteral() string {
	if u.Token != nil && u.Token.Literal != "" {
		return u.Token.Literal
	}
	return tokens.UNIT
}

func (u *Unit) String() string {
	return u.TokenLiteral()
}

func (u *Unit) GetToken() *tokens.Token {
	return u.Token
}

func (u *Unit) SetType(t TypeAsserter) {
	u.Type = t
}

func (u *Unit) GetType() TypeAsserter {
	return u.Type
}
