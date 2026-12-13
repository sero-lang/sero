package ast

import (
	"fmt"

	"github.com/sero-lang/sero/tokens"
)

// Symbol
type SymbolType struct {
	Token *tokens.Token
}

func (i *SymbolType) String() string {
	if i.Token != nil && i.Token.Literal != "" {
		return i.Token.Literal
	}
	return "Symbol"
}
func (i *SymbolType) TokenLiteral() string {
	return i.String()
}

func (i *SymbolType) GetToken() *tokens.Token {
	return i.Token
}

func (i *SymbolType) SetType(t TypeAsserter) {
	// no-op
}
func (i *SymbolType) GetType() TypeAsserter {
	return i
}

func (i *SymbolType) ConstructType(node Node) error {
	return nil
}

func (i *SymbolType) AssertType(node Node) (Node, error) {
	sym, ok := node.(*Symbol)
	if !ok {
		return nil, fmt.Errorf("expected a symbol, got %T", node)
	}
	return sym, nil
}

func (i *SymbolType) ZeroValue() Node {
	// Symbol doesn't have a meaningful zero value, return an empty symbol
	return &Symbol{Value: "", Token: &tokens.Token{Type: "symbol", Literal: ""}, Type: ASymbolType}
}

// Keyword
type KeywordType struct {
	Token *tokens.Token
}

func (k *KeywordType) String() string {
	if k.Token != nil && k.Token.Literal != "" {
		return k.Token.Literal
	}
	return "Keyword"
}
func (k *KeywordType) TokenLiteral() string {
	return k.String()
}
func (k *KeywordType) GetToken() *tokens.Token {
	return k.Token
}
func (k *KeywordType) SetType(t TypeAsserter) {
	// no-op
}
func (k *KeywordType) GetType() TypeAsserter {
	return k
}
func (k *KeywordType) ConstructType(node Node) error {
	val, err := k.AssertType(node)
	if err != nil {
		return err
	}
	val.SetType(k)
	return nil
}
func (k *KeywordType) AssertType(node Node) (Node, error) {
	kw, ok := node.(*Keyword)
	if !ok {
		return nil, fmt.Errorf("expected a keyword, got %T", node)
	}
	return kw, nil
}
func (k *KeywordType) ZeroValue() Node {
	return &Keyword{Value: ":", Token: &tokens.Token{Type: tokens.KEYWORD, Literal: ":"}, Type: k}
}
