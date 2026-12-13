package ast

import (
	"fmt"

	"github.com/sero-lang/sero/tokens"
)

// ProtocolFnType represents the static type of a first-class protocol function
// reference (e.g. `let f Printable.show` or passing `ToStr.to_str` to a higher-order function).
type ProtocolFnType struct {
	Fn *ProtocolFn
}

func (p *ProtocolFnType) String() string {
	return fmt.Sprintf("(ProtocolFn %s.%s)", p.Fn.Protocol.Name.Value, p.Fn.Name)
}
func (p *ProtocolFnType) TokenLiteral() string    { return p.Fn.Name }
func (p *ProtocolFnType) GetToken() *tokens.Token { return p.Fn.Token }
func (p *ProtocolFnType) SetType(t TypeAsserter)  {}
func (p *ProtocolFnType) GetType() TypeAsserter   { return p }
func (p *ProtocolFnType) ConstructType(n Node) error {
	return fmt.Errorf("cannot construct protocol function type")
}
func (p *ProtocolFnType) ZeroValue() Node {
	return NilValue()
}
func (p *ProtocolFnType) AssertType(n Node) (Node, error) {
	if pf, ok := n.(*ProtocolFn); ok && pf.Name == p.Fn.Name && pf.Protocol.Name.Value == p.Fn.Protocol.Name.Value {
		return pf, nil
	}
	return nil, fmt.Errorf("expected protocol function %s, got %T", p.Fn.Name, n)
}

// FindDispatchIndices inspects a protocol function's raw argument type vector and returns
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
