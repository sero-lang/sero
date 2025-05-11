package ast

import (
	"fmt"

	"github.com/sero-lang/lm/tokens"
)

// rename it to ASTNode?
type Node interface {
	TokenLiteral() string
	String() string
}

type TypeAsserter interface {
	AssertType(Node) error
}

// Int
type IntType struct {
	Token *tokens.Token
}

func (i *IntType) AssertType(node Node) error {
	_, ok := node.(*Number)
	if !ok {
		return fmt.Errorf("expected int")
	}
	return nil
}

// Str
type StrType struct {
	Token *tokens.Token
}

func (s *StrType) AssertType(node Node) error {
	_, ok := node.(*String)
	if !ok {
		return fmt.Errorf("expected str")
	}
	return nil
}

// Bool
type BoolType struct {
	Token *tokens.Token
}

func (b *BoolType) AssertType(node Node) error {
	_, ok := node.(*Boolean)
	if !ok {
		return fmt.Errorf("expected bool")
	}
	return nil
}

// Nil
type NilType struct {
	Token *tokens.Token
}

func (n *NilType) AssertType(node Node) error {
	_, ok := node.(*Nil)
	if !ok {
		return fmt.Errorf("expected nil")
	}
	return nil
}

// e.g. {:name Str :age Int}
// e.g. typealias User {:name Str :age Int}
type MapFieldType struct {
	Field Node
	Type  TypeAsserter
}
type MapType struct {
	Token         *tokens.Token
	KeyValueTypes []MapFieldType
}

func (m *MapType) AssertType(node Node) error {
	mp, ok := node.(*Map)
	if !ok {
		return fmt.Errorf("expected map")
	}
	// check if all required keys are present with correct types
	for _, kv := range m.KeyValueTypes {
		fieldName := kv.Field.String()
		var value Node
		for _, entry := range mp.Entries {
			if entry.Key.String() == fieldName {
				value = entry.Value
			}
		}
		if value == nil {
			return fmt.Errorf("Expected a field named %s", fieldName)
		}
		err := kv.Type.AssertType(value)
		if err != nil {
			return err
		}
	}
	return nil
}

// e.g. List Int
type ListType struct {
	Token       *tokens.Token
	ElementType TypeAsserter
}

// e.g. Vec Int
type VecType struct {
	Token       *tokens.Token
	ElementType TypeAsserter
}

// typealias <AliasName> <Type>
// e.g. typealias MyInt Int
// e.g. typealias MyList (List Int)
// e.g. typealias MyList [T] (List T)
type AliasType struct {
	Token *tokens.Token
	Name  Symbol
	Args  List
	Type  TypeAsserter
}

type Variant struct {
	Token *tokens.Token
	Name  Node         // Symbol
	Value TypeAsserter // types
}

func (m *Variant) AssertType(node Node) error {
	return m.Value.AssertType(node)
}

// enum MyEnum
//
//	\ Variant1,
//	\ [Variant2 Int]
//	\ [Variant3 {:name Str :age Int}]
type Enum struct {
	Token    *tokens.Token
	Name     Node // Symbol
	Variants []Variant
}

// type assertion of enum is done by match form
