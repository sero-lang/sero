package ast

import (
	"sort"
	"strings"

	"github.com/sero-lang/sero/tokens"
)

// MapEntry stores one key-value pair together with its cached Hash value inside an immutable Map.
type MapEntry struct {
	Key   Node
	Value Node
	Hash  int64
}

// Map is the runtime value node for Sero's built-in immutable hash-backed `(Map k v)` container.
// Mutations (`assoc`, `dissoc`, `merge`) always return a new *Map with copied bucket slices so
// existing Map values remain 100% immutable and race-free across goroutines.
type Map struct {
	Token   *tokens.Token
	Buckets map[int64][]MapEntry
	Size    int
	Type    TypeAsserter
}

// NewEmptyMap returns a fresh immutable empty Map value.
func NewEmptyMap(t TypeAsserter) *Map {
	if t == nil {
		t = AMapType
	}
	return &Map{
		Token: &tokens.Token{Type: "map", Literal: "Map{}"},
		Size:  0,
		Type:  t,
	}
}

func (m *Map) TokenLiteral() string {
	return "Map{}"
}

func (m *Map) String() string {
	if m == nil || m.Size == 0 {
		return "Map{}"
	}
	parts := make([]string, 0, m.Size)
	for _, bucket := range m.Buckets {
		for _, entry := range bucket {
			parts = append(parts, entry.Key.String()+" "+entry.Value.String())
		}
	}
	sort.Strings(parts)
	return "Map{" + strings.Join(parts, " ") + "}"
}

func (m *Map) GetToken() *tokens.Token {
	return m.Token
}

func (m *Map) SetType(t TypeAsserter) {
	m.Type = t
}

func (m *Map) GetType() TypeAsserter {
	if m.Type != nil {
		return m.Type
	}
	return AMapType
}
