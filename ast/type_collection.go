package ast

import (
	"fmt"
	"strings"

	"github.com/sero-lang/lm/tokens"
)

// e.g. List Int
type ListType struct {
	Token       *tokens.Token
	ElementType TypeAsserter
}

func (i *ListType) String() string {
	if i.ElementType == nil || i.ElementType == ExpType {
		return "List"
	}
	return fmt.Sprintf("(List %s)", TypeName(i.ElementType))
}
func (i *ListType) TokenLiteral() string {
	return i.String()
}
func (i *ListType) GetToken() *tokens.Token {
	return i.Token
}

func (i *ListType) SetType(t TypeAsserter) {
	// no-op
}
func (i *ListType) GetType() TypeAsserter {
	return i
}
func (i *ListType) ConstructType(node Node) error {
	val, err := i.AssertType(node)
	if err != nil {
		return err
	}
	val.SetType(i)
	return nil
}

func (m *ListType) AssertType(node Node) (Node, error) {
	args, ok := node.(*List)
	if !ok {
		return nil, fmt.Errorf("expected list")
	}
	if m.ElementType == nil || m.ElementType == AAnyType {
		return args, nil
	}
	for _, elem := range args.Value {
		_, err := m.ElementType.AssertType(elem)
		if err != nil {
			return nil, err
		}
	}
	return args, nil
}

func (m *ListType) ZeroValue() Node {
	return &List{Token: tokens.Token{Type: "list", Literal: "()"}, Value: []Node{}, Type: m}
}

// e.g. Vec Int
type VecType struct {
	Token       *tokens.Token
	ElementType TypeAsserter
}

func (v *VecType) String() string {
	if v.ElementType == nil || v.ElementType == ExpType {
		return "Vec"
	}
	return fmt.Sprintf("(Vec %s)", TypeName(v.ElementType))
}
func (v *VecType) TokenLiteral() string {
	return v.String()
}
func (v *VecType) GetToken() *tokens.Token {
	return v.Token
}
func (v *VecType) SetType(t TypeAsserter) {
	// no-op
}
func (v *VecType) GetType() TypeAsserter {
	return v
}
func (v *VecType) ConstructType(node Node) error {
	val, err := v.AssertType(node)
	if err != nil {
		return err
	}
	val.SetType(v)
	return nil
}
func (v *VecType) AssertType(node Node) (Node, error) {
	vecArgs, ok := node.(*Vector)
	if !ok {
		return nil, fmt.Errorf("expected vector")
	}
	if v.ElementType == nil || v.ElementType == AAnyType {
		return vecArgs, nil
	}
	for _, elem := range vecArgs.Value {
		_, err := v.ElementType.AssertType(elem)
		if err != nil {
			return nil, err
		}
	}
	return vecArgs, nil
}

func (v *VecType) ZeroValue() Node {
	return &Vector{Token: &tokens.Token{Type: "vector", Literal: "[]"}, Value: []Node{}, Type: v}
}

// e.g. type tuple [Int Str]
type VecLiteralType struct {
	Token       *tokens.Token
	ElementType []TypeAsserter
}

func (v *VecLiteralType) String() string {
	var elements []string
	for _, elem := range v.ElementType {
		elements = append(elements, TypeName(elem))
	}
	return fmt.Sprintf("[%s]", strings.Join(elements, " "))
}

func (v *VecLiteralType) TokenLiteral() string {
	return v.String()
}
func (v *VecLiteralType) GetToken() *tokens.Token {
	return v.Token
}
func (v *VecLiteralType) SetType(t TypeAsserter) {
	// no-op
}
func (v *VecLiteralType) GetType() TypeAsserter {
	return v
}
func (v *VecLiteralType) ConstructType(node Node) error {
	val, err := v.AssertType(node)
	if err != nil {
		return err
	}
	val.SetType(v)
	return nil
}
func (v *VecLiteralType) AssertType(node Node) (Node, error) {
	vec, ok := node.(*Vector)
	if !ok {
		return nil, fmt.Errorf("expected vector")
	}
	if len(vec.Value) != len(v.ElementType) {
		return nil, fmt.Errorf("expected vector of length %d, got %d", len(v.ElementType), len(vec.Value))
	}
	for index, elem := range vec.Value {
		_, err := v.ElementType[index].AssertType(elem)
		if err != nil {
			return nil, err
		}
	}
	return vec, nil
}

func (v *VecLiteralType) ZeroValue() Node {
	// Zero value is a vector with zero values for each element type
	elements := make([]Node, len(v.ElementType))
	for i, elemType := range v.ElementType {
		elements[i] = elemType.ZeroValue()
	}
	return &Vector{Token: &tokens.Token{Type: "vector", Literal: "[]"}, Value: elements, Type: v}
}

// e.g. Map Str Int
type MapType struct {
	Token     *tokens.Token
	KeyType   TypeAsserter
	ValueType TypeAsserter
}

func (m *MapType) String() string {
	keyNode, _ := m.KeyType.(Node)
	valNode, _ := m.ValueType.(Node)
	return fmt.Sprintf("(Map %s %s)", keyNode.String(), valNode.String())
}
func (m *MapType) TokenLiteral() string {
	return m.Token.Literal
}
func (m *MapType) GetToken() *tokens.Token {
	return m.Token
}
func (m *MapType) SetType(t TypeAsserter) {
	// no-op
}
func (m *MapType) GetType() TypeAsserter {
	return m
}
func (m *MapType) ConstructType(node Node) error {
	val, err := m.AssertType(node)
	if err != nil {
		return err
	}
	val.SetType(m)
	return nil
}
func (m *MapType) AssertType(node Node) (Node, error) {
	mp, ok := node.(*Struct)
	if !ok {
		return nil, fmt.Errorf("expected map/struct, got %T", node)
	}
	for _, kv := range mp.Entries {
		_, err := m.KeyType.AssertType(kv.Key)
		if err != nil {
			return nil, fmt.Errorf("key type mismatch: %v", err)
		}
		_, err = m.ValueType.AssertType(kv.Value)
		if err != nil {
			return nil, fmt.Errorf("value type mismatch: %v", err)
		}
	}
	return mp, nil
}

func (m *MapType) ZeroValue() Node {
	// Zero value for a map is an empty struct/map
	return &Struct{
		Token:   &tokens.Token{Type: "struct", Literal: "{}"},
		Entries: make(map[string]*StructField),
		Type:    m,
	}
}
