package ast

import "github.com/sero-lang/lm/tokens"

type MapEntry struct {
	Token *tokens.Token
	Key   Node
	Value Node
}

type Map struct {
	Token   *tokens.Token
	Entries []*MapEntry
	Type    TypeAsserter
}

func (m *Map) TokenLiteral() string {
	return "{}"
}

func (m *Map) String() string {
	out := "{"
	for i, entry := range m.Entries {
		if i > 0 {
			out += ", "
		}
		out += entry.Key.String() + ": " + entry.Value.String()
	}
	out += "}"
	return out
}

func (m *Map) GetToken() *tokens.Token {
	return m.Token
}

func (m *Map) SetType(t TypeAsserter) {
	m.Type = t
}

func (m *Map) GetType() TypeAsserter {
	return m.Type
}
