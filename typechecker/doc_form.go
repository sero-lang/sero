package typechecker

import (
	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

// IsDocForm reports whether node is a `(doc ...)` special form list.
func IsDocForm(node ast.Node) (*ast.List, bool) {
	l, ok := node.(*ast.List)
	if !ok || len(l.Value) == 0 {
		return nil, false
	}
	if sym, isSym := ast.Car(l).(*ast.Symbol); isSym && sym.TokenLiteral() == "doc" {
		return l, true
	}
	return nil, false
}

// ParseDocForm validates a `(doc "...")` form and extracts its string literal text and token.
func ParseDocForm(form *ast.List) (string, *tokens.Token, error) {
	first := ast.Car(form)
	rest := ast.Cdr(form)
	return parseDocArgs(first, rest)
}

func parseDocArgs(first ast.Node, rest *ast.List) (string, *tokens.Token, error) {
	tok := first.GetToken()
	if len(rest.Value) != 1 {
		return "", nil, typeErr(tok, "doc requires exactly 1 string literal argument")
	}
	strNode, ok := rest.Value[0].(*ast.String)
	if !ok {
		return "", nil, typeErr(nodeToken(rest.Value[0], tok), "doc argument must be a string literal")
	}
	return strNode.Value, tok, nil
}

func (c *Checker) checkDoc(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	text, tok, err := parseDocArgs(first, rest)
	if err != nil {
		return nil, err
	}
	if env.HasPendingDoc() {
		return nil, typeErr(tok, "duplicate doc comment; previous doc comment was not attached to a declaration")
	}
	env.SetPendingDoc(text, tok)
	return ast.ANilType, nil
}

// consumePendingDoc pops any pending doc comment from env for a declaration of kind declKind.
// For `defn`, verifies that any `anno` the doc passed through matches declName; for all other
// declarations, rejects docs that had passed through an `anno`.
func consumePendingDoc(env *TypeEnv, declKind string, declName string) (string, *tokens.Token, bool, error) {
	pd, ok := env.PopPendingDoc()
	if !ok {
		return "", nil, false, nil
	}
	if declKind == "defn" {
		if pd.TargetAnno != "" && pd.TargetAnno != declName {
			return "", nil, false, typeErr(pd.Token, "doc comment before 'anno %s' does not match 'defn %s'", pd.TargetAnno, declName)
		}
		return pd.Text, pd.Token, true, nil
	}
	if pd.TargetAnno != "" {
		return "", nil, false, typeErr(pd.Token, "doc comment before 'anno %s' must be followed by 'defn %s'", pd.TargetAnno, pd.TargetAnno)
	}
	return pd.Text, pd.Token, true, nil
}

// rejectPendingDoc returns a TypeError if env has an unconsumed doc comment before a
// non-declaration expression.
func rejectPendingDoc(env *TypeEnv) error {
	pd := env.PendingDoc()
	if pd == nil {
		return nil
	}
	if pd.TargetAnno != "" {
		return typeErr(pd.Token, "doc comment before 'anno %s' must be followed by 'defn %s'", pd.TargetAnno, pd.TargetAnno)
	}
	return typeErr(pd.Token, "doc comment must precede a declaration (defn, defmacro, struct, enum, type, alias, protocol, or let)")
}

// checkNoDanglingDoc returns a TypeError if env still has an unconsumed doc comment at
// the end of a file, block, or branch.
func checkNoDanglingDoc(env *TypeEnv, context string) error {
	pd := env.PendingDoc()
	if pd == nil {
		return nil
	}
	if pd.TargetAnno != "" {
		return typeErr(pd.Token, "doc comment before 'anno %s' must be followed by 'defn %s'", pd.TargetAnno, pd.TargetAnno)
	}
	if context != "" {
		return typeErr(pd.Token, "dangling doc comment at end of %s", context)
	}
	return typeErr(pd.Token, "dangling doc comment not followed by a declaration")
}

// rejectStructFieldDocs rejects any struct field doc comments in value or pattern positions.
func rejectStructFieldDocs(s *ast.Struct, kind string) error {
	for _, k := range sortedStructKeys(s) {
		kv := s.Entries[k]
		if kv.Doc != "" || kv.DocToken != nil {
			tok := kv.DocToken
			if tok == nil {
				tok = nodeToken(kv.Key, s.GetToken())
			}
			return typeErr(tok, "doc comments are not allowed inside %s", kind)
		}
	}
	return nil
}
