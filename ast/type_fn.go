package ast

import (
	"fmt"
	"strings"

	"github.com/sero-lang/lm/tokens"
)

// Fn [Int Int] Int
type FnType struct {
	Token       *tokens.Token
	TypeParams  []string
	Constraints []*TypeConstraint
	Args        []TypeAsserter
	ReturnType  TypeAsserter
}

// IsGeneric reports whether this function type introduces quantified type variables.
func (d *FnType) IsGeneric() bool {
	return len(d.TypeParams) > 0
}

func (d *FnType) String() string {
	var args []string
	for _, arg := range d.Args {
		args = append(args, TypeName(arg))
	}
	if len(d.Constraints) > 0 {
		return fmt.Sprintf("(Fn [%s] %s where %s)", strings.Join(args, " "), TypeName(d.ReturnType), FormatConstraints(d.Constraints))
	}
	return fmt.Sprintf("(Fn [%s] %s)", strings.Join(args, " "), TypeName(d.ReturnType))
}

func (d *FnType) TokenLiteral() string {
	if d.Token != nil {
		return d.Token.Literal
	}
	return "Fn"
}
func (d *FnType) GetToken() *tokens.Token {
	return d.Token
}
func (d *FnType) SetType(t TypeAsserter) {
	// no-op
}
func (d *FnType) ConstructType(node Node) error {
	// no-op
	return nil
}
func (d *FnType) GetType() TypeAsserter {
	return d
}

// AssertType validates that node is a callable value (*Fn, *BuiltIn, or *ProtocolFn)
// whose signature is compatible with this FnType.
func (d *FnType) AssertType(node Node) (Node, error) {
	switch c := node.(type) {
	case *Fn:
		if fnT, ok := c.Type.(*FnType); ok && IsAssignableTo(fnT, d) {
			return c, nil
		}
		return nil, fmt.Errorf("expected %s, got %s", d.String(), TypeName(c.Type))
	case *BuiltIn:
		if fnT, ok := c.Type.(*FnType); ok && IsAssignableTo(fnT, d) {
			return c, nil
		}
		return nil, fmt.Errorf("expected %s, got %s", d.String(), TypeName(c.Type))
	case *ProtocolFn:
		if IsAssignableTo(&ProtocolMethodType{Fn: c}, d) {
			return c, nil
		}
		return nil, fmt.Errorf("expected %s, got protocol method %s", d.String(), c.Name)
	case *BoundMethod:
		if c.Type != nil && IsAssignableTo(c.Type, d) {
			return c, nil
		}
		return nil, fmt.Errorf("expected %s, got %s", d.String(), TypeName(c.Type))
	case *EnumConstructor:
		if c.Type != nil && IsAssignableTo(c.Type, d) {
			return c, nil
		}
		return nil, fmt.Errorf("expected %s, got %s", d.String(), TypeName(c.Type))
	default:
		return nil, fmt.Errorf("expected %s, got %T", d.String(), node)
	}
}

func (d *FnType) ZeroValue() Node {
	return UnitValue()
}

// verdict type
// type concat (Fn [..Str] Str)
// type + (Fn [Int ..Int] Int)
type VariadicType struct {
	Token       *tokens.Token
	ElementType TypeAsserter
}

func (i *VariadicType) String() string {
	return fmt.Sprintf("..%s", TypeName(i.ElementType))
}
func (i *VariadicType) TokenLiteral() string {
	if i.Token != nil {
		return i.Token.Literal
	}
	return ".."
}

func (i *VariadicType) GetToken() *tokens.Token {
	return i.Token
}

func (i *VariadicType) SetType(t TypeAsserter) {
	// no-op
}
func (i *VariadicType) GetType() TypeAsserter {
	return i
}

func (i *VariadicType) ConstructType(node Node) error {
	return nil
}

func (i *VariadicType) AssertType(node Node) (Node, error) {
	args, ok := node.(*List)
	if !ok {
		return nil, fmt.Errorf("expected list but got %T", node)
	}
	if i.ElementType == nil || i.ElementType == AAnyType {
		return args, nil
	}
	for _, arg := range args.Value {
		_, err := i.ElementType.AssertType(arg)
		if err != nil {
			return nil, err
		}
	}
	return args, nil
}

func (i *VariadicType) ZeroValue() Node {
	// Zero value for variadic is an empty list
	return &List{Token: tokens.Token{Type: "list", Literal: "()"}, Value: []Node{}, Type: AListType}
}
