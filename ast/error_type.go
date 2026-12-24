package ast

import (
	"fmt"

	"github.com/sero-lang/sero/tokens"
)

// ErrorType is an internal Phase 2 recovery sentinel used only when
// typechecker.Checker.CollectErrors is enabled (e.g. inside `sero lsp`).
// It is never registered in Environment and never appears in valid programs;
// it is assignable to/from any type and unifies silently so one static error
// does not cascade spurious secondary diagnostics.
type ErrorType struct {
	Token *tokens.Token
}

// AErrorType is the shared ErrorType singleton.
var AErrorType = &ErrorType{
	Token: &tokens.Token{Type: "builtin", Literal: "<error>"},
}

// IsErrorType reports whether t is the internal recovery sentinel.
func IsErrorType(t TypeAsserter) bool {
	_, ok := t.(*ErrorType)
	return ok
}

func (e *ErrorType) String() string          { return "<error>" }
func (e *ErrorType) TokenLiteral() string    { return "<error>" }
func (e *ErrorType) GetToken() *tokens.Token { return e.Token }
func (e *ErrorType) SetType(t TypeAsserter)  {}
func (e *ErrorType) GetType() TypeAsserter   { return e }
func (e *ErrorType) ZeroValue() Node         { return NilValue() }
func (e *ErrorType) AssertType(n Node) (Node, error) {
	return n, nil
}
func (e *ErrorType) ConstructType(n Node) error {
	return fmt.Errorf("cannot construct internal error type")
}

// StaticValue is a static-only binding placeholder populated by LSP analysis
// for top-level `def` exports whose initializers are not evaluated in the pure
// sandbox. Phase 2 derives its exact static Type, definition Token, and Doc
// without executing user code.
type StaticValue struct {
	Token *tokens.Token
	Name  string
	Type  TypeAsserter
	Doc   string
}

func (s *StaticValue) String() string          { return s.Name }
func (s *StaticValue) TokenLiteral() string    { return s.Name }
func (s *StaticValue) GetToken() *tokens.Token { return s.Token }
func (s *StaticValue) SetType(t TypeAsserter)  { s.Type = t }
func (s *StaticValue) GetType() TypeAsserter   { return s.Type }
