package ast

import (
	"fmt"

	"github.com/sero-lang/sero/tokens"
)

// ResolvedRefKind classifies what a statically type-checked and lowered callee
// or module export reference resolves to in Phase 2.
type ResolvedRefKind uint8

const (
	ResolvedNominalFn ResolvedRefKind = iota + 1
	ResolvedBuiltinFn
	ResolvedProtocolFn
	ResolvedModuleMember
)

// ResolvedRef is a post-Phase-2 lowered AST node replacing dot selectors
// (`1.+`, `Int.+`, `Map.from`, `u.greet`, `Printable.show`) and immutable
// module-qualified value references (`os/args`, `io/println`) with structured
// O(1) dispatch targets.
//
// Phase 1 macros never see ResolvedRef (macros only operate on pre-Phase-2 AST).
type ResolvedRef struct {
	Token *tokens.Token
	Kind  ResolvedRefKind
	Type  TypeAsserter

	ModuleName string // short display name of defining module (empty for prelude/local)
	ModuleKey  string // canonical module cache key (empty for prelude/local)
	OwnerName  string // type or protocol name ("Int", "User", "Printable"); empty for ResolvedModuleMember
	Name       string // method/member name ("+", "label", "show", "args")

	// Live / direct runtime dispatch fields populated by Phase 2:
	Host         MethodHost // live NominalDef/EnumDef when pre-existing (nil if defined in same Eval pass)
	IsAssociated bool       // true for receiver-less associated methods (Type.new, Map.empty, etc.)
	BuiltinTag   string     // e.g. "Int", "Str", "List", "Vec", "Map", "Option", "Result"
	LiveProto    *Protocol  // live runtime *Protocol when pre-existing (nil if defined in same Eval pass)
	BuiltinProto string     // "Eq", "Ord", "Hash", or "ToStr" when protocol is built-in
	ExactKey     string     // non-empty when Phase 2 resolved a unique concrete ExactImpls key
	DispatchKey  string     // non-empty when Phase 2 resolved a unique concrete ByDispatchKey key
	ModuleValue  Node       // live immutable exported runtime value for ResolvedModuleMember
}

func (r *ResolvedRef) TokenLiteral() string {
	return r.String()
}

func (r *ResolvedRef) String() string {
	if r == nil {
		return "<resolved-ref nil>"
	}
	switch r.Kind {
	case ResolvedModuleMember:
		if r.ModuleName != "" {
			return r.ModuleName + "/" + r.Name
		}
		return r.Name
	default:
		base := r.Name
		if r.OwnerName != "" {
			base = r.OwnerName + "." + r.Name
		}
		if r.ModuleName != "" {
			return r.ModuleName + "/" + base
		}
		return base
	}
}

func (r *ResolvedRef) GetToken() *tokens.Token {
	return r.Token
}

func (r *ResolvedRef) SetType(t TypeAsserter) {
	r.Type = t
}

func (r *ResolvedRef) GetType() TypeAsserter {
	return r.Type
}

// PartialExpr is a post-Phase-2 lowered AST node representing a value-position
// partial application such as `def f (get_num).+` or `def g xs.count`.
// At runtime, Phase 3 evaluates Receiver once eagerly and returns a *PartialFn
// bound to Ref.
type PartialExpr struct {
	Token    *tokens.Token
	Ref      *ResolvedRef
	Receiver Node
	Type     TypeAsserter // stripped *FnType of the resulting PartialFn
}

func (p *PartialExpr) TokenLiteral() string {
	return p.String()
}

func (p *PartialExpr) String() string {
	if p == nil {
		return "<partial-expr nil>"
	}
	return fmt.Sprintf("(. %s %s)", p.Receiver.String(), p.Ref.String())
}

func (p *PartialExpr) GetToken() *tokens.Token {
	return p.Token
}

func (p *PartialExpr) SetType(t TypeAsserter) {
	p.Type = t
}

func (p *PartialExpr) GetType() TypeAsserter {
	return p.Type
}

// RemapResolvedProtocols walks a lowered AST and replaces staged protocol clone
// pointers on *ResolvedRef nodes with their live originals after REPL commit.
func RemapResolvedProtocols(node Node, remap map[*Protocol]*Protocol) {
	if node == nil || len(remap) == 0 {
		return
	}
	seen := make(map[Node]bool)
	remapResolvedProtocolsRec(node, remap, seen)
}

func remapResolvedProtocolsRec(node Node, remap map[*Protocol]*Protocol, seen map[Node]bool) {
	if node == nil || seen[node] {
		return
	}
	seen[node] = true

	switch n := node.(type) {
	case *ResolvedRef:
		if n.LiveProto != nil {
			if orig, ok := remap[n.LiveProto]; ok {
				n.LiveProto = orig
			}
		}
	case *PartialExpr:
		remapResolvedProtocolsRec(n.Ref, remap, seen)
		remapResolvedProtocolsRec(n.Receiver, remap, seen)
	case *DictExpr:
		if n.LiveProto != nil {
			if orig, ok := remap[n.LiveProto]; ok {
				n.LiveProto = orig
			}
		}
		for _, sub := range n.SubDicts {
			remapResolvedProtocolsRec(sub, remap, seen)
		}
		for _, sup := range n.SuperDicts {
			remapResolvedProtocolsRec(sup, remap, seen)
		}
	case *DictMethodExpr:
		remapResolvedProtocolsRec(n.Dict, remap, seen)
	case *BoundArgsExpr:
		remapResolvedProtocolsRec(n.Callee, remap, seen)
		for _, arg := range n.PrefixArgs {
			remapResolvedProtocolsRec(arg, remap, seen)
		}
	case *List:
		for _, el := range n.Value {
			remapResolvedProtocolsRec(el, remap, seen)
		}
	case *Vector:
		for _, el := range n.Value {
			remapResolvedProtocolsRec(el, remap, seen)
		}
	case *Struct:
		for _, kv := range n.Entries {
			if kv != nil {
				remapResolvedProtocolsRec(kv.Value, remap, seen)
			}
		}
	}
}
