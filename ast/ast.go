// Note: only variants and type alias can be used to explicitly type annotate values
// e.g.
// correct: let [x 1 user (User {:name Str :age Int})]
// incorrect: let [x (Int 1) users (List ...)]
// The reason being, we cannot create a token of reserved symbol if we want to make it play nice with macro
// ---
// There are 2 types of type definitions
// 1. type, compare it to def x 1
// .   type X Int
// 2. type function, compare it to defn f [x] (+ x 1)
// .   typefn X [T] (List T)
// They should be represented differently at AST level
// ---
// runtime associates variables with value
// compile time associates variables with types
// ---
package ast

import (
	"fmt"

	"github.com/sero-lang/lm/tokens"
)

// rename it to Obj?
type Node interface {
	TokenLiteral() string
	String() string
	GetToken() *tokens.Token
	// apply
	// eval
	// emit
}

type TypeAsserter interface {
	AssertType(Node) error
}

type TypeAnnotator interface {
	AnnotateType(Node) error
}

// Int
type IntType struct {
	Token *tokens.Token
}

func (i *IntType) String() string {
	return i.Token.Literal
}
func (i *IntType) TokenLiteral() string {
	return i.Token.Literal
}

func (i *IntType) GetToken() *tokens.Token {
	return i.Token
}

func (i *IntType) AssertType(node Node) error {
	_, ok := node.(*Number)
	if !ok {
		_, ok := node.(*IntType)
		if !ok {
			return fmt.Errorf("expected int")
		}
	}
	return nil
}

// Str
type StrType struct {
	Token *tokens.Token
}

func (s *StrType) String() string {
	return s.Token.Literal
}
func (s *StrType) TokenLiteral() string {
	return s.Token.Literal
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

func (b *BoolType) String() string {
	return b.Token.Literal
}
func (b *BoolType) TokenLiteral() string {
	return b.Token.Literal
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

func (n *NilType) String() string {
	return n.Token.Literal
}
func (n *NilType) TokenLiteral() string {
	return n.Token.Literal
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

func (m *ListType) AssertType(node Node) error {
	return m.ElementType.AssertType(node)
}

// e.g. Vec Int
type VecType struct {
	Token       *tokens.Token
	ElementType TypeAsserter
}

func (m *VecType) AssertType(node Node) error {
	return m.ElementType.AssertType(node)
}

// deftype <AliasName> <Type>
// deftype MyInt Int
// deftype MyList (List Int)
type TypeAlias struct {
	Token *tokens.Token
	Name  Symbol
	Body  TypeAsserter
}

// typefn <name> <args> <body>
// typefn Option [T] (Enum Nil [Some T] )
// typefn Result [D E]
// .   Enum [Ok D] [Err E]
type TypeFn struct {
	Token *tokens.Token
	Name  Symbol
	Args  List
	Body  Node
}

type Variant struct {
	Token *tokens.Token
	Name  Node         // Symbol
	Value TypeAsserter // types
}

func (m *Variant) AssertType(node Node) error {
	return m.Value.AssertType(node)
}

// why?
// enums need to be present in runtime and they are actual values
// in this design the varient don't conflate with actual type/alias
// this pattern can be implemented before we implement types
// enum Json
// 	\ [:null Nil]
// 	\ [:bool Bool]
// 	\ [:int Int]
// 	\ [:float Float]
// 	\ [:string String]
// 	\ [:array (List Json)]
// 	\ [:object (List [String Json])

// match data
//
//	[:null val]
//		...
//	[:bool val]
//		...
//	[:int val]
//		...
//	[:array val]
//		...
//	[:object val]
//		...
//
// enum Option [t] [:ok t] :none
type Enum struct {
	Token    *tokens.Token
	Variants []Variant
}

// type sum (Fn [Int Int] Int)
// type identity [T] (Fn [T] T)
type FnType struct {
	Token      *tokens.Token
	Args       List
	ReturnType TypeAsserter
}
