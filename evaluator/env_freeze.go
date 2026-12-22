package evaluator

import (
	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/typechecker"
)

// exprMutatesEnv reports whether evaluating node in a frame may mutate that
// same lexical frame (via def, defn, import, struct, type, enum, alias,
// protocol, impl, defmacro, anno, doc, or syntax-quote).
// Forms that execute strictly in a fresh child scope (fn, let, match clause
// bodies) or do not evaluate (quote) do not mutate the enclosing frame.
func exprMutatesEnv(node ast.Node) bool {
	if node == nil {
		return false
	}
	switch n := node.(type) {
	case *ast.List:
		if len(n.Value) == 0 {
			return false
		}
		first := n.Value[0]
		if _, isQuote := first.(*ast.Quote); isQuote {
			return false
		}
		if sym, isSym := first.(*ast.Symbol); isSym {
			switch sym.Value {
			case "struct", "type", "enum", "alias", "anno", "protocol", "impl",
				"import", "doc", "def", "defn", "defmacro", "`":
				return true
			case "quote", "fn", "let":
				return false
			case "match":
				// Only the scrutinee runs in the enclosing frame; clause bodies run in child frames.
				if len(n.Value) > 1 {
					return exprMutatesEnv(n.Value[1])
				}
				return false
			}
		}
		for _, elem := range n.Value {
			if exprMutatesEnv(elem) {
				return true
			}
		}
		return false
	case *ast.Vector:
		for _, elem := range n.Value {
			if exprMutatesEnv(elem) {
				return true
			}
		}
		return false
	case *ast.Struct:
		for _, f := range n.Entries {
			if f != nil && exprMutatesEnv(f.Value) {
				return true
			}
		}
		return false
	case *ast.PartialExpr:
		return exprMutatesEnv(n.Receiver)
	case *ast.BoundArgsExpr:
		if exprMutatesEnv(n.Callee) {
			return true
		}
		for _, a := range n.PrefixArgs {
			if exprMutatesEnv(a) {
				return true
			}
		}
		return false
	case *ast.DictExpr:
		for _, sd := range n.SubDicts {
			if exprMutatesEnv(sd) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func exprSliceMutatesEnv(nodes []ast.Node) bool {
	for _, n := range nodes {
		if exprMutatesEnv(n) {
			return true
		}
	}
	return false
}

// EvalScript runs the full 3-phase pipeline for a standalone non-REPL script
// (such as `sero run`), freezing env right before its trailing non-declaration
// expressions so concurrent goroutines (e.g. HTTP handlers closing over top-level
// script bindings) read script globals without RWMutex contention.
func EvalScript(node ast.Node, env *ast.Environment) (ast.Node, error) {
	return EvalScriptWithTaskCtx(node, env, nil)
}

// EvalScriptWithTaskCtx is like EvalScript, executing Phase 3 under tc.
func EvalScriptWithTaskCtx(node ast.Node, env *ast.Environment, tc *TaskCtx) (ast.Node, error) {
	caller := DefaultModuleContext()
	expanded, err := MacroExpandWithContext(node, env, nil, caller)
	if err != nil {
		return nil, err
	}
	typeEnv := typechecker.FromEnv(env)
	checker := typechecker.New(MakeModuleLoader(caller))
	checker.CurrentPackageID = caller.CurrentPkg
	lowered, _, err := checker.Check(expanded, typeEnv)
	if err != nil {
		return nil, err
	}

	// If the top-level program is `(do e0 e1 ... e_{k-1})`, freeze env before the
	// first trailing expression after which no further top-level form mutates env.
	if prog, ok := lowered.(*ast.List); ok && len(prog.Value) > 0 {
		if sym, isSym := prog.Value[0].(*ast.Symbol); isSym && sym.Value == "do" {
			exprs := prog.Value[1:]
			freezeAt := len(exprs)
			for i := len(exprs) - 1; i >= 0; i-- {
				if exprMutatesEnv(exprs[i]) {
					break
				}
				freezeAt = i
			}
			var val ast.Node
			for i, exp := range exprs {
				if i == freezeAt {
					env.Freeze()
				}
				evaluated, evalErr := evalRuntime(exp, env, nil, tc, false)
				if evalErr != nil {
					return nil, evalErr
				}
				val = evaluated
			}
			return val, nil
		}
	}
	if !exprMutatesEnv(lowered) {
		env.Freeze()
	}
	return evalRuntime(lowered, env, nil, tc, false)
}
