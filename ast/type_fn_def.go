package ast

import (
	"fmt"

	"github.com/sero-lang/sero/tokens"
)

// TypeFn holds a type function attached directly to a NominalDef or EnumDef
// via an `impl Type` or `impl (Type t...)` block (without a protocol), or a
// built-in type function on a core type (such as `Vec`, `Str`, `Int`, `Map`).
type TypeFn struct {
	Token        *tokens.Token
	NameToken    *tokens.Token
	Name         string
	Doc          string
	TypeParams   []string // nominal type parameters from the enclosing `impl (Box t)` head
	IsAssociated bool     // true for receiver-less associated functions callable only via `Type.fn`
	Fn           *Fn
	BuiltIn      *BuiltIn
	Sig          *FnType // unbound signature (with target value at Args[0] when !IsAssociated)
}

// PartialFn is a first-class runtime callable representing a value-bound
// partial application of a type function or protocol function, e.g.
// `let f u.greet` (`(Fn [Str] Str)`), `let n xs.count` (`(Fn [] Int)`),
// `filter 1.= xs` (`(Fn [Int] Bool)`), or `let push [1 2].conj` (`(Fn [Int] (Vec Int))`).
// Its static and runtime type is *FnType (the function signature with arg 0 stripped).
type PartialFn struct {
	Token       *tokens.Token
	Name        string
	Receiver    Node
	Fn          *Fn         // non-nil for user type functions or directly resolved functions
	BuiltIn     *BuiltIn    // non-nil for built-in type functions dispatched with Receiver at arg 0
	ProtocolFn  *ProtocolFn // non-nil for protocol functions dispatched with Receiver at arg 0
	ExactKey    string      // optional Phase 2 cached ExactImpls key for ProtocolFn
	DispatchKey string      // optional Phase 2 cached ByDispatchKey key for ProtocolFn
	Type        *FnType
}

func (p *PartialFn) TokenLiteral() string {
	return p.Name
}

func (p *PartialFn) String() string {
	return fmt.Sprintf("fn %s", p.Name)
}

func (p *PartialFn) GetToken() *tokens.Token {
	return p.Token
}

func (p *PartialFn) SetType(t TypeAsserter) {
	if ft, ok := t.(*FnType); ok {
		p.Type = ft
	}
}

func (p *PartialFn) GetType() TypeAsserter {
	return p.Type
}

// StripReceiverFnType returns a copy of sig with Args[0] removed,
// pruning any TypeParams no longer referenced by the remaining Args, ReturnType, or Constraints.
func StripReceiverFnType(sig *FnType) *FnType {
	if sig == nil || len(sig.Args) == 0 {
		return sig
	}
	boundArgs := make([]TypeAsserter, len(sig.Args)-1)
	copy(boundArgs, sig.Args[1:])

	var remainingParams []string
	if len(sig.TypeParams) > 0 {
		used := make(map[string]bool)
		var order []string
		for _, a := range boundArgs {
			CollectTypeVarsInto(a, used, &order)
		}
		CollectTypeVarsInto(sig.ReturnType, used, &order)
		for _, cs := range sig.Constraints {
			for _, ca := range cs.Args {
				CollectTypeVarsInto(ca, used, &order)
			}
		}
		for _, tp := range sig.TypeParams {
			if used[tp] {
				remainingParams = append(remainingParams, tp)
			}
		}
	}

	return &FnType{
		Token:       sig.Token,
		TypeParams:  remainingParams,
		Constraints: append([]*TypeConstraint(nil), sig.Constraints...),
		Args:        boundArgs,
		ReturnType:  sig.ReturnType,
	}
}
