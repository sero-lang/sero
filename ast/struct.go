package ast

import (
	"sort"
	"strings"

	"github.com/sero-lang/sero/tokens"
)

type StructField struct {
	Key      Node
	Value    Node
	Doc      string
	DocToken *tokens.Token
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
	keys := make([]string, 0, len(m.Entries))
	for k := range m.Entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		entry := m.Entries[k]
		parts = append(parts, entry.Key.String()+" "+entry.Value.String())
	}
	return "{" + strings.Join(parts, " ") + "}"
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
