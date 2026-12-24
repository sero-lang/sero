package ast

import (
	"fmt"
	"strings"

	"github.com/sero-lang/sero/tokens"
)

// TypeAlias represents a transparent compile-time type synonym declared via `alias`:
//
//	alias Handler (Fn [Str] Bool)
//	alias Opts {:dir Str :verbose Bool}
//	alias Maybe [t] (Union Nil t)
//	alias Result [e t] (Union (Err e) t)
//	alias Tree [a] (Union a (List (Tree a)))
//
// Aliases are expanded statically and erased at runtime.
type TypeAlias struct {
	Token      *tokens.Token
	Name       *Symbol
	Doc        string
	ModuleKey  string
	TypeParams []string
	Body       Node         // original AST body for diagnostics / inspection
	Resolved   TypeAsserter // eagerly validated body (may contain *TypeVar for TypeParams)
}

func (a *TypeAlias) String() string {
	if len(a.TypeParams) == 0 {
		return fmt.Sprintf("alias %s %s", a.Name.Value, TypeName(a.Resolved))
	}
	return fmt.Sprintf("alias %s [%s] %s", a.Name.Value, strings.Join(a.TypeParams, " "), TypeName(a.Resolved))
}

func (a *TypeAlias) TokenLiteral() string {
	if a.Token != nil && a.Token.Literal != "" {
		return a.Token.Literal
	}
	return a.Name.Value
}

func (a *TypeAlias) GetToken() *tokens.Token {
	return a.Token
}

func (a *TypeAlias) SetType(t TypeAsserter) {
	// no-op
}

func (a *TypeAlias) GetType() TypeAsserter {
	if len(a.TypeParams) == 0 {
		return a.Resolved
	}
	return nil
}

// Instantiate substitutes concrete type arguments into a parameterized TypeAlias.
func (a *TypeAlias) Instantiate(typeArgs []TypeAsserter) (TypeAsserter, error) {
	if len(typeArgs) != len(a.TypeParams) {
		return nil, fmt.Errorf("alias %s expects %d type argument(s), got %d", a.Name.Value, len(a.TypeParams), len(typeArgs))
	}
	if len(a.TypeParams) == 0 {
		return a.Resolved, nil
	}
	subst := make(map[string]TypeAsserter, len(a.TypeParams))
	for i, name := range a.TypeParams {
		subst[name] = typeArgs[i]
	}
	return SubstituteType(a.Resolved, subst), nil
}
