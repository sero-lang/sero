package ast

import "github.com/sero-lang/lm/tokens"

// AnyType is the universal top type (`Any`, analogous to Go's `any`).
// Unlike `Expr` (which represents Lisp S-expression AST nodes), `Any` accepts
// every runtime value: primitives, collections, structs, nominal types,
// functions, and protocol values.
type AnyType struct {
	Token *tokens.Token
}

func (a *AnyType) String() string {
	if a.Token != nil && a.Token.Literal != "" {
		return a.Token.Literal
	}
	return "Any"
}

func (a *AnyType) TokenLiteral() string {
	return a.String()
}

func (a *AnyType) GetToken() *tokens.Token {
	return a.Token
}

func (a *AnyType) SetType(t TypeAsserter) {
	// no-op
}

func (a *AnyType) GetType() TypeAsserter {
	return a
}

func (a *AnyType) ConstructType(node Node) error {
	return nil
}

func (a *AnyType) AssertType(node Node) (Node, error) {
	return node, nil
}

func (a *AnyType) ZeroValue() Node {
	return &Nil{Token: &tokens.Token{Type: tokens.NIL, Literal: tokens.NIL}, Type: ANilType}
}
