package ast

import "github.com/sero-lang/lm/tokens"

type StructField struct {
	Key   Node
	Value Node
}

type Struct struct {
	Token   *tokens.Token
	Entries map[string]*StructField
	Type    TypeAsserter
}

func (m *Struct) TokenLiteral() string {
	return "{}"
}

func (m *Struct) String() string {
	out := "{"
	for _, entry := range m.Entries {
		out += entry.Key.String() + ": " + entry.Value.String()
	}
	out += "}"
	return out
}

func (m *Struct) GetToken() *tokens.Token {
	return m.Token
}

func (m *Struct) SetType(t TypeAsserter) {
	m.Type = t
}

func (m *Struct) GetType() TypeAsserter {
	return m.Type
}
