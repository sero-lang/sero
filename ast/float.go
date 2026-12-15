package ast

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/sero-lang/sero/tokens"
)

// FormatFloat formats a 64-bit IEEE 754 float canonically for display and ToStr,
// ensuring finite whole numbers include a trailing ".0" so floats remain visually
// distinct from Ints (e.g. 0.0 -> "0.0", -0.0 -> "-0.0", 3.14 -> "3.14", NaN -> "NaN").
func FormatFloat(v float64) string {
	if math.IsNaN(v) {
		return "NaN"
	}
	if math.IsInf(v, 1) {
		return "+Inf"
	}
	if math.IsInf(v, -1) {
		return "-Inf"
	}
	if v == 0 && math.Signbit(v) {
		return "-0.0"
	}
	s := strconv.FormatFloat(v, 'g', -1, 64)
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return s
}

// Float is the AST literal and runtime value node for IEEE 754 64-bit floating-point numbers.
type Float struct {
	Token *tokens.Token
	Value float64
	Type  TypeAsserter
}

func (f *Float) TokenLiteral() string {
	return FormatFloat(f.Value)
}

func (f *Float) String() string {
	return FormatFloat(f.Value)
}

func (f *Float) GetToken() *tokens.Token {
	return f.Token
}

func (f *Float) SetType(t TypeAsserter) {
	f.Type = t
}

func (f *Float) GetType() TypeAsserter {
	return f.Type
}

// FloatType is the built-in `Float` TypeAsserter.
type FloatType struct {
	Token *tokens.Token
}

func (f *FloatType) String() string {
	if f.Token != nil && f.Token.Literal != "" {
		return f.Token.Literal
	}
	return "Float"
}

func (f *FloatType) TokenLiteral() string {
	return f.String()
}

func (f *FloatType) GetToken() *tokens.Token {
	return f.Token
}

func (f *FloatType) SetType(t TypeAsserter) {
	// no-op
}

func (f *FloatType) GetType() TypeAsserter {
	return f
}

func (f *FloatType) ConstructType(node Node) error {
	val, err := f.AssertType(node)
	if err != nil {
		return err
	}
	val.SetType(f)
	return nil
}

func (f *FloatType) AssertType(node Node) (Node, error) {
	fl, ok := node.(*Float)
	if !ok {
		return nil, fmt.Errorf("expected float, got %T", node)
	}
	return fl, nil
}

func (f *FloatType) ZeroValue() Node {
	return &Float{Value: 0, Token: &tokens.Token{Type: tokens.FLOAT, Literal: "0.0"}, Type: AFloatType}
}
