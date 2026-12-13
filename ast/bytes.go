package ast

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/sero-lang/sero/tokens"
)

const hexDigits = "0123456789abcdef"

// Bytes is an immutable byte-sequence runtime value backed by a Go []byte.
// Slicing shares the underlying immutable backing array in O(1) time.
type Bytes struct {
	Token *tokens.Token
	Value []byte
	Type  TypeAsserter
}

// NewBytes returns an immutable Bytes value containing a private copy of data.
func NewBytes(data []byte) *Bytes {
	var cp []byte
	if len(data) > 0 {
		cp = make([]byte, len(data))
		copy(cp, data)
	}
	return &Bytes{
		Token: &tokens.Token{Type: "builtin", Literal: "Bytes"},
		Value: cp,
		Type:  ABytesType,
	}
}

// NewBytesOwned wraps an already-isolated immutable []byte without copying.
// Callers must never mutate data after passing it to NewBytesOwned.
func NewBytesOwned(data []byte) *Bytes {
	return &Bytes{
		Token: &tokens.Token{Type: "builtin", Literal: "Bytes"},
		Value: data,
		Type:  ABytesType,
	}
}

func (b *Bytes) TokenLiteral() string {
	if b.Token != nil && b.Token.Literal != "" {
		return b.Token.Literal
	}
	return "Bytes"
}

func (b *Bytes) String() string {
	if len(b.Value) == 0 {
		return "Bytes[]"
	}
	var sb strings.Builder
	sb.Grow(7 + len(b.Value)*3 - 1)
	sb.WriteString("Bytes[")
	for i, c := range b.Value {
		if i > 0 {
			sb.WriteByte(' ')
		}
		sb.WriteByte(hexDigits[c>>4])
		sb.WriteByte(hexDigits[c&0x0f])
	}
	sb.WriteByte(']')
	return sb.String()
}

func (b *Bytes) GetToken() *tokens.Token {
	return b.Token
}

func (b *Bytes) SetType(t TypeAsserter) {
	b.Type = t
}

func (b *Bytes) GetType() TypeAsserter {
	if b.Type != nil {
		return b.Type
	}
	return ABytesType
}

// BytesType is the built-in primitive type `Bytes`.
type BytesType struct {
	Token *tokens.Token
}

func (bt *BytesType) String() string {
	if bt.Token != nil && bt.Token.Literal != "" {
		return bt.Token.Literal
	}
	return "Bytes"
}

func (bt *BytesType) TokenLiteral() string {
	return bt.String()
}

func (bt *BytesType) GetToken() *tokens.Token {
	return bt.Token
}

func (bt *BytesType) SetType(t TypeAsserter) {
	// no-op
}

func (bt *BytesType) GetType() TypeAsserter {
	return bt
}

func (bt *BytesType) ConstructType(node Node) error {
	val, err := bt.AssertType(node)
	if err != nil {
		return err
	}
	val.SetType(bt)
	return nil
}

func (bt *BytesType) AssertType(node Node) (Node, error) {
	_, ok := node.(*Bytes)
	if !ok {
		return nil, fmt.Errorf("expected Bytes, got %s", DescribeValueType(node))
	}
	return node, nil
}

func (bt *BytesType) ZeroValue() Node {
	return NewBytesOwned(nil)
}

// Built-in prelude UTF-8 decoding error type:
//
//	struct Utf8Error {
//	    :offset Int
//	}
//
// Registered in NewEnvironment() and typechecker.NewTypeEnv() so Bytes.to_utf8
// returns `(Result Str Utf8Error)` without extra imports.
var Utf8ErrorDef *NominalDef

func init() {
	tok := &tokens.Token{Type: "builtin", Literal: "Utf8Error"}
	offsetKey := &Keyword{
		Token: &tokens.Token{Type: tokens.KEYWORD, Literal: ":offset"},
		Value: ":offset",
		Type:  AKeywordType,
	}
	body := &StructType{
		Token: &tokens.Token{Type: tokens.STRUCT, Literal: "{}"},
		Entries: map[string]*FieldType{
			":offset": {Field: offsetKey, Type: AIntType},
		},
	}
	Utf8ErrorDef = &NominalDef{
		Token:     tok,
		Name:      &Symbol{Token: tok, Value: "Utf8Error", Type: ASymbolType},
		Doc:       "Error returned by Bytes.to_utf8 when input contains invalid UTF-8 bytes.",
		PackageID: "core",
		IsStruct:  true,
		Body:      body,
	}
	Utf8ErrorDef.ZeroType = &NominalType{
		Token: tok,
		Def:   Utf8ErrorDef,
	}
}

// Utf8ErrorType returns the canonical static NominalType `Utf8Error`.
func Utf8ErrorType() *NominalType {
	return Utf8ErrorDef.ZeroType
}

// NewUtf8Error constructs a runtime `Utf8Error` value carrying the byte offset
// of the first invalid UTF-8 sequence.
func NewUtf8Error(offset int) *NominalValue {
	offsetKey := &Keyword{
		Token: &tokens.Token{Type: tokens.KEYWORD, Literal: ":offset"},
		Value: ":offset",
		Type:  AKeywordType,
	}
	st := &Struct{
		Token: &tokens.Token{Type: tokens.STRUCT, Literal: "{}"},
		Entries: map[string]*StructField{
			":offset": {
				Key: offsetKey,
				Value: &Number{
					Token: &tokens.Token{Type: tokens.INT, Literal: strconv.Itoa(offset)},
					Value: int64(offset),
					Type:  AIntType,
				},
			},
		},
		Type: Utf8ErrorDef.Body,
	}
	return &NominalValue{
		Token: Utf8ErrorDef.Token,
		Def:   Utf8ErrorDef,
		Value: st,
		Type:  Utf8ErrorDef.ZeroType,
	}
}
