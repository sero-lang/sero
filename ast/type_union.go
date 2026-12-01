package ast

import (
	"fmt"

	"github.com/sero-lang/lm/tokens"
)

// Union combines multiple existing types into a single untagged union type.
// e.g. alias Maybe [t] (Union Nil t)
// e.g. alias Result [e t] (Union (Err e) (Ok t))
type Union struct {
	Token    *tokens.Token
	Variants []TypeAsserter
}

func (u *Union) String() string {
	return TypeName(u)
}

func (u *Union) TokenLiteral() string {
	if u.Token != nil {
		return u.Token.Literal
	}
	return "Union"
}

func (u *Union) GetToken() *tokens.Token {
	return u.Token
}

func (u *Union) SetType(t TypeAsserter) {
	// no-op
}

func (u *Union) GetType() TypeAsserter {
	return u
}

func (u *Union) ConstructType(node Node) error {
	_, err := u.AssertType(node)
	return err
}

func (u *Union) AssertType(node Node) (Node, error) {
	var lastErr error
	for _, variant := range u.Variants {
		val, err := variant.AssertType(node)
		if err == nil {
			return val, nil
		}
		lastErr = err
	}
	return nil, fmt.Errorf("no variants matched. last error: %v", lastErr)
}

func (u *Union) ZeroValue() Node {
	// Zero value for union is the zero value of the first variant
	// This is somewhat arbitrary but matches common patterns (e.g., Maybe returns Nil)
	if len(u.Variants) > 0 {
		return u.Variants[0].ZeroValue()
	}
	return &Nil{Token: &tokens.Token{Type: "nil", Literal: "nil"}, Type: ANilType}
}
