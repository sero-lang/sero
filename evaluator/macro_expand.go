package evaluator

import (
	"fmt"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
	"github.com/sero-lang/sero/typechecker"
)

const maxMacroExpandDepth = 1000

// MacroExpand runs Phase 1 of the pipeline: it recursively expands all macro
// invocations in node into pure core AST forms without mutating the caller's env.
func MacroExpand(node ast.Node, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	caller := DefaultModuleContext()
	if module != nil {
		caller = ModuleContextForModule(module)
	}
	return MacroExpandWithContext(node, env, module, caller)
}

// MacroExpandWithContext runs Phase 1 with an explicit caller ModuleContext for
// resolving package-scoped and relative `import` forms during expansion.
func MacroExpandWithContext(node ast.Node, env *ast.Environment, module *ast.Module, caller ModuleContext) (ast.Node, error) {
	macroEnv := ast.ExtendEnvironment(env)
	return macroExpandRec(node, macroEnv, module, caller, 0, nil)
}

// extractPendingDoc returns the string node of a valid `(doc "...")` form.
func extractPendingDoc(node ast.Node) (*ast.String, bool) {
	l, ok := node.(*ast.List)
	if !ok || len(l.Value) != 2 {
		return nil, false
	}
	sym, ok := l.Value[0].(*ast.Symbol)
	if !ok || sym.Value != "doc" {
		return nil, false
	}
	strNode, ok := l.Value[1].(*ast.String)
	if !ok {
		return nil, false
	}
	return strNode, true
}

// isAnnoForm reports whether node is an `(anno ...)` form (which preserves a
// preceding pending doc comment for the following declaration/macro).
func isAnnoForm(node ast.Node) bool {
	l, ok := node.(*ast.List)
	if !ok || len(l.Value) == 0 {
		return false
	}
	sym, ok := l.Value[0].(*ast.Symbol)
	return ok && sym.Value == "anno"
}

// expandBodySeqWithDoc expands a sequential slice of expressions, propagating any
// preceding `(doc "...")` (passing through `anno`) as pendingDoc to the next form.
func expandBodySeqWithDoc(elems []ast.Node, env *ast.Environment, module *ast.Module, caller ModuleContext, depth int, initialDoc *ast.String) ([]ast.Node, error) {
	out := make([]ast.Node, len(elems))
	curDoc := initialDoc
	for i, elem := range elems {
		if docStr, isDoc := extractPendingDoc(elem); isDoc {
			curDoc = docStr
			out[i] = elem
			continue
		}
		if isAnnoForm(elem) {
			out[i] = elem
			continue
		}
		exp, err := macroExpandRec(elem, env, module, caller, depth, curDoc)
		if err != nil {
			return nil, err
		}
		out[i] = exp
		curDoc = nil
	}
	return out, nil
}

// macroExpandRec walks node in Phase 1, expanding macro calls up to maxMacroExpandDepth.
// Special forms are handled explicitly: quoted/type forms stay unexpanded, `defmacro`
// and `import` register macros in the expansion-local env, and binding forms (`def`, `let`,
// `fn`, `defn`, `impl`, `match`) recurse into bodies while keeping bound names shadowed.
// Keep the special-form switch in sync with evalRuntime and typechecker.Checker.Check.
func macroExpandRec(node ast.Node, env *ast.Environment, module *ast.Module, caller ModuleContext, depth int, pendingDoc *ast.String) (ast.Node, error) {
	if node == nil {
		return nil, nil
	}
	if depth > maxMacroExpandDepth {
		return nil, &EvalError{
			Token:    node.GetToken(),
			ErrorMsg: fmt.Sprintf("macro expansion exceeded maximum depth (%d)", maxMacroExpandDepth),
		}
	}

	switch n := node.(type) {
	case *ast.Vector:
		elems := make([]ast.Node, len(n.Value))
		for i, elem := range n.Value {
			exp, err := macroExpandRec(elem, env, module, caller, depth, nil)
			if err != nil {
				return nil, err
			}
			elems[i] = exp
		}
		return &ast.Vector{Token: n.Token, Value: elems, Type: n.Type}, nil

	case *ast.Struct:
		entries := make(map[string]*ast.StructField, len(n.Entries))
		for k, field := range n.Entries {
			expVal, err := macroExpandRec(field.Value, env, module, caller, depth, nil)
			if err != nil {
				return nil, err
			}
			entries[k] = &ast.StructField{Key: field.Key, Value: expVal, Doc: field.Doc, DocToken: field.DocToken}
		}
		return &ast.Struct{Token: n.Token, Entries: entries, Type: n.Type}, nil

	case *ast.List:
		if len(n.Value) == 0 {
			return n, nil
		}
		first := ast.Car(n)
		rest := ast.Cdr(n)

		if _, isQuote := first.(*ast.Quote); isQuote {
			return n, nil
		}
		if sym, isSym := first.(*ast.Symbol); isSym {
			switch sym.TokenLiteral() {
			case "quote", "type", "struct", "enum", "alias", "anno":
				return n, nil

			case "`":
				// Quasiquote templates are lowered during evaluation; keep intact.
				return n, nil

			case "defmacro":
				// Validate header, expand any macro invocations inside the macro body once
				// at definition time, and register the macro in the expansion-local macroEnv
				// so later forms in the same program can expand it (leaving the expanded
				// defmacro form in place for Phase 2 checking/lowering and Phase 3 export).
				macro, err := buildMacroNode(n, env)
				if err != nil {
					return nil, err
				}
				normArgs, _, err := ast.ParseDefnParams(macro.Args, nil)
				if err != nil {
					return nil, &EvalError{Token: macro.Args.GetToken(), ErrorMsg: err.Error()}
				}
				bodyExpandEnv := ast.ExtendEnvironment(env)
				for _, pName := range normArgs {
					// Shadow any outer macro with the same name as a parameter (e.g. `cond`).
					_, _ = bodyExpandEnv.Set(pName, ast.NilValue())
				}
				expandedBodyElems, err := expandBodySeqWithDoc(n.Value[3:], bodyExpandEnv, module, caller, depth, nil)
				if err != nil {
					return nil, err
				}
				vals := make([]ast.Node, len(n.Value))
				vals[0] = first
				vals[1] = rest.Value[0] // name
				vals[2] = rest.Value[1] // param vector
				copy(vals[3:], expandedBodyElems)
				macro.Body = ast.Cons(
					&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}},
					&ast.List{Token: n.Token, Value: expandedBodyElems, Type: ast.AListType},
				)
				env.Unset(macro.Name.String())
				env.Set(macro.Name.String(), macro)
				return &ast.List{Token: n.Token, Value: vals, Type: n.Type}, nil

			case "import":
				// Make imported macros available to subsequent forms in the same program.
				if len(rest.Value) >= 1 {
					if err := importMacrosForExpansion(rest, env, caller); err != nil {
						return nil, err
					}
				}
				return n, nil

			case "do":
				expandedElems, err := expandBodySeqWithDoc(rest.Value, env, module, caller, depth, pendingDoc)
				if err != nil {
					return nil, err
				}
				vals := make([]ast.Node, 1+len(expandedElems))
				vals[0] = first
				copy(vals[1:], expandedElems)
				return &ast.List{Token: n.Token, Value: vals, Type: n.Type}, nil

			case "def":
				if len(rest.Value) < 2 {
					return n, nil
				}
				vals := make([]ast.Node, len(n.Value))
				vals[0] = first
				vals[1] = rest.Value[0] // binding pattern
				for i := 1; i < len(rest.Value); i++ {
					exp, err := macroExpandRec(rest.Value[i], env, module, caller, depth, nil)
					if err != nil {
						return nil, err
					}
					vals[i+1] = exp
				}
				return &ast.List{Token: n.Token, Value: vals, Type: n.Type}, nil

			case "let":
				if len(rest.Value) < 2 {
					return n, nil
				}
				vals := make([]ast.Node, len(n.Value))
				vals[0] = first
				if bindVec, ok := rest.Value[0].(*ast.Vector); ok {
					newElems := make([]ast.Node, len(bindVec.Value))
					for i, elem := range bindVec.Value {
						if i%2 == 0 {
							// Keep binding pattern verbatim.
							newElems[i] = elem
						} else {
							exp, err := macroExpandRec(elem, env, module, caller, depth, nil)
							if err != nil {
								return nil, err
							}
							newElems[i] = exp
						}
					}
					vals[1] = &ast.Vector{Token: bindVec.Token, Value: newElems, Type: bindVec.Type}
				} else {
					vals[1] = rest.Value[0]
				}
				bodyExpanded, err := expandBodySeqWithDoc(rest.Value[1:], env, module, caller, depth, nil)
				if err != nil {
					return nil, err
				}
				copy(vals[2:], bodyExpanded)
				return &ast.List{Token: n.Token, Value: vals, Type: n.Type}, nil

			case "fn":
				// Keep parameter vector verbatim; expand body expressions.
				if len(rest.Value) < 2 {
					return n, nil
				}
				bodyExpanded, err := expandBodySeqWithDoc(rest.Value[1:], env, module, caller, depth, nil)
				if err != nil {
					return nil, err
				}
				vals := make([]ast.Node, len(n.Value))
				vals[0] = first
				vals[1] = rest.Value[0] // param vector
				copy(vals[2:], bodyExpanded)
				return &ast.List{Token: n.Token, Value: vals, Type: n.Type}, nil

			case "defn":
				// Keep name and parameter vector verbatim; expand body expressions.
				if len(rest.Value) < 3 {
					return n, nil
				}
				bodyExpanded, err := expandBodySeqWithDoc(rest.Value[2:], env, module, caller, depth, nil)
				if err != nil {
					return nil, err
				}
				vals := make([]ast.Node, len(n.Value))
				vals[0] = first
				vals[1] = rest.Value[0] // name
				vals[2] = rest.Value[1] // param vector
				copy(vals[3:], bodyExpanded)
				return &ast.List{Token: n.Token, Value: vals, Type: n.Type}, nil

			case ".":
				// Expand target expression; keep member name symbol verbatim.
				if len(rest.Value) != 2 {
					return n, nil
				}
				targetExp, err := macroExpandRec(rest.Value[0], env, module, caller, depth, nil)
				if err != nil {
					return nil, err
				}
				return &ast.List{
					Token: n.Token,
					Value: []ast.Node{first, targetExp, rest.Value[1]},
					Type:  n.Type,
				}, nil

			case "impl", "protocol":
				// Keep protocol/type target, `where`, and `anno` clauses verbatim; expand each `(defn ...)` body.
				vals := make([]ast.Node, len(n.Value))
				vals[0] = first
				for i, item := range rest.Value {
					if clause, ok := item.(*ast.List); ok && len(clause.Value) >= 4 {
						if headSym, isHeadSym := ast.Car(clause).(*ast.Symbol); isHeadSym && headSym.Value == "defn" {
							bodyExpanded, err := expandBodySeqWithDoc(clause.Value[3:], env, module, caller, depth, nil)
							if err != nil {
								return nil, err
							}
							cVals := make([]ast.Node, len(clause.Value))
							cVals[0] = clause.Value[0] // defn
							cVals[1] = clause.Value[1] // name
							cVals[2] = clause.Value[2] // param vector
							copy(cVals[3:], bodyExpanded)
							vals[i+1] = &ast.List{Token: clause.Token, Value: cVals, Type: clause.Type}
							continue
						}
					}
					vals[i+1] = item
				}
				return &ast.List{Token: n.Token, Value: vals, Type: n.Type}, nil

			case "match":
				if len(rest.Value) < 2 {
					return n, nil
				}
				vals := make([]ast.Node, len(n.Value))
				vals[0] = first
				targetExp, err := macroExpandRec(rest.Value[0], env, module, caller, depth, nil)
				if err != nil {
					return nil, err
				}
				vals[1] = targetExp
				for i := 1; i < len(rest.Value); i++ {
					clauseList, ok := rest.Value[i].(*ast.List)
					if !ok || len(clauseList.Value) < 2 {
						vals[i+1] = rest.Value[i]
						continue
					}
					bodyExpanded, err := expandBodySeqWithDoc(clauseList.Value[1:], env, module, caller, depth, nil)
					if err != nil {
						return nil, err
					}
					cVals := make([]ast.Node, len(clauseList.Value))
					cVals[0] = clauseList.Value[0] // keep pattern untouched
					copy(cVals[1:], bodyExpanded)
					vals[i+1] = &ast.List{Token: clauseList.Token, Value: cVals, Type: clauseList.Type}
				}
				return &ast.List{Token: n.Token, Value: vals, Type: n.Type}, nil
			}

			// Check if first symbol resolves to a Macro in env (plain or `mod/macro`).
			if bound, exists, err := resolveRuntimeNamed(sym, env); err == nil && exists {
				if macro, isMacro := bound.(*ast.Macro); isMacro {
					expanded, err := expandMacroOnce(macro, n, rest, sym.GetToken(), env, caller, pendingDoc)
					if err != nil {
						return nil, err
					}
					recEnv := env
					macroName := macro.Name.String()
					if sym.Value != macroName {
						if _, already := env.Get(macroName); !already {
							recEnv = ast.ExtendEnvironment(env)
							_, _ = recEnv.Set(macroName, macro)
						}
					}
					return macroExpandRec(expanded, recEnv, module, caller, depth+1, pendingDoc)
				}
			}
		}

		// Single-element INDENT wrapper (e.g. parenthesized macro call after `;;`): forward pendingDoc.
		if n.Token.Type == tokens.INDENT && len(n.Value) == 1 {
			exp, err := macroExpandRec(n.Value[0], env, module, caller, depth, pendingDoc)
			if err != nil {
				return nil, err
			}
			return &ast.List{Token: n.Token, Value: []ast.Node{exp}, Type: n.Type}, nil
		}

		// Otherwise recursively expand all elements of the call expression.
		vals := make([]ast.Node, len(n.Value))
		for i, elem := range n.Value {
			exp, err := macroExpandRec(elem, env, module, caller, depth, nil)
			if err != nil {
				return nil, err
			}
			vals[i] = exp
		}
		return &ast.List{Token: n.Token, Value: vals, Type: n.Type}, nil

	default:
		return node, nil
	}
}

func nodeToken(node ast.Node, fallback *tokens.Token) *tokens.Token {
	if node == nil {
		return fallback
	}
	if list, ok := node.(*ast.List); ok && len(list.Value) > 0 {
		if list.Token.Type == tokens.INDENT || (list.Token.Line == 0 && list.Token.Col == 0) {
			return nodeToken(list.Value[0], fallback)
		}
	}
	if tok := node.GetToken(); tok != nil && (tok.Line > 0 || tok.Col > 0) {
		return tok
	}
	return fallback
}

func buildMacroNode(form *ast.List, env *ast.Environment) (*ast.Macro, error) {
	first := ast.Car(form)
	rest := ast.Cdr(form)
	if len(rest.Value) >= 1 {
		if _, ok := rest.Value[0].(*ast.Symbol); !ok {
			return nil, &EvalError{
				Token:    nodeToken(rest.Value[0], first.GetToken()),
				ErrorMsg: fmt.Sprintf("Expected a symbol for defmacro name, got %T", rest.Value[0]),
			}
		}
	}
	if len(rest.Value) < 3 {
		return nil, &EvalError{
			Token:    first.GetToken(),
			ErrorMsg: "defmacro requires a name, parameter vector, and body",
		}
	}
	nameSym := rest.Value[0].(*ast.Symbol)
	argsNode := rest.Value[1]
	if _, _, err := ast.ParseDefnParams(argsNode, nil); err != nil {
		return nil, &EvalError{
			Token:    nodeToken(argsNode, first.GetToken()),
			ErrorMsg: fmt.Sprintf("defmacro %s: %v", nameSym.Value, err),
		}
	}
	return &ast.Macro{
		Token: first.GetToken(),
		Name:  nameSym,
		Args:  argsNode,
		Body:  ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, ast.Cdr(ast.Cdr(rest))),
		Env:   env,
	}, nil
}

func importMacrosForExpansion(rest *ast.List, env *ast.Environment, caller ModuleContext) error {
	imp, _, err := ast.ParseImportForm(rest)
	if err != nil {
		// Defer structural import errors (e.g. invalid path/alias shape) to Phase 2 TypeError.
		return nil
	}
	mod, err := LoadModuleWithContext(imp.RawPath, caller)
	if err != nil {
		return &EvalError{Token: imp.PathNode.GetToken(), ErrorMsg: err.Error()}
	}
	if bindName := imp.BindingName(); bindName != "" {
		env.Unset(bindName)
		env.Set(bindName, mod)
		return nil
	}
	for _, sym := range imp.Selective {
		name := sym.Value
		if exported, exists := mod.Exports[name]; exists {
			if _, isMacro := exported.(*ast.Macro); isMacro {
				env.Unset(name)
				env.Set(name, exported)
			}
		}
	}
	return nil
}

// expandMacroOnce runs macro.Body ONCE in an extended runtime environment with raw
// unevaluated argument AST nodes bound (plus Clojure-style `&form` bound to the
// invoking call list and `&doc` bound to `(Some doc)` or `None` for any preceding
// `;;` doc comment, when not shadowed by a parameter), returning the expanded AST node.
// Same-file macros invoked before Phase 2 runs are checked and lowered lazily once.
func expandMacroOnce(macro *ast.Macro, callForm *ast.List, params *ast.List, callTok *tokens.Token, env *ast.Environment, caller ModuleContext, pendingDoc *ast.String) (ast.Node, error) {
	errTok := callTok
	if errTok == nil || (errTok.Line == 0 && errTok.Col == 0) {
		errTok = macro.GetToken()
	}
	args, ok := macro.Args.(*ast.Vector)
	if !ok {
		return nil, &EvalError{
			Token:    errTok,
			ErrorMsg: fmt.Sprintf("macro %s has invalid parameter list", macro.Name.String()),
		}
	}
	normArgs, hasSpread, err := ast.ParseDefnParams(args, nil)
	if err != nil {
		return nil, &EvalError{Token: errTok, ErrorMsg: err.Error()}
	}
	minArgs := len(normArgs)
	if hasSpread {
		minArgs--
	}
	if len(params.Value) < minArgs || (!hasSpread && len(params.Value) != minArgs) {
		return nil, &EvalError{
			Token:    errTok,
			ErrorMsg: fmt.Sprintf("macro %s: expected %d argument(s), got %d", macro.Name.String(), minArgs, len(params.Value)),
		}
	}

	parentEnv := macro.Env
	if parentEnv == nil {
		parentEnv = env
	}
	if !macro.Lowered {
		typeEnv := typechecker.FromEnv(parentEnv)
		checker := typechecker.New(MakeModuleLoader(caller))
		checker.CurrentPackageID = caller.CurrentPkg
		loweredBody, checkErr := checker.CheckMacroBody(macro.GetToken(), macro.Name.String(), macro.Args, macro.Body, typeEnv)
		if checkErr != nil {
			return nil, checkErr
		}
		macro.Body = loweredBody
		macro.Lowered = true
	}
	macroCallEnv := ast.ExtendEnvironment(parentEnv)
	bindEvaluatedArgs(macroCallEnv, normArgs, hasSpread, params.Value)
	if callForm != nil {
		// Bind implicit &form unless explicitly shadowed by a macro parameter.
		_, _ = macroCallEnv.Set("&form", callForm)
	}
	var docVal ast.Node = ast.NoneValue()
	if pendingDoc != nil {
		docVal = ast.SomeValue(pendingDoc)
	}
	// Bind implicit &doc unless explicitly shadowed by a macro parameter.
	_, _ = macroCallEnv.Set("&doc", docVal)
	res, err := evalRuntime(macro.Body, macroCallEnv, nil, nil, false)
	if err != nil {
		if evalErr, ok := err.(*EvalError); ok && (evalErr.Token == nil || (evalErr.Token.Line == 0 && evalErr.Token.Col == 0)) {
			evalErr.Token = errTok
		}
		return nil, err
	}
	return unwrapMacroResult(macro.Name.String(), res, errTok)
}
