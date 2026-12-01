package ast

import (
	"fmt"

	"github.com/sero-lang/lm/tokens"
)

// ProtocolMethodType represents the static type of a first-class protocol method
// reference (e.g. `let f show` or passing `show` to a higher-order function).
type ProtocolMethodType struct {
	Fn *ProtocolFn
}

func (p *ProtocolMethodType) String() string {
	return fmt.Sprintf("(ProtocolMethod %s.%s)", p.Fn.Protocol.Name.Value, p.Fn.Name)
}
func (p *ProtocolMethodType) TokenLiteral() string    { return p.Fn.Name }
func (p *ProtocolMethodType) GetToken() *tokens.Token { return p.Fn.Token }
func (p *ProtocolMethodType) SetType(t TypeAsserter)  {}
func (p *ProtocolMethodType) GetType() TypeAsserter   { return p }
func (p *ProtocolMethodType) ConstructType(n Node) error {
	return fmt.Errorf("cannot construct protocol method type")
}
func (p *ProtocolMethodType) ZeroValue() Node {
	return &Nil{Token: &tokens.Token{Type: tokens.NIL, Literal: tokens.NIL}, Type: ANilType}
}
func (p *ProtocolMethodType) AssertType(n Node) (Node, error) {
	if pf, ok := n.(*ProtocolFn); ok && pf.Name == p.Fn.Name && pf.Protocol.Name.Value == p.Fn.Protocol.Name.Value {
		return pf, nil
	}
	return nil, fmt.Errorf("expected protocol method %s, got %T", p.Fn.Name, n)
}

// FindDispatchIndices inspects a protocol method's raw argument type vector and returns
// the argument positions that reference any symbol in typeParamSet, along with arity info.
func FindDispatchIndices(rawArgs *Vector, typeParamSet map[string]bool) (dispatchIndices []int, minArity int, isVariadic bool, err error) {
	argIdx := 0
	for i := 0; i < len(rawArgs.Value); i++ {
		elem := rawArgs.Value[i]
		if _, isSpread := elem.(*Spread); isSpread {
			if i+1 >= len(rawArgs.Value) {
				return nil, 0, false, fmt.Errorf("expected a type after '..'")
			}
			if i+2 != len(rawArgs.Value) {
				return nil, 0, false, fmt.Errorf("variadic type '..' must be the last argument type")
			}
			if nodeReferencesTypeParam(rawArgs.Value[i+1], typeParamSet) {
				return nil, 0, false, fmt.Errorf("protocol dispatch type parameter cannot appear in variadic '..' position")
			}
			isVariadic = true
			break
		}
		if nodeReferencesTypeParam(elem, typeParamSet) {
			dispatchIndices = append(dispatchIndices, argIdx)
		}
		minArity++
		argIdx++
	}
	return dispatchIndices, minArity, isVariadic, nil
}

func nodeReferencesTypeParam(node Node, typeParamSet map[string]bool) bool {
	if node == nil {
		return false
	}
	switch n := node.(type) {
	case *Symbol:
		return typeParamSet[n.Value]
	case *List:
		for _, elem := range n.Value {
			if nodeReferencesTypeParam(elem, typeParamSet) {
				return true
			}
		}
	case *Vector:
		for _, elem := range n.Value {
			if nodeReferencesTypeParam(elem, typeParamSet) {
				return true
			}
		}
	case *Struct:
		for _, kv := range n.Entries {
			if nodeReferencesTypeParam(kv.Value, typeParamSet) {
				return true
			}
		}
	}
	return false
}
