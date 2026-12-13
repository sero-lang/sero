package ast

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sero-lang/sero/tokens"
)

type FieldType struct {
	Field Node
	Type  TypeAsserter
	Doc   string
}

// type User {:name Str :age Int}
// let user (User {:name "Alice" :age 30})
// user :name // get
// user :name "Bob" // set
type StructType struct {
	Token   *tokens.Token
	Entries map[string]*FieldType
}

func (m *StructType) String() string {
	if m.Entries == nil {
		return "Struct"
	}
	keys := make([]string, 0, len(m.Entries))
	for k := range m.Entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var fields []string
	for _, k := range keys {
		kv := m.Entries[k]
		fields = append(fields, fmt.Sprintf("%s %s", kv.Field.String(), TypeName(kv.Type)))
	}
	return fmt.Sprintf("{%s}", strings.Join(fields, " "))
}
func (m *StructType) TokenLiteral() string {
	if m.Token != nil {
		return m.Token.Literal
	}
	return "Struct"
}
func (m *StructType) GetToken() *tokens.Token {
	return m.Token
}
func (m *StructType) SetType(t TypeAsserter) {
	// no-op
}
func (m *StructType) GetType() TypeAsserter {
	return m
}
func (m *StructType) ConstructType(node Node) error {
	mp, ok := node.(*Struct)
	if !ok {
		return fmt.Errorf("expected a struct")
	}
	if m.Entries == nil {
		mp.SetType(m)
		return nil
	}
	if mp.Entries == nil {
		mp.Entries = make(map[string]*StructField)
	}
	// Validate all provided fields before mutating mp.Entries
	for fieldName, fieldValue := range mp.Entries {
		fieldType, ok := m.Entries[fieldName]
		if !ok {
			return fmt.Errorf("unknown field %s", fieldName)
		}
		if _, err := fieldType.Type.AssertType(fieldValue.Value); err != nil {
			return fmt.Errorf("field %s: %v", fieldName, err)
		}
	}
	// Fill in missing fields with zero values (Go-like default values)
	for _, kv := range m.Entries {
		fieldName := kv.Field.String()
		if _, ok := mp.Entries[fieldName]; !ok {
			mp.Entries[fieldName] = &StructField{
				Key:   kv.Field,
				Value: kv.Type.ZeroValue(),
			}
		}
	}
	mp.SetType(m)
	return nil
}

func (m *StructType) AssertType(node Node) (Node, error) {
	mp, ok := node.(*Struct)
	if !ok {
		return nil, fmt.Errorf("expected a struct")
	}
	// If Entries is nil, match any unnamed struct (generic Struct type)
	if m.Entries == nil {
		return mp, nil
	}
	if len(mp.Entries) != len(m.Entries) {
		return nil, fmt.Errorf("expected %s", m.String())
	}
	// Validate fields without mutating mp.Entries
	for fieldName, fieldType := range m.Entries {
		fieldValue, ok := mp.Entries[fieldName]
		if !ok {
			return nil, fmt.Errorf("missing field %s", fieldName)
		}
		if _, err := fieldType.Type.AssertType(fieldValue.Value); err != nil {
			return nil, fmt.Errorf("field %s: %v", fieldName, err)
		}
	}
	return mp, nil
}

func (m *StructType) ZeroValue() Node {
	// Zero value for struct is an empty struct with all fields set to their zero values
	entries := make(map[string]*StructField)
	for fieldName, fieldType := range m.Entries {
		entries[fieldName] = &StructField{
			Key:   fieldType.Field,
			Value: fieldType.Type.ZeroValue(),
		}
	}
	return &Struct{
		Token:   &tokens.Token{Type: "struct", Literal: "{}"},
		Entries: entries,
		Type:    m,
	}
}
