package evaluator

import (
	"fmt"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

// MultiEvalError aggregates multiple Phase 1 macro diagnostics returned from a
// single `defmacro` invocation as `(Error [(MacroError ...) ...])`.
type MultiEvalError struct {
	Errors []*EvalError
}

func (m *MultiEvalError) Error() string {
	if m == nil || len(m.Errors) == 0 {
		return ""
	}
	var sb strings.Builder
	for _, e := range m.Errors {
		if e != nil {
			sb.WriteString(e.Error())
		}
	}
	return sb.String()
}

// Unwrap exposes each individual *EvalError for errors.As / errors.Is inspection.
func (m *MultiEvalError) Unwrap() []error {
	if m == nil || len(m.Errors) == 0 {
		return nil
	}
	out := make([]error, 0, len(m.Errors))
	for _, e := range m.Errors {
		if e != nil {
			out = append(out, e)
		}
	}
	return out
}

// unwrapMacroResult interprets the return value of a `defmacro` body:
//   - `(Ok expr)` -> `expr, nil`
//   - `(Error [err1 ...])` -> `*EvalError` (1 error) or `*MultiEvalError` (>1 errors)
//   - any other `Expr` -> returned unchanged (infallible macro)
func unwrapMacroResult(macroName string, res ast.Node, fallbackTok *tokens.Token) (ast.Node, error) {
	ev, ok := res.(*ast.EnumValue)
	if !ok || ev.Def != ast.ResultDef {
		return res, nil
	}
	switch ev.Variant {
	case "Ok":
		if len(ev.Args) != 1 {
			return nil, &EvalError{
				Token:    fallbackTok,
				ErrorMsg: fmt.Sprintf("macro %s: malformed Ok result", macroName),
			}
		}
		return ev.Args[0], nil
	case "Error":
		if len(ev.Args) != 1 {
			return nil, &EvalError{
				Token:    fallbackTok,
				ErrorMsg: fmt.Sprintf("macro %s: malformed Error result", macroName),
			}
		}
		vec, ok := ev.Args[0].(*ast.Vector)
		if !ok {
			return nil, &EvalError{
				Token:    fallbackTok,
				ErrorMsg: fmt.Sprintf("macro %s: expected (Vec MacroError) inside Error, got %s", macroName, ast.DescribeValueType(ev.Args[0])),
			}
		}
		if len(vec.Value) == 0 {
			return nil, &EvalError{
				Token:    fallbackTok,
				ErrorMsg: fmt.Sprintf("macro %s: returned empty Error []", macroName),
			}
		}
		evalErrs := make([]*EvalError, 0, len(vec.Value))
		for _, elem := range vec.Value {
			ee, err := extractMacroError(macroName, elem, fallbackTok)
			if err != nil {
				return nil, err
			}
			evalErrs = append(evalErrs, ee)
		}
		if len(evalErrs) == 1 {
			return nil, evalErrs[0]
		}
		return nil, &MultiEvalError{Errors: evalErrs}
	default:
		return nil, &EvalError{
			Token:    fallbackTok,
			ErrorMsg: fmt.Sprintf("macro %s: unexpected Result variant %s", macroName, ev.Variant),
		}
	}
}

func extractMacroError(macroName string, node ast.Node, fallbackTok *tokens.Token) (*EvalError, error) {
	nv, ok := node.(*ast.NominalValue)
	if !ok || nv.Def != ast.MacroErrorDef {
		return nil, &EvalError{
			Token:    fallbackTok,
			ErrorMsg: fmt.Sprintf("macro %s: expected MacroError element, got %s", macroName, ast.DescribeValueType(node)),
		}
	}
	st, ok := nv.Value.(*ast.Struct)
	if !ok {
		return nil, &EvalError{
			Token:    fallbackTok,
			ErrorMsg: fmt.Sprintf("macro %s: malformed MacroError value", macroName),
		}
	}
	var msg string
	if f, exists := st.Entries[":msg"]; exists && f != nil {
		if s, ok := f.Value.(*ast.String); ok {
			msg = s.Value
		}
	}
	var atNode ast.Node
	if f, exists := st.Entries[":at"]; exists && f != nil {
		atNode = f.Value
	}
	return &EvalError{
		Token:    macroErrorNodeToken(atNode, fallbackTok),
		ErrorMsg: msg,
	}, nil
}

func tokenEndPos(tok *tokens.Token) (int, int) {
	if tok == nil || tok.Line <= 0 {
		return 0, 0
	}
	if tok.EndLine > 0 {
		return tok.EndLine, tok.EndCol
	}
	return tok.Line, tok.Col + len(tok.Literal)
}

// macroErrorNodeToken computes a combined start-to-end source token covering node.
// Returns fallback when node carries no source coordinates (e.g. omitted `:at`
// zero-value Nil).
func macroErrorNodeToken(node ast.Node, fallback *tokens.Token) *tokens.Token {
	if node == nil {
		return fallback
	}
	var minStart *tokens.Token
	var maxEndLine, maxEndCol int

	consider := func(t *tokens.Token) {
		if t == nil || t.Line <= 0 || t.Type == tokens.INDENT {
			return
		}
		if minStart == nil || t.Line < minStart.Line || (t.Line == minStart.Line && t.Col < minStart.Col) {
			minStart = t
		}
		el, ec := tokenEndPos(t)
		if maxEndLine == 0 || el > maxEndLine || (el == maxEndLine && ec > maxEndCol) {
			maxEndLine = el
			maxEndCol = ec
		}
	}

	var walk func(ast.Node)
	walk = func(cur ast.Node) {
		if cur == nil {
			return
		}
		switch n := cur.(type) {
		case *ast.List:
			if n == nil {
				return
			}
			// Skip synthetic INDENT tokens and mid-expression DOT tokens (e.g. `a.b`
			// parses as `(. a b)` with List.Token = `.`), so the span starts at `a`.
			if n.Token.Line > 0 && n.Token.Type != tokens.INDENT && n.Token.Type != tokens.DOT {
				tok := n.Token
				consider(&tok)
			}
			for _, el := range n.Value {
				walk(el)
			}
			if minStart == nil && n.Token.Line > 0 {
				tok := n.Token
				consider(&tok)
			}
		case *ast.Vector:
			if n == nil {
				return
			}
			consider(n.Token)
			for _, el := range n.Value {
				walk(el)
			}
		case *ast.Struct:
			if n == nil {
				return
			}
			consider(n.Token)
			for _, f := range n.Entries {
				if f == nil {
					continue
				}
				consider(f.Key.GetToken())
				walk(f.Value)
			}
		case *ast.Unquote:
			if n == nil {
				return
			}
			consider(n.Token)
			walk(n.Value)
		default:
			consider(cur.GetToken())
		}
	}

	walk(node)
	if minStart == nil {
		return fallback
	}
	cp := *minStart
	cp.EndLine = maxEndLine
	cp.EndCol = maxEndCol
	return &cp
}

func macroErrorEqNative(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.NominalValue)
	b, okB := args[1].(*ast.NominalValue)
	if !okA || !okB || a.Def != ast.MacroErrorDef || b.Def != ast.MacroErrorDef {
		return boolNode(false), nil
	}
	return structEqNative(pf, []ast.Node{a.Value, b.Value}, env)
}

func macroErrorToStrNative(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	nv, ok := args[0].(*ast.NominalValue)
	if !ok || nv.Def != ast.MacroErrorDef {
		return nil, fmt.Errorf("to_str: expected MacroError, got %s", ast.DescribeValueType(args[0]))
	}
	inner, err := structToStrNative(pf, []ast.Node{nv.Value}, env)
	if err != nil {
		return nil, err
	}
	s, ok := inner.(*ast.String)
	if !ok {
		return nil, fmt.Errorf("to_str: expected Str from MacroError fields, got %s", ast.DescribeValueType(inner))
	}
	return strValNode("(MacroError " + s.Value + ")"), nil
}
