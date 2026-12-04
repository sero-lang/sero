package typechecker

import (
	"fmt"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

type parsedFnParam struct {
	name         string
	explicitType ast.TypeAsserter
	isVariadic   bool
	tok          *tokens.Token
}

// ExtractFnParamNames extracts parameter names and variadic flag from an anonymous
// `fn` parameter vector (supporting both bare `x` / `..xs` and typed `(Int x)` / `..(Int xs)`).
func ExtractFnParamNames(argsNode ast.Node) (normArgs []string, hasSpread bool, err error) {
	vec, ok := argsNode.(*ast.Vector)
	if !ok {
		return nil, false, fmt.Errorf("expected a parameter vector, got %T", argsNode)
	}
	seen := make(map[string]bool, len(vec.Value))
	for i := 0; i < len(vec.Value); i++ {
		elem := vec.Value[i]
		isSpread := false
		if _, ok := elem.(*ast.Spread); ok {
			if i+1 >= len(vec.Value) {
				return nil, false, fmt.Errorf("expected a parameter after '..'")
			}
			if i+2 != len(vec.Value) {
				return nil, false, fmt.Errorf("variadic parameter '..' must be the last parameter")
			}
			isSpread = true
			i++
			elem = vec.Value[i]
		}
		var name string
		switch p := elem.(type) {
		case *ast.Symbol:
			name = p.Value
		case *ast.List:
			if len(p.Value) != 2 {
				return nil, false, fmt.Errorf("typed fn parameter must be (Type name)")
			}
			sym, ok := p.Value[1].(*ast.Symbol)
			if !ok {
				return nil, false, fmt.Errorf("expected a parameter name symbol in (Type name), got %T", p.Value[1])
			}
			name = sym.Value
		default:
			return nil, false, fmt.Errorf("expected parameter name or (Type name), got %T", elem)
		}
		if seen[name] {
			return nil, false, fmt.Errorf("duplicate parameter name '%s'", name)
		}
		seen[name] = true
		normArgs = append(normArgs, name)
		if isSpread {
			hasSpread = true
		}
	}
	return normArgs, hasSpread, nil
}

func parseFnParams(argsNode ast.Node, env *TypeEnv) ([]parsedFnParam, error) {
	vec, ok := argsNode.(*ast.Vector)
	if !ok {
		return nil, typeErr(nodeToken(argsNode, nil), "fn requires a parameter vector, got %T", argsNode)
	}
	seen := make(map[string]bool, len(vec.Value))
	params := make([]parsedFnParam, 0, len(vec.Value))
	for i := 0; i < len(vec.Value); i++ {
		elem := vec.Value[i]
		isSpread := false
		if _, ok := elem.(*ast.Spread); ok {
			if i+1 >= len(vec.Value) {
				return nil, typeErr(elem.GetToken(), "expected a parameter after '..'")
			}
			if i+2 != len(vec.Value) {
				return nil, typeErr(elem.GetToken(), "variadic parameter '..' must be the last parameter")
			}
			isSpread = true
			i++
			elem = vec.Value[i]
		}

		var param parsedFnParam
		param.isVariadic = isSpread
		switch p := elem.(type) {
		case *ast.Symbol:
			param.name = p.Value
			param.tok = p.GetToken()
		case *ast.List:
			if len(p.Value) != 2 {
				return nil, typeErr(nodeToken(p, nil), "typed fn parameter must be (Type name)")
			}
			sym, ok := p.Value[1].(*ast.Symbol)
			if !ok {
				return nil, typeErr(p.Value[1].GetToken(), "expected a parameter name symbol in (Type name), got %T", p.Value[1])
			}
			ta, err := EvalTypeExpr(nil, p.Value[0], env)
			if err != nil {
				return nil, err
			}
			param.name = sym.Value
			param.explicitType = ta
			param.tok = sym.GetToken()
		default:
			return nil, typeErr(nodeToken(elem, nil), "expected parameter name or (Type name) in fn, got %T", elem)
		}

		if seen[param.name] {
			return nil, typeErr(param.tok, "duplicate parameter name '%s'", param.name)
		}
		seen[param.name] = true
		params = append(params, param)
	}
	return params, nil
}

// isAnonymousFnNode checks whether node is an anonymous `(fn ...)` expression,
// unwrapping a single-element indented list wrapper if present.
func isAnonymousFnNode(node ast.Node) (*ast.List, bool) {
	l, ok := node.(*ast.List)
	if !ok || len(l.Value) == 0 {
		return nil, false
	}
	if l.Token.Type == tokens.INDENT && len(l.Value) == 1 {
		if inner, ok := l.Value[0].(*ast.List); ok {
			return isAnonymousFnNode(inner)
		}
	}
	if sym, ok := l.Value[0].(*ast.Symbol); ok && sym.Value == "fn" {
		return l, true
	}
	return nil, false
}

// hasUnannotatedFnParam reports whether an anonymous `(fn [...] ...)` form contains
// at least one parameter without an explicit `(Type name)` annotation.
func hasUnannotatedFnParam(fnForm *ast.List) bool {
	if len(fnForm.Value) < 2 {
		return false
	}
	vec, ok := fnForm.Value[1].(*ast.Vector)
	if !ok {
		return false
	}
	for _, elem := range vec.Value {
		if _, isSpread := elem.(*ast.Spread); isSpread {
			continue
		}
		if _, isBareSym := elem.(*ast.Symbol); isBareSym {
			return true
		}
	}
	return false
}

func extractExpectedFnType(expected ast.TypeAsserter) *ast.FnType {
	if expected == nil {
		return nil
	}
	if fn, ok := expected.(*ast.FnType); ok {
		return fn
	}
	if u, ok := expected.(*ast.Union); ok && u != ast.ExpType {
		var found *ast.FnType
		for _, v := range u.Variants {
			if fn, ok := v.(*ast.FnType); ok {
				if found != nil {
					return nil
				}
				found = fn
			}
		}
		return found
	}
	return nil
}

// checkExprWithExpected checks node with an optional expected type propagated
// bidirectionally into anonymous `fn` forms (including through `do`, `if`, and `match`).
func (c *Checker) checkExprWithExpected(node ast.Node, expected ast.TypeAsserter, env *TypeEnv) (ast.TypeAsserter, error) {
	if node == nil {
		return ast.ANilType, nil
	}
	if expected == nil {
		return c.Check(node, env)
	}

	form, ok := node.(*ast.List)
	if !ok || len(form.Value) == 0 {
		return c.Check(node, env)
	}

	// Unwrap bare single-element indented wrapper (e.g. `(fn [x] (+ x 1))` on an indented line),
	// except dot selectors `(. x msg)` where the INDENT wrapper triggers 0-arg message auto-calling.
	if form.Token.Type == tokens.INDENT && len(form.Value) == 1 {
		if inner, isList := form.Value[0].(*ast.List); isList {
			if _, _, _, isDot := IsDotList(inner); !isDot {
				return c.checkExprWithExpected(inner, expected, env)
			}
		}
	}

	first := ast.Car(form)
	rest := ast.Cdr(form)
	if sym, isSym := first.(*ast.Symbol); isSym {
		switch sym.Value {
		case "fn":
			return c.checkFn(form, first, rest, extractExpectedFnType(expected), nil, env)
		case "do":
			return c.checkDoWithExpected(rest, expected, env)
		case "local":
			return c.checkLocalWithExpected(first, rest, expected, env)
		case "if":
			return c.checkIfWithExpected(first, rest, expected, env)
		case "match":
			return c.checkMatchWithExpected(first, rest, expected, env)
		}
	}
	return c.Check(node, env)
}

func (c *Checker) checkDoWithExpected(rest *ast.List, expected ast.TypeAsserter, env *TypeEnv) (ast.TypeAsserter, error) {
	var last ast.TypeAsserter = ast.ANilType
	for i, exp := range rest.Value {
		var t ast.TypeAsserter
		var err error
		if i == len(rest.Value)-1 {
			t, err = c.checkExprWithExpected(exp, expected, env)
		} else {
			t, err = c.Check(exp, env)
		}
		if err != nil {
			return nil, err
		}
		last = t
	}
	return last, nil
}

func (c *Checker) checkIfWithExpected(first ast.Node, rest *ast.List, expected ast.TypeAsserter, env *TypeEnv) (ast.TypeAsserter, error) {
	if len(rest.Value) < 2 || len(rest.Value) > 3 {
		return nil, typeErr(first.GetToken(), "if requires 2 or 3 arguments")
	}
	if _, err := c.Check(rest.Value[0], env); err != nil {
		return nil, err
	}
	trueType, err := c.checkExprWithExpected(rest.Value[1], expected, env)
	if err != nil {
		return nil, err
	}
	var falseType ast.TypeAsserter = ast.ANilType
	if len(rest.Value) == 3 && rest.Value[2] != nil {
		falseType, err = c.checkExprWithExpected(rest.Value[2], expected, env)
		if err != nil {
			return nil, err
		}
	}
	return ast.CombineTypes(trueType, falseType), nil
}

func (c *Checker) checkFn(form *ast.List, first ast.Node, rest *ast.List, expected *ast.FnType, freshVars map[string]bool, env *TypeEnv) (*ast.FnType, error) {
	if len(rest.Value) < 2 {
		return nil, typeErr(first.GetToken(), "fn requires a parameter vector and body")
	}
	params, err := parseFnParams(rest.Value[0], env)
	if err != nil {
		return nil, err
	}

	var expMin int
	var expVar bool
	var expVarElem ast.TypeAsserter
	if expected != nil {
		expMin, expVar = ast.FnArity(expected)
		if expVar {
			expVarElem = expected.Args[expMin].(*ast.VariadicType).ElementType
		}
	}

	hasFnVar := len(params) > 0 && params[len(params)-1].isVariadic
	fnMin := len(params)
	if hasFnVar {
		fnMin--
	}

	if expected != nil {
		if hasFnVar {
			if expVar && fnMin > expMin {
				return nil, typeErr(first.GetToken(), "fn expects at least %d argument(s), but expected function type accepts %d", fnMin, expMin)
			}
			if !expVar && expMin < fnMin {
				return nil, typeErr(first.GetToken(), "fn expects at least %d argument(s), but expected function type provides %d", fnMin, expMin)
			}
		} else {
			if expVar {
				return nil, typeErr(first.GetToken(), "expected variadic function %s, got non-variadic fn", ast.TypeName(expected))
			}
			if fnMin != expMin {
				return nil, typeErr(first.GetToken(), "fn has %d parameter(s), but expected %s (%d parameter(s))", fnMin, ast.TypeName(expected), expMin)
			}
		}
	}

	fnArgTypes := make([]ast.TypeAsserter, len(params))
	bodyEnv := env.Extend()

	for i, p := range params {
		var expParamType ast.TypeAsserter
		if expected != nil {
			if p.isVariadic {
				if expVar {
					expParamType = expVarElem
				} else if i < expMin {
					expParamType = expected.Args[i]
				}
			} else if i < expMin {
				expParamType = expected.Args[i]
			} else if expVar {
				expParamType = expVarElem
			}
		}

		var resolvedType ast.TypeAsserter
		if p.explicitType != nil {
			resolvedType = p.explicitType
			if expParamType != nil && !containsAnyFreshVar(expParamType, freshVars) {
				if !isAssignableInEnv(expParamType, resolvedType, env) {
					return nil, typeErr(p.tok, "fn parameter '%s': expected %s, got %s",
						p.name, ast.TypeName(expParamType), ast.TypeName(resolvedType))
				}
			}
		} else {
			if expParamType == nil || containsAnyFreshVar(expParamType, freshVars) {
				return nil, typeErr(p.tok, "cannot infer parameter type for '%s' in anonymous fn; annotate parameter like (Int %s) or use fn where a function type is expected",
					p.name, p.name)
			}
			resolvedType = expParamType
		}

		if p.isVariadic {
			fnArgTypes[i] = &ast.VariadicType{Token: p.tok, ElementType: resolvedType}
			bodyEnv.SetReplace(p.name, Binding{Kind: BindValue, Type: &ast.ListType{Token: p.tok, ElementType: resolvedType}})
		} else {
			fnArgTypes[i] = resolvedType
			bodyEnv.SetReplace(p.name, Binding{Kind: BindValue, Type: resolvedType})
		}
	}

	var expectedRet ast.TypeAsserter
	if expected != nil && expected.ReturnType != nil && !containsAnyFreshVar(expected.ReturnType, freshVars) {
		expectedRet = expected.ReturnType
	}

	bodyExprs := ast.Cdr(rest)
	body := ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, bodyExprs)
	bodyType, err := c.checkExprWithExpected(body, expectedRet, bodyEnv)
	if err != nil {
		return nil, err
	}

	fnType := &ast.FnType{
		Token:      first.GetToken(),
		Args:       fnArgTypes,
		ReturnType: bodyType,
	}
	form.SetType(fnType)
	return fnType, nil
}
