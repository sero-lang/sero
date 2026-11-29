package ast

import (
	"fmt"

	"github.com/sero-lang/lm/tokens"
)

// InherentMethod holds a message implementation attached directly to a NominalDef
// via an `impl Type` or `impl (Type t...)` block (without a protocol).
type InherentMethod struct {
	Token      *tokens.Token
	Name       string
	TypeParams []string // nominal type parameters from the enclosing `impl (Box t)` head
	Fn         *Fn
	Sig        *FnType // unbound signature with receiver at Args[0]
}

// BoundMethod is a first-class runtime callable representing a receiver-bound
// message value, e.g. `let f u.greet` (`(Fn [Str] Str)`) or `filter 1.= xs` (`(Fn [Int] Bool)`).
// Its static and runtime type is *FnType (the message signature with receiver Args[0] stripped).
type BoundMethod struct {
	Token      *tokens.Token
	Name       string
	Receiver   Node
	Fn         *Fn         // non-nil for inherent methods or directly resolved functions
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
// preserving any remaining type parameters and constraints.
func StripReceiverFnType(sig *FnType) *FnType {
	if sig == nil || len(sig.Args) == 0 {
		return sig
	}
	boundArgs := make([]TypeAsserter, len(sig.Args)-1)
	copy(boundArgs, sig.Args[1:])
	return &FnType{
		Token:       sig.Token,
		TypeParams:  append([]string(nil), sig.TypeParams...),
		Constraints: append([]*TypeConstraint(nil), sig.Constraints...),
		Args:        boundArgs,
		ReturnType:  sig.ReturnType,
	}
}
