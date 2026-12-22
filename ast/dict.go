package ast

import (
	"fmt"

	"github.com/sero-lang/sero/tokens"
)

// DictParamPrefix is the synthetic parameter prefix used by Phase 2 lowering
// when prepending hidden protocol witness dictionary parameters to generic
// `defn`s and blanket `impl` methods whose `where` constraints need dictionaries.
const DictParamPrefix = "$__dict_"

// DictParamName returns the synthetic parameter name for the idx-th witness dictionary.
func DictParamName(idx int) string {
	return fmt.Sprintf("%s%d", DictParamPrefix, idx)
}

// FilterDictConstraints returns the subset of constraints whose protocol requires
// runtime witness dictionary passing (preserving original declaration order).
func FilterDictConstraints(constraints []*TypeConstraint) []*TypeConstraint {
	if len(constraints) == 0 {
		return nil
	}
	var out []*TypeConstraint
	for _, cs := range constraints {
		if cs != nil && cs.Protocol != nil && cs.Protocol.NeedsDict() {
			out = append(out, cs)
		}
	}
	return out
}

// CountDictConstraints returns how many witness dictionary parameters are required
// for constraints.
func CountDictConstraints(constraints []*TypeConstraint) int {
	n := 0
	for _, cs := range constraints {
		if cs != nil && cs.Protocol != nil && cs.Protocol.NeedsDict() {
			n++
		}
	}
	return n
}

// ProtocolDictKey returns the canonical lookup key for a protocol inside
// ProtocolDict.SuperDicts and DictExpr.SuperDicts.
func ProtocolDictKey(p *Protocol) string {
	return protocolBaseKey(p)
}

// ProtocolDict is a runtime witness table carrying resolved method callables
// (and any super-protocol witness tables) for one concrete or instantiated
// protocol implementation.
type ProtocolDict struct {
	Token      *tokens.Token
	Protocol   *Protocol
	Methods    map[string]Node          // method name -> callable Node (*Fn, *BoundArgsFn, *BuiltIn)
	SuperDicts map[string]*ProtocolDict // ProtocolDictKey(superProto) -> *ProtocolDict
}

func (d *ProtocolDict) TokenLiteral() string {
	if d != nil && d.Protocol != nil {
		return d.Protocol.Name.Value
	}
	return "dict"
}

func (d *ProtocolDict) String() string {
	if d == nil || d.Protocol == nil {
		return "<dict>"
	}
	return fmt.Sprintf("<dict %s>", d.Protocol.Name.Value)
}

func (d *ProtocolDict) GetToken() *tokens.Token { return d.Token }
func (d *ProtocolDict) SetType(TypeAsserter)    {}
func (d *ProtocolDict) GetType() TypeAsserter   { return nil }

// BoundArgsFn is a runtime callable that prepends PrefixArgs to any call arguments
// before invoking Callee (used for blanket impl methods bound to witness dictionaries
// and higher-order uses of dict-requiring functions).
type BoundArgsFn struct {
	Token      *tokens.Token
	Callee     Node
	PrefixArgs []Node
	Type       TypeAsserter
}

func (b *BoundArgsFn) TokenLiteral() string {
	if b.Callee != nil {
		return b.Callee.TokenLiteral()
	}
	return "bound-fn"
}

func (b *BoundArgsFn) String() string {
	if b == nil || b.Callee == nil {
		return "<bound-fn>"
	}
	return fmt.Sprintf("<bound %s>", b.Callee.String())
}

func (b *BoundArgsFn) GetToken() *tokens.Token { return b.Token }
func (b *BoundArgsFn) SetType(t TypeAsserter)  { b.Type = t }
func (b *BoundArgsFn) GetType() TypeAsserter   { return b.Type }

// DictExpr is a post-Phase-2 lowered AST node that evaluates at runtime to a
// *ProtocolDict, either by reading an active `$__dict_i` parameter (optionally
// traversing SuperPath for super-constraints) or by assembling a dictionary from
// a resolved protocol impl and its recursive SubDicts.
type DictExpr struct {
	Token *tokens.Token

	// Variable reference mode (when VarName != ""):
	VarName   string
	SuperPath []string // sequence of ProtocolDictKey(superProto) hops

	// Concrete / blanket impl construction mode (when VarName == ""):
	LiveProto    *Protocol
	OwnerName    string
	ModuleKey    string
	BuiltinProto string
	ExactKey     string
	DispatchKey  string
	SubDicts     []*DictExpr
	SuperDicts   map[string]*DictExpr
}

func (d *DictExpr) TokenLiteral() string { return d.String() }
func (d *DictExpr) String() string {
	if d == nil {
		return "<dict-expr nil>"
	}
	if d.VarName != "" {
		return d.VarName
	}
	return fmt.Sprintf("<dict-expr %s[%s]>", d.OwnerName, d.DispatchKey)
}
func (d *DictExpr) GetToken() *tokens.Token { return d.Token }
func (d *DictExpr) SetType(TypeAsserter)    {}
func (d *DictExpr) GetType() TypeAsserter   { return nil }

// DictMethodExpr is a post-Phase-2 lowered AST node that extracts Method from
// the *ProtocolDict produced by Dict, evaluating to a callable taking user args.
type DictMethodExpr struct {
	Token  *tokens.Token
	Dict   *DictExpr
	Method string
	Type   TypeAsserter
}

func (d *DictMethodExpr) TokenLiteral() string { return d.Method }
func (d *DictMethodExpr) String() string {
	if d == nil {
		return "<dict-method nil>"
	}
	return fmt.Sprintf("(%s.%s)", d.Dict.String(), d.Method)
}
func (d *DictMethodExpr) GetToken() *tokens.Token { return d.Token }
func (d *DictMethodExpr) SetType(t TypeAsserter)  { d.Type = t }
func (d *DictMethodExpr) GetType() TypeAsserter   { return d.Type }

// BoundArgsExpr is a post-Phase-2 lowered AST node that evaluates Callee and
// PrefixArgs at runtime and returns a *BoundArgsFn.
type BoundArgsExpr struct {
	Token      *tokens.Token
	Callee     Node
	PrefixArgs []Node
	Type       TypeAsserter
}

func (b *BoundArgsExpr) TokenLiteral() string { return b.String() }
func (b *BoundArgsExpr) String() string {
	if b == nil || b.Callee == nil {
		return "<bound-expr nil>"
	}
	return fmt.Sprintf("<bind %s>", b.Callee.String())
}
func (b *BoundArgsExpr) GetToken() *tokens.Token { return b.Token }
func (b *BoundArgsExpr) SetType(t TypeAsserter)  { b.Type = t }
func (b *BoundArgsExpr) GetType() TypeAsserter   { return b.Type }
