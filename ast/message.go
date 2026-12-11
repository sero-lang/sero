package ast

import (
	"fmt"

	"github.com/sero-lang/lm/tokens"
)

// InherentMethod holds a message implementation attached directly to a NominalDef
// via an `impl Type` or `impl (Type t...)` block (without a protocol), or a
// built-in inherent message on a core type (such as `Vec`).
type InherentMethod struct {
	Token      *tokens.Token
	Name       string
	Doc        string
	TypeParams []string // nominal type parameters from the enclosing `impl (Box t)` head
	Fn         *Fn
	BuiltIn    *BuiltIn
	Sig        *FnType // unbound signature with receiver at Args[0]
}

// BoundMethod is a first-class runtime callable representing a receiver-bound
// message value, e.g. `let f u.greet` (`(Fn [Str] Str)`), `filter 1.= xs`
// (`(Fn [Int] Bool)`), or `let push [1 2].push` (`(Fn [Int] (Vec Int))`).
// Its static and runtime type is *FnType (the message signature with receiver Args[0] stripped).
type BoundMethod struct {
	Token      *tokens.Token
	Name       string
	Receiver   Node
	Fn         *Fn         // non-nil for inherent methods or directly resolved functions
	BuiltIn    *BuiltIn    // non-nil for built-in inherent methods dispatched with Receiver at arg 0
	ProtocolFn *ProtocolFn // non-nil for protocol messages dispatched with Receiver at arg 0
	Type       *FnType
}

func (b *BoundMethod) TokenLiteral() string {
	return b.Name
}

func (b *BoundMethod) String() string {
	return fmt.Sprintf("msg %s", b.Name)
}

func (b *BoundMethod) GetToken() *tokens.Token {
	return b.Token
}

func (b *BoundMethod) SetType(t TypeAsserter) {
	if ft, ok := t.(*FnType); ok {
		b.Type = ft
	}
}

func (b *BoundMethod) GetType() TypeAsserter {
	return b.Type
}

// StripReceiverFnType returns a copy of sig with Args[0] (the receiver) removed,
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
