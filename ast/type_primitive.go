package ast

import (
	"fmt"

	"github.com/sero-lang/lm/tokens"
)

// Int
type IntType struct {
	Token *tokens.Token
}

func (i *IntType) String() string {
	if i.Token != nil && i.Token.Literal != "" {
		return i.Token.Literal
	}
	return "Int"
}
func (i *IntType) TokenLiteral() string {
	return i.String()
}

func (i *IntType) GetToken() *tokens.Token {
	return i.Token
}

func (i *IntType) SetType(t TypeAsserter) {
	// no-op
}
func (i *IntType) GetType() TypeAsserter {
	return i
}

func (i *IntType) ConstructType(node Node) error {
	num, err := i.AssertType(node)
	if err != nil {
		return err
	}
	num.SetType(i)
	return nil
}

func (i *IntType) AssertType(node Node) (Node, error) {
	num, ok := node.(*Number)
	if !ok {
		return nil, fmt.Errorf("expected int, got %T", node)
	}
	return num, nil
}

func (i *IntType) ZeroValue() Node {
	return &Number{Value: 0, Token: &tokens.Token{Type: "number", Literal: "0"}, Type: AIntType}
}

// Str
type StrType struct {
	Token *tokens.Token
}

func (s *StrType) String() string {
	if s.Token != nil && s.Token.Literal != "" {
		return s.Token.Literal
	}
	return "Str"
}
func (s *StrType) TokenLiteral() string {
	return s.String()
}

func (i *StrType) GetToken() *tokens.Token {
	return i.Token
}

func (i *StrType) SetType(t TypeAsserter) {
	// no-op
}

func (i *StrType) GetType() TypeAsserter {
	return i
}

func (s *StrType) ConstructType(node Node) error {
	val, err := s.AssertType(node)
	if err != nil {
		return err
	}
	val.SetType(s)
	return nil
}

func (s *StrType) AssertType(node Node) (Node, error) {
	_, ok := node.(*String)
	if !ok {
		return nil, fmt.Errorf("expected str")
	}
	return node, nil
}

func (s *StrType) ZeroValue() Node {
	return &String{Value: "", Token: &tokens.Token{Type: "string", Literal: ""}, Type: AStrType}
}

// Bool
type BoolType struct {
	Token *tokens.Token
}

func (b *BoolType) String() string {
	if b.Token != nil && b.Token.Literal != "" {
		return b.Token.Literal
	}
	return "Bool"
}
func (b *BoolType) TokenLiteral() string {
	return b.String()
}
func (i *BoolType) GetToken() *tokens.Token {
	return i.Token
}
func (i *BoolType) SetType(t TypeAsserter) {
	// no-op
}
func (i *BoolType) GetType() TypeAsserter {
	return i
}
func (b *BoolType) ConstructType(node Node) error {
	val, err := b.AssertType(node)
	if err != nil {
		return err
	}
	val.SetType(b)
	return nil
}
func (b *BoolType) AssertType(node Node) (Node, error) {
	_, ok := node.(*Boolean)
	if !ok {
		return nil, fmt.Errorf("expected bool")
	}
	return node, nil
}

func (b *BoolType) ZeroValue() Node {
	return &Boolean{Value: false, Token: &tokens.Token{Type: "boolean", Literal: "false"}, Type: ABoolType}
}

// Nil
type NilType struct {
	Token *tokens.Token
}

func (n *NilType) String() string {
	if n.Token != nil && n.Token.Literal != "" {
		return n.Token.Literal
	}
	return "Nil"
}
func (n *NilType) TokenLiteral() string {
	return n.String()
}
func (i *NilType) GetToken() *tokens.Token {
	return i.Token
}
func (i *NilType) SetType(t TypeAsserter) {
	// no-op
}
func (i *NilType) GetType() TypeAsserter {
	return i
}
func (n *NilType) ConstructType(node Node) error {
	val, err := n.AssertType(node)
	if err != nil {
		return err
	}
	val.SetType(n)
	return nil
}
func (n *NilType) AssertType(node Node) (Node, error) {
	_, ok := node.(*Nil)
	if !ok {
		return nil, fmt.Errorf("expected nil")
	}
	return node, nil
}

func (n *NilType) ZeroValue() Node {
	return &Nil{Token: &tokens.Token{Type: "nil", Literal: "nil"}, Type: ANilType}
}
