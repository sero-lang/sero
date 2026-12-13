package ast

import "github.com/sero-lang/sero/tokens"

// Unquote represents an unquoted value (`~expr`) inside a struct literal template
// (e.g. `{:name ~expr}`).
type Unquote struct {
	Token *tokens.Token
	Value Node
	Type  TypeAsserter
}

func (u *Unquote) TokenLiteral() string {
	if u.Token != nil {
		return u.Token.Literal
	}
	return "~"
}

func (u *Unquote) String() string {
	if u.Value != nil {
		return "~" + u.Value.String()
	}
	return "~"
}

func (u *Unquote) GetToken() *tokens.Token {
	return u.Token
}

func (u *Unquote) SetType(t TypeAsserter) {
	u.Type = t
}

func (u *Unquote) GetType() TypeAsserter {
	return u.Type
}
