// Note: only variants and type alias can be used to explicitly type annotate values
// e.g.
// correct: let [x 1 user (User {:name Str :age Int})]
// incorrect: let [x (Int 1) users (List ...)]
// The reason being, we cannot create a token of reserved symbol if we want to make it play nice with macro
// ---
// There are 2 types of type definitions
// 1. type, compare it to def x 1
// .   type X Int
// 2. type function, compare it to defn f [x] (+ x 1)
// .   typefn X [T] (List T)
// They should be represented differently at AST level
// ---
// runtime associates variables with value
// compile time associates variables with types
// ---

package ast

import "github.com/sero-lang/sero/tokens"

// rename it to Obj?
type Node interface {
	TokenLiteral() string
	String() string
	GetToken() *tokens.Token
	SetType(TypeAsserter)
	GetType() TypeAsserter
}

type TypeAsserter interface {
	AssertType(Node) (Node, error)
	ConstructType(Node) error
	// ZeroValue returns the default/zero value for this type (Go-like behavior)
	// e.g., "" for Str, 0 for Int, [] for Vec, () for List, false for Bool
	ZeroValue() Node
}
