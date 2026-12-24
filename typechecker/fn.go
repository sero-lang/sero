package typechecker

import (
	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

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

// hasUnannotatedFnParam reports whether an anonymous `(fn [...] ...)` form takes
// at least one parameter (whose types are always inferred bidirectionally from
// an expected FnType — inline parameter type annotations are not used in sero).
func hasUnannotatedFnParam(fnForm *ast.List) bool {
	if len(fnForm.Value) < 2 {
		return false
	}
	vec, ok := fnForm.Value[1].(*ast.Vector)
	if !ok {
		return false
	}
	return len(vec.Value) > 0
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

// checkExprWithExpected checks and lowers node with an optional expected type propagated
// bidirectionally into anonymous `fn` forms (including through `do`, `let`,
// `if`, `match`, `list`, struct literals, and vector literals).
func (c *Checker) checkExprWithExpected(node ast.Node, expected ast.TypeAsserter, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	if node == nil {
		return nil, ast.ANilType, nil
	}
	if expected == nil {
		return c.Check(node, env)
	}

	switch n := node.(type) {
	case *ast.Struct:
		if err := rejectPendingDoc(env); err != nil {
			return nil, nil, err
		}
		if err := rejectStructFieldDocs(n, "struct value literals"); err != nil {
			return nil, nil, err
		}
		var expStruct *ast.StructType
		switch e := expected.(type) {
		case *ast.StructType:
			if e.Entries != nil {
				expStruct = e
			}
		case *ast.NominalType:
			if e.Def.IsStruct {
				expStruct, _ = e.InstantiatedBody().(*ast.StructType)
			}
		}
		if expStruct == nil {
			return c.Check(node, env)
		}
		entries := make(map[string]*ast.FieldType, len(n.Entries))
		var loweredEntries map[string]*ast.StructField
		for _, k := range sortedStructKeys(n) {
			kv := n.Entries[k]
			var expField ast.TypeAsserter
			if ef, ok := expStruct.Entries[k]; ok {
				expField = ef.Type
			}
			lv, vt, err := c.checkExprWithExpected(kv.Value, expField, env)
			if err != nil {
				return nil, nil, err
			}
			if lv != kv.Value {
				if loweredEntries == nil {
					loweredEntries = make(map[string]*ast.StructField, len(n.Entries))
					for okKey, okVal := range n.Entries {
						loweredEntries[okKey] = okVal
					}
				}
				cp := *kv
				cp.Value = lv
				loweredEntries[k] = &cp
			}
			entries[k] = &ast.FieldType{Field: kv.Key, Type: vt}
		}
		outNode := ast.Node(n)
		if loweredEntries != nil {
			outNode = &ast.Struct{Token: n.Token, Entries: loweredEntries, Type: n.Type}
		}
		c.observeStructLiteralFields(n, expected)
		return outNode, &ast.StructType{Token: n.GetToken(), Entries: entries}, nil

	case *ast.Vector:
		if err := rejectPendingDoc(env); err != nil {
			return nil, nil, err
		}
		elemTypes := make([]ast.TypeAsserter, len(n.Value))
		loweredElems := make([]ast.Node, len(n.Value))
		changed := false
		for i, elem := range n.Value {
			var expElem ast.TypeAsserter
			switch e := expected.(type) {
			case *ast.VecType:
				expElem = e.ElementType
			case *ast.VecLiteralType:
				if i < len(e.ElementType) {
					expElem = e.ElementType[i]
				}
			}
			le, et, err := c.checkExprWithExpected(elem, expElem, env)
			if err != nil {
				return nil, nil, err
			}
			loweredElems[i] = le
			if le != elem {
				changed = true
			}
			elemTypes[i] = et
		}
		outNode := ast.Node(n)
		if changed {
			outNode = &ast.Vector{Token: n.Token, Value: loweredElems, Type: n.Type}
		}
		return outNode, &ast.VecLiteralType{Token: n.GetToken(), ElementType: elemTypes}, nil
	}

	form, ok := node.(*ast.List)
	if !ok || len(form.Value) == 0 {
		return c.Check(node, env)
	}

	// Unwrap bare single-element indented wrapper (e.g. `(fn [x] (+ x 1))`, `[(fn [x] ...)]`,
	// or `{:on_click (fn [s] ...)}` on an indented line), except dot selectors `(. x msg)`
	// where the INDENT wrapper triggers 0-arg message auto-calling.
	if form.Token.Type == tokens.INDENT && len(form.Value) == 1 {
		switch inner := form.Value[0].(type) {
		case *ast.List:
			if _, _, _, isDot := IsDotList(inner); !isDot {
				return c.checkExprWithExpected(inner, expected, env)
			}
		case *ast.Vector, *ast.Struct:
			return c.checkExprWithExpected(inner, expected, env)
		}
	}

	first := ast.Car(form)
	rest := ast.Cdr(form)
	if _, isQuote := first.(*ast.Quote); isQuote {
		return c.Check(node, env)
	}
	if sym, isSym := first.(*ast.Symbol); isSym {
		switch sym.TokenLiteral() {
		case "fn":
			if err := rejectPendingDoc(env); err != nil {
				return nil, nil, err
			}
			return c.checkFn(form, first, rest, extractExpectedFnType(expected), nil, env)
		case "do":
			return c.checkDoWithExpected(form, first, rest, expected, env)
		case "let":
			if err := rejectPendingDoc(env); err != nil {
				return nil, nil, err
			}
			return c.checkLetWithExpected(form, first, rest, expected, env)
		case "if":
			if err := rejectPendingDoc(env); err != nil {
				return nil, nil, err
			}
			return c.checkIfWithExpected(form, first, rest, expected, env)
		case "match":
			if err := rejectPendingDoc(env); err != nil {
				return nil, nil, err
			}
			return c.checkMatchWithExpected(form, first, rest, expected, env)
		case "list":
			if err := rejectPendingDoc(env); err != nil {
				return nil, nil, err
			}
			return c.checkListWithExpected(form, first, rest, expected, env)
		default:
			if ast.IsSpecialForm(sym.TokenLiteral()) {
				return c.Check(node, env)
			}
		}
	}
	if err := rejectPendingDoc(env); err != nil {
		return nil, nil, err
	}
	return c.checkCallWithExpected(form, first, rest, expected, env)
}

func (c *Checker) checkListWithExpected(form *ast.List, first ast.Node, rest *ast.List, expected ast.TypeAsserter, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	if len(rest.Value) == 0 {
		return form, ast.AEmptyListType, nil
	}
	var expElem ast.TypeAsserter
	if lt, ok := expected.(*ast.ListType); ok && lt.ElementType != nil {
		expElem = lt.ElementType
	}
	elemTypes := make([]ast.TypeAsserter, len(rest.Value))
	loweredElems := make([]ast.Node, len(rest.Value))
	for i, elem := range rest.Value {
		le, et, err := c.checkExprWithExpected(elem, expElem, env)
		if err != nil {
			return nil, nil, err
		}
		loweredElems[i] = le
		elemTypes[i] = et
	}
	return rebuildListWithHead(form, first, loweredElems), &ast.ListType{
		Token:       &tokens.Token{Literal: "List"},
		ElementType: ast.CombineTypes(elemTypes...),
	}, nil
}

func (c *Checker) checkDoWithExpected(form *ast.List, first ast.Node, rest *ast.List, expected ast.TypeAsserter, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	var last ast.TypeAsserter = ast.ANilType
	loweredExprs := make([]ast.Node, len(rest.Value))
	for i, exp := range rest.Value {
		var le ast.Node
		var t ast.TypeAsserter
		var err error
		if i == len(rest.Value)-1 {
			le, t, err = c.checkExprWithExpected(exp, expected, env)
		} else {
			le, t, err = c.Check(exp, env)
		}
		if err != nil {
			if c.CollectErrors {
				c.recordError(err)
				env.ClearPendingDoc()
				loweredExprs[i] = exp
				last = ast.AErrorType
				continue
			}
			return nil, nil, err
		}
		loweredExprs[i] = le
		last = t
	}
	return rebuildListWithHead(form, first, loweredExprs), last, nil
}

func (c *Checker) checkIfWithExpected(form *ast.List, first ast.Node, rest *ast.List, expected ast.TypeAsserter, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	if len(rest.Value) < 2 || len(rest.Value) > 3 {
		return nil, nil, typeErr(first.GetToken(), "if requires 2 or 3 arguments")
	}
	loweredCond, condType, err := c.Check(rest.Value[0], env)
	if err != nil {
		if c.CollectErrors {
			c.recordError(err)
			loweredCond = rest.Value[0]
			condType = ast.AErrorType
		} else {
			return nil, nil, err
		}
	}
	if !isAssignableInEnv(condType, ast.ABoolType, env) {
		err := typeErr(nodeToken(rest.Value[0], first.GetToken()), "if condition must be Bool, got %s", ast.TypeName(condType))
		if c.CollectErrors {
			c.recordError(err)
		} else {
			return nil, nil, err
		}
	}
	if len(rest.Value) == 2 || rest.Value[2] == nil {
		loweredTrue, trueType, err := c.checkExprWithExpected(rest.Value[1], ast.ANilType, env)
		if err != nil {
			if c.CollectErrors {
				c.recordError(err)
				loweredTrue = rest.Value[1]
				trueType = ast.AErrorType
			} else {
				return nil, nil, err
			}
		}
		if err := checkNoDanglingDoc(env, "if branch"); err != nil {
			if c.CollectErrors {
				c.recordError(err)
				env.ClearPendingDoc()
			} else {
				return nil, nil, err
			}
		}
		if !isAssignableInEnv(trueType, ast.ANilType, env) {
			err := typeErr(nodeToken(rest.Value[1], first.GetToken()), "1-armed if body must have type Nil, got %s (provide an else branch)", ast.TypeName(trueType))
			if c.CollectErrors {
				c.recordError(err)
			} else {
				return nil, nil, err
			}
		}
		tail := []ast.Node{loweredCond, loweredTrue}
		if len(rest.Value) == 3 {
			tail = append(tail, nil)
		}
		return rebuildListWithHead(form, first, tail), ast.ANilType, nil
	}
	loweredTrue, trueType, err := c.checkExprWithExpected(rest.Value[1], expected, env)
	if err != nil {
		if c.CollectErrors {
			c.recordError(err)
			loweredTrue = rest.Value[1]
			trueType = ast.AErrorType
		} else {
			return nil, nil, err
		}
	}
	if err := checkNoDanglingDoc(env, "if branch"); err != nil {
		if c.CollectErrors {
			c.recordError(err)
			env.ClearPendingDoc()
		} else {
			return nil, nil, err
		}
	}
	loweredFalse, falseType, err := c.checkExprWithExpected(rest.Value[2], expected, env)
	if err != nil {
		if c.CollectErrors {
			c.recordError(err)
			loweredFalse = rest.Value[2]
			falseType = ast.AErrorType
		} else {
			return nil, nil, err
		}
	}
	if err := checkNoDanglingDoc(env, "if branch"); err != nil {
		if c.CollectErrors {
			c.recordError(err)
			env.ClearPendingDoc()
		} else {
			return nil, nil, err
		}
	}
	return rebuildListWithHead(form, first, []ast.Node{loweredCond, loweredTrue, loweredFalse}), ast.CombineTypes(trueType, falseType), nil
}

func (c *Checker) checkFn(form *ast.List, first ast.Node, rest *ast.List, expected *ast.FnType, freshVars map[string]bool, env *TypeEnv) (ast.Node, *ast.FnType, error) {
	if len(rest.Value) < 2 {
		return nil, nil, typeErr(first.GetToken(), "fn requires a parameter vector and body")
	}
	paramPats, _, hasFnVar, err := ast.ParseParamPatterns(rest.Value[0], nil)
	if err != nil {
		return nil, nil, typeErr(nodeToken(rest.Value[0], first.GetToken()), "fn: %v", err)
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

	fnMin := len(paramPats)
	if hasFnVar {
		fnMin--
	}

	if expected != nil {
		if hasFnVar {
			if expVar && fnMin > expMin {
				return nil, nil, typeErr(first.GetToken(), "fn expects at least %d argument(s), but expected function type accepts %d", fnMin, expMin)
			}
			if !expVar && expMin < fnMin {
				return nil, nil, typeErr(first.GetToken(), "fn expects at least %d argument(s), but expected function type provides %d", fnMin, expMin)
			}
		} else {
			if expVar {
				return nil, nil, typeErr(first.GetToken(), "expected variadic function %s, got non-variadic fn", ast.TypeName(expected))
			}
			if fnMin != expMin {
				return nil, nil, typeErr(first.GetToken(), "fn has %d parameter(s), but expected %s (%d parameter(s))", fnMin, ast.TypeName(expected), expMin)
			}
		}
	}

	fnArgTypes := make([]ast.TypeAsserter, len(paramPats))
	bodyEnv := env.Extend()
	bodyEnv.SetScopeID(c.nextScopeID())
	seen := make(map[string]bool, len(paramPats))

	for i, pat := range paramPats {
		isVariadic := hasFnVar && i == len(paramPats)-1
		var expParamType ast.TypeAsserter
		if expected != nil {
			if isVariadic {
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

		if expParamType == nil || (containsAnyFreshVar(expParamType, freshVars) && !allowAmbientParam(expParamType, len(c.ambientFrames) > 0)) {
			return nil, nil, typeErr(nodeToken(pat, first.GetToken()), "cannot infer parameter type for '%s' in anonymous fn; use fn where a function type is expected or define a typed function with 'anno' and 'defn'",
				pat.String())
		}

		var patTargetType ast.TypeAsserter
		if isVariadic {
			fnArgTypes[i] = &ast.VariadicType{Token: nodeToken(pat, first.GetToken()), ElementType: expParamType}
			patTargetType = &ast.ListType{Token: nodeToken(pat, first.GetToken()), ElementType: expParamType}
		} else {
			fnArgTypes[i] = expParamType
			patTargetType = expParamType
		}

		vars, err := checkIrrefutablePattern(pat, patTargetType, env, seen)
		if err != nil {
			return nil, nil, err
		}
		c.observePatternRefs(pat, patTargetType, env)
		for _, bv := range vars {
			bodyEnv.SetReplace(bv.sym.Value, Binding{
				Kind:    BindValue,
				Type:    bv.typ,
				DefTok:  bv.sym.GetToken(),
				ScopeID: bodyEnv.ScopeID(),
			})
			if c.Observer != nil {
				c.observeDef(DefEvent{
					Kind:        DefParam,
					Name:        bv.sym.Value,
					Token:       bv.sym.GetToken(),
					Type:        bv.typ,
					ScopeID:     bodyEnv.ScopeID(),
					IsAnonParam: true,
				})
			}
		}
	}

	var expectedRet ast.TypeAsserter
	if expected != nil && expected.ReturnType != nil && !containsAnyFreshVar(expected.ReturnType, freshVars) {
		expectedRet = expected.ReturnType
	}

	bodyExprs := ast.Cdr(rest)
	body := ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, bodyExprs)
	loweredBody, bodyType, err := c.checkExprWithExpected(body, expectedRet, bodyEnv)
	c.observeScope(first.GetToken(), formLastToken(rest), bodyEnv.ScopeID(), bodyEnv)
	if err != nil {
		return nil, nil, err
	}
	if err := checkNoDanglingDoc(bodyEnv, "block"); err != nil {
		return nil, nil, err
	}

	if len(c.ambientFrames) > 0 {
		for i, a := range fnArgTypes {
			fnArgTypes[i] = c.resolveAmbientType(a)
		}
		bodyType = c.resolveAmbientType(bodyType)
	}

	fnType := &ast.FnType{
		Token:      first.GetToken(),
		Args:       fnArgTypes,
		ReturnType: bodyType,
	}
	loweredExprs := unwrapDoBody(loweredBody, bodyExprs)
	elems := make([]ast.Node, 2+len(loweredExprs))
	elems[0] = first
	elems[1] = rest.Value[0]
	copy(elems[2:], loweredExprs)
	loweredForm := &ast.List{
		Token: form.Token,
		Value: elems,
		Type:  fnType,
	}
	return loweredForm, fnType, nil
}

func allowAmbientParam(t ast.TypeAsserter, hasAmbient bool) bool {
	if !hasAmbient || t == nil {
		return false
	}
	_, isBareTV := t.(*ast.TypeVar)
	return !isBareTV
}
