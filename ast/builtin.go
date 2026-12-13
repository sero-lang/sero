package ast

import (
	"context"

	"github.com/sero-lang/sero/tokens"
)

type BuiltInFn = func(*List) (Node, error)

// BuiltInEnvFn is a built-in evaluator hook that receives already-evaluated
// arguments and the active runtime Environment (e.g. for built-in `=` dispatching
// through the live `Eq` protocol).
type BuiltInEnvFn = func(args []Node, env *Environment) (Node, error)

// BuiltInCtxFn is a context-aware built-in evaluator hook that receives the active
// task context (for cooperative cancellation, shielded cleanup, or blocking I/O),
// already-evaluated arguments, and the active runtime Environment.
type BuiltInCtxFn = func(ctx context.Context, args []Node, env *Environment) (Node, error)

type BuiltIn struct {
	Token     *tokens.Token
	Doc       string
	EvalFn    BuiltInFn
	EnvEvalFn BuiltInEnvFn
	CtxEvalFn BuiltInCtxFn
	Type      TypeAsserter
}

func (b *BuiltIn) TokenLiteral() string {
	return b.Token.Literal
}

func (b *BuiltIn) String() string {
	return b.Token.Literal
}

func (b *BuiltIn) GetToken() *tokens.Token {
	return b.Token
}

func (b *BuiltIn) SetType(t TypeAsserter) {
	b.Type = t
}
func (b *BuiltIn) GetType() TypeAsserter {
	return b.Type
}
