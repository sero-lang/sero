package typechecker

import (
	"fmt"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

// checkCall type-checks and lowers any non-special-form list: bare indented values/0-arg calls,
// direct dot-selector calls, explicit parameterized type construction, plain/generic
// function calls, protocol calls, struct `:keyword` access, and nominal construction.
// Called by Checker.Check for every list whose head is not a special form.
func (c *Checker) checkCall(form *ast.List, first ast.Node, rest *ast.List, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	return c.checkCallWithExpected(form, first, rest, nil, env)
}

func (c *Checker) checkCallWithExpected(form *ast.List, first ast.Node, rest *ast.List, expected ast.TypeAsserter, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	isBareIndent := form.Token.Type == tokens.INDENT && len(rest.Value) == 0

	// Bare single-element indented line (e.g. `u`, 0-arg `answer`, `os/args`, `u.name`, 0-arg `u.show`, or `42`):
	if isBareIndent {
		if sym, ok := first.(*ast.Symbol); ok {
			if b, mod, memberName, exported, isMod, err := resolveModuleMemberDetail(sym, env); isMod {
				if err != nil {
					return nil, nil, err
				}
				if b.Kind == BindValue {
					c.observeSymbolRef(sym, b, mod, memberName, env)
					var loweredSym ast.Node = sym
					if exported != nil {
						loweredSym = buildModuleMemberResolvedRef(sym.GetToken(), mod, memberName, exported, b.Type)
					}
					if fnType, ok := b.Type.(*ast.FnType); ok && len(fnType.Args) == 0 {
						c.observeCall(CallEvent{
							CallForm:   form,
							CalleeName: sym.Value,
							FnType:     fnType,
							Doc:        mod.Docs[memberName],
							Args:       nil,
						})
						if fnType.IsGeneric() {
							retType, dictArgs, err := c.checkGenericCallWithExpectedDicts(sym.GetToken(), sym.Value, fnType, nil, nil, expected, env)
							if err != nil {
								return nil, nil, err
							}
							return makeCallList(makeExplicitCallToken(form.Token), loweredSym, dictArgs), retType, nil
						}
						return makeCallList(makeExplicitCallToken(form.Token), loweredSym, nil), fnType.ReturnType, nil
					}
					return loweredSym, b.Type, nil
				}
				c.observeSymbolRef(sym, b, mod, memberName, env)
				if b.Kind == BindType {
					if tv, isTV := b.Type.(*ast.TypeVar); isTV {
						return nil, nil, typeErr(sym.GetToken(), "Undeclared symbol %s", tv.Name)
					}
				}
				return form, b.Type, nil
			}
			b, found := env.Get(sym.Value)
			if !found {
				return nil, nil, typeErr(sym.GetToken(), "Undeclared symbol %s", sym.Value)
			}
			c.observeSymbolRef(sym, b, nil, "", env)
			if b.Kind == BindValue {
				// 0-arg non-variadic function on a bare line calls it (e.g. `answer` -> 42).
				if fnType, ok := b.Type.(*ast.FnType); ok && len(fnType.Args) == 0 {
					c.observeCall(CallEvent{
						CallForm:   form,
						CalleeName: sym.Value,
						FnType:     fnType,
						Doc:        b.Doc,
						Args:       nil,
					})
					if fnType.IsGeneric() {
						retType, dictArgs, err := c.checkGenericCallWithExpectedDicts(sym.GetToken(), sym.Value, fnType, nil, nil, expected, env)
						if err != nil {
							return nil, nil, err
						}
						if len(dictArgs) > 0 {
							return makeCallList(makeExplicitCallToken(form.Token), sym, dictArgs), retType, nil
						}
						return form, retType, nil
					}
					return form, fnType.ReturnType, nil
				}
				// Otherwise a single value / non-0-arg function evaluates to itself.
				return form, b.Type, nil
			}
			if b.Kind == BindType {
				if tv, isTV := b.Type.(*ast.TypeVar); isTV {
					return nil, nil, typeErr(sym.GetToken(), "Undeclared symbol %s", tv.Name)
				}
			}
			return form, b.Type, nil
		}
		if _, _, _, isDot := IsDotList(first); isDot {
			loweredDot, t, err := c.Check(first, env)
			if err != nil {
				return nil, nil, err
			}
			if fnType, ok := t.(*ast.FnType); ok && len(fnType.Args) == 0 {
				return c.checkDirectDotCallWithExpected(form, nodeToken(first, form.GetToken()), first.(*ast.List), rest, expected, env)
			}
			return loweredDot, t, nil
		}
		return c.Check(first, env)
	}

	// Explicit call or call with >= 1 argument.
	callName := first.String()
	if fn, ok := first.(*ast.Fn); ok && fn.Name != "" {
		callName = fn.Name
	}
	callTok := nodeToken(first, form.GetToken())

	// Dot-selector call head: `u.greet "hi"`, `(u.show)`, `Printable.show u`, `User.show u`, `m/User.greet u "hi"`.
	if _, _, _, isDot := IsDotList(first); isDot {
		return c.checkDirectDotCallWithExpected(form, callTok, first.(*ast.List), rest, expected, env)
	}

	// Keyword-first struct field access: `(:field s)` (get) and `(:field s val)` (immutable set).
	if kw, ok := first.(*ast.Keyword); ok {
		return c.checkFieldAccess(form, callTok, kw, rest.Value, env)
	}

	// Check if callee is a type, generic nominal def, alias, or protocol symbol (plain or `mod/Name`).
	if sym, ok := first.(*ast.Symbol); ok {
		if b, mod, mem, _, isMod, err := resolveModuleMemberDetail(sym, env); isMod {
			if err != nil {
				if c.Observer != nil && mod != nil {
					c.observeRef(RefEvent{
						Kind:         RefModuleMember,
						Token:        sym.GetToken(),
						Name:         sym.Value,
						TargetModKey: mod.ModuleKey,
						TargetName:   mem,
						TargetNode:   mod,
					})
				}
				return nil, nil, err
			}
			if b.Kind != BindValue {
				c.observeSymbolRef(sym, b, mod, mem, env)
			}
		} else if b, found := env.Get(sym.Value); found && b.Kind != BindValue {
			c.observeSymbolRef(sym, b, nil, "", env)
		}
		b, found, err := resolveNamedBinding(sym, env)
		if err != nil {
			return nil, nil, err
		}
		if !found {
			return nil, nil, typeErr(sym.GetToken(), "Undeclared function %s", sym.Value)
		}
		switch b.Kind {
		case BindType:
			if tv, isTV := b.Type.(*ast.TypeVar); isTV {
				return nil, nil, typeErr(sym.GetToken(), "Undeclared function %s", tv.Name)
			}
			if et, isEnum := b.Type.(*ast.EnumType); isEnum {
				return nil, nil, typeErr(sym.GetToken(), "enum %s cannot be called directly; construct one of its variants instead", et.Def.Name.Value)
			}
			loweredArg, t, err := c.checkTypeConstruction(sym.GetToken(), sym.Value, b.Type, rest, env)
			if err != nil {
				return nil, nil, err
			}
			return rebuildListWithHead(form, first, []ast.Node{loweredArg}), t, nil
		case BindNominalDef:
			loweredArg, t, err := c.checkGenericNominalConstruction(sym, b.Def.(*ast.NominalDef), rest, env)
			if err != nil {
				return nil, nil, err
			}
			return rebuildListWithHead(form, first, []ast.Node{loweredArg}), t, nil
		case BindEnumDef:
			def := b.Def.(*ast.EnumDef)
			return nil, nil, typeErr(sym.GetToken(), "enum %s cannot be called directly; construct one of its variants instead", def.Name.Value)
		case BindAlias:
			al := b.Def.(*ast.TypeAlias)
			if len(al.TypeParams) > 0 {
				return nil, nil, typeErr(sym.GetToken(), "parameterized alias %s cannot be called as a value constructor", sym.Value)
			}
			loweredArg, t, err := c.checkTypeConstruction(sym.GetToken(), sym.Value, al.Resolved, rest, env)
			if err != nil {
				return nil, nil, err
			}
			return rebuildListWithHead(form, first, []ast.Node{loweredArg}), t, nil
		case BindProtocol:
			return nil, nil, typeErr(sym.GetToken(), "cannot construct protocol %s directly", sym.Value)
		case BindModule:
			return nil, nil, typeErr(sym.GetToken(), "module %s is not callable", sym.Value)
		}
	}

	// Explicit parameterized type constructor application, e.g. `((Box Int) {value 42})`,
	// `((m/Box Int) {value 42})`, or `((Chan Job) 100)`.
	if firstList, ok := first.(*ast.List); ok && len(firstList.Value) >= 2 {
		if b, found, err := resolveNamedBinding(firstList.Value[0], env); err != nil {
			return nil, nil, err
		} else if found && (b.Kind == BindNominalDef || b.Kind == BindAlias || (b.Kind == BindType && isUninstantiatedBuiltinGeneric(b.Type))) {
			targetType, err := EvalTypeExpr(nil, firstList, env)
			if err != nil {
				return nil, nil, err
			}
			loweredArg, t, err := c.checkTypeConstruction(callTok, ast.TypeName(targetType), targetType, rest, env)
			if err != nil {
				return nil, nil, err
			}
			return rebuildListWithHead(form, first, []ast.Node{loweredArg}), t, nil
		}
	}

	// Immediately-invoked anonymous fn (including `->` / `->>` inline lambdas):
	// check arguments first so their concrete types flow into the fn's parameter patterns.
	if fnForm, isFn := isAnonymousFnNode(first); isFn && len(fnForm.Value) >= 2 {
		argTypes := make([]ast.TypeAsserter, len(rest.Value))
		loweredArgs := make([]ast.Node, len(rest.Value))
		for i, arg := range rest.Value {
			la, at, err := c.Check(arg, env)
			if err != nil {
				return nil, nil, err
			}
			loweredArgs[i] = la
			argTypes[i] = at
		}
		pats, _, hasSpread, err := ast.ParseParamPatterns(fnForm.Value[1], nil)
		if err != nil {
			return nil, nil, typeErr(nodeToken(fnForm.Value[1], callTok), "fn: %v", err)
		}
		var expFn *ast.FnType
		if hasSpread {
			fixedCount := len(pats) - 1
			if len(argTypes) < fixedCount {
				return nil, nil, typeErr(callTok, "fn: expected at least %d arguments, got %d", fixedCount, len(argTypes))
			}
			expArgs := make([]ast.TypeAsserter, fixedCount+1)
			copy(expArgs[:fixedCount], argTypes[:fixedCount])
			var varElem ast.TypeAsserter
			if len(argTypes) > fixedCount {
				varElem = ast.CombineTypes(argTypes[fixedCount:]...)
			}
			expArgs[fixedCount] = &ast.VariadicType{Token: callTok, ElementType: varElem}
			expFn = &ast.FnType{Token: callTok, Args: expArgs}
		} else {
			expFn = &ast.FnType{Token: callTok, Args: argTypes}
		}
		loweredFn, fnType, err := c.checkFn(fnForm, ast.Car(fnForm), ast.Cdr(fnForm), expFn, nil, env)
		if err != nil {
			return nil, nil, err
		}
		return makeCallList(form.Token, loweredFn, loweredArgs), fnType.ReturnType, nil
	}

	loweredFirst, calleeType, err := c.Check(first, env)
	if err != nil {
		return nil, nil, err
	}
	if ast.IsErrorType(calleeType) {
		for _, arg := range rest.Value {
			_, _, _ = c.Check(arg, env)
		}
		return form, ast.AErrorType, nil
	}
	if c.Observer != nil {
		if fnT, ok := calleeType.(*ast.FnType); ok {
			var doc string
			if sym, isSym := first.(*ast.Symbol); isSym {
				if b, mod, mem, _, isMod, rErr := resolveModuleMemberDetail(sym, env); isMod && rErr == nil {
					_, _, _, doc, _ = targetMetadata(mem, b)
					if doc == "" && mod != nil {
						doc = mod.Docs[mem]
					}
				} else if b, ok := env.Get(sym.Value); ok {
					_, _, _, doc, _ = targetMetadata(sym.Value, b)
				}
			}
			c.observeCall(CallEvent{
				CallForm:   form,
				CalleeName: callName,
				FnType:     fnT,
				Doc:        doc,
				Args:       rest.Value,
			})
		}
	}

	loweredArgs, retType, err := c.checkCallableTypeWithExpected(callTok, callName, calleeType, rest, expected, env)
	if err != nil {
		return nil, nil, err
	}
	return rebuildListWithHead(form, loweredFirst, loweredArgs), retType, nil
}

func (c *Checker) checkCallArgsWithExpected(fnType *ast.FnType, argNodes []ast.Node, env *TypeEnv) ([]ast.Node, []ast.TypeAsserter, error) {
	minArity, isVariadic := ast.FnArity(fnType)
	var varElem ast.TypeAsserter
	if isVariadic {
		varElem = fnType.Args[minArity].(*ast.VariadicType).ElementType
	}
	loweredArgs := make([]ast.Node, len(argNodes))
	argTypes := make([]ast.TypeAsserter, len(argNodes))
	for i, arg := range argNodes {
		var expected ast.TypeAsserter
		if i < minArity {
			expected = fnType.Args[i]
		} else if isVariadic {
			expected = varElem
		}
		la, at, err := c.checkExprWithExpected(arg, expected, env)
		if err != nil {
			return nil, nil, err
		}
		loweredArgs[i] = la
		argTypes[i] = at
	}
	return loweredArgs, argTypes, nil
}

func (c *Checker) checkCallArgsDeferringUnannotatedFns(argNodes []ast.Node, env *TypeEnv) ([]ast.Node, []ast.TypeAsserter, error) {
	loweredArgs := make([]ast.Node, len(argNodes))
	argTypes := make([]ast.TypeAsserter, len(argNodes))
	for i, arg := range argNodes {
		if fnForm, isFn := isAnonymousFnNode(arg); isFn && hasUnannotatedFnParam(fnForm) {
			loweredArgs[i] = arg // deferred until Pass 2 / signature resolution
			argTypes[i] = nil
			continue
		}
		la, at, err := c.Check(arg, env)
		if err != nil {
			return nil, nil, err
		}
		loweredArgs[i] = la
		argTypes[i] = at
	}
	return loweredArgs, argTypes, nil
}

func (c *Checker) checkTypeConstruction(tok *tokens.Token, name string, targetType ast.TypeAsserter, rest *ast.List, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	if len(rest.Value) != 1 {
		return nil, nil, typeErr(tok, "%s: type constructor expects 1 argument, got %d", name, len(rest.Value))
	}

	// Built-in dynamic AST constructors on existing types:
	//   (Symbol s)     accepts Symbol or Str
	//   (Keyword s)    accepts Keyword or Str
	//   (Struct pairs) accepts Struct or (List [Keyword Expr])
	if targetType == ast.ASymbolType || targetType == ast.AKeywordType {
		loweredArg, argType, err := c.Check(rest.Value[0], env)
		if err != nil {
			return nil, nil, err
		}
		if isAssignableInEnv(argType, targetType, env) || isAssignableInEnv(argType, ast.AStrType, env) {
			return loweredArg, targetType, nil
		}
		return nil, nil, typeErr(nodeToken(rest.Value[0], tok), "%s: cannot construct %s from %s (expected %s or Str)",
			name, ast.TypeName(targetType), ast.TypeName(argType), ast.TypeName(targetType))
	}
	if targetType == ast.AAnyStructType {
		pairType := &ast.VecLiteralType{
			Token:       tok,
			ElementType: []ast.TypeAsserter{ast.AKeywordType, ast.ExpType},
		}
		entriesListType := &ast.ListType{Token: tok, ElementType: pairType}
		loweredArg, argType, err := c.Check(rest.Value[0], env)
		if err != nil {
			return nil, nil, err
		}
		if isAssignableInEnv(argType, ast.AAnyStructType, env) || isAssignableInEnv(argType, entriesListType, env) {
			return loweredArg, ast.AAnyStructType, nil
		}
		return nil, nil, typeErr(nodeToken(rest.Value[0], tok), "%s: cannot construct %s from %s (expected Struct or (List [Keyword Expr]))",
			name, ast.TypeName(targetType), ast.TypeName(argType))
	}
	if ct, ok := targetType.(*ast.ChanType); ok {
		if ct.ElementType == nil {
			return nil, nil, typeErr(tok, "generic type Chan expects 1 type argument, e.g. ((Chan Int) 10)")
		}
		loweredArg, argType, err := c.Check(rest.Value[0], env)
		if err != nil {
			return nil, nil, err
		}
		if !isAssignableInEnv(argType, ast.AIntType, env) {
			return nil, nil, typeErr(nodeToken(rest.Value[0], tok), "%s: channel capacity must be Int, got %s", name, ast.TypeName(argType))
		}
		return loweredArg, ct, nil
	}
	switch targetType.(type) {
	case *ast.ScopeType:
		return nil, nil, typeErr(tok, "cannot construct %s directly; obtain one from with_scope", ast.TypeName(targetType))
	case *ast.TaskType:
		return nil, nil, typeErr(tok, "cannot construct %s directly; spawn a task on a Scope", ast.TypeName(targetType))
	case *ast.SelectCaseType:
		return nil, nil, typeErr(tok, "cannot construct %s directly; use on_recv, on_send, or on_after", ast.TypeName(targetType))
	}

	var expectedArg ast.TypeAsserter = targetType
	if nt, ok := targetType.(*ast.NominalType); ok {
		expectedArg = nt.InstantiatedBody()
	}
	loweredArg, argType, err := c.checkExprWithExpected(rest.Value[0], expectedArg, env)
	if err != nil {
		return nil, nil, err
	}

	if nt, ok := targetType.(*ast.NominalType); ok {
		if sLit, isStruct := rest.Value[0].(*ast.Struct); isStruct {
			c.observeStructLiteralFields(sLit, nt)
		}
		body := nt.InstantiatedBody()
		if nt.Def.IsStruct {
			st, ok := body.(*ast.StructType)
			if !ok {
				return nil, nil, typeErr(tok, "internal error: struct %s has non-struct body", nt.Def.Name.Value)
			}
			actStruct, ok := argType.(*ast.StructType)
			if !ok || actStruct.Entries == nil {
				return nil, nil, typeErr(nodeToken(rest.Value[0], tok), "%s: cannot construct %s from %s (expected %s)",
					name, ast.TypeName(targetType), ast.TypeName(argType), ast.TypeName(st))
			}
			for fieldName, actField := range actStruct.Entries {
				expField, exists := st.Entries[fieldName]
				if !exists {
					return nil, nil, typeErr(nodeToken(rest.Value[0], tok), "%s: unknown field %s on %s", name, fieldName, ast.TypeName(targetType))
				}
				if !isAssignableInEnv(actField.Type, expField.Type, env) {
					return nil, nil, typeErr(nodeToken(rest.Value[0], tok), "%s: field %s: expected %s, got %s",
						name, fieldName, ast.TypeName(expField.Type), ast.TypeName(actField.Type))
				}
			}
			for fieldName, expField := range st.Entries {
				if _, provided := actStruct.Entries[fieldName]; !provided {
					if ast.NeedsExplicitInit(expField.Type) {
						return nil, nil, typeErr(nodeToken(rest.Value[0], tok), "%s: missing required field %s (type %s has no default value)",
							name, fieldName, ast.TypeName(expField.Type))
					}
				}
			}
			return loweredArg, targetType, nil
		}
		if !isAssignableInEnv(argType, body, env) {
			return nil, nil, typeErr(nodeToken(rest.Value[0], tok), "%s: cannot construct %s from %s (expected %s)",
				name, ast.TypeName(targetType), ast.TypeName(argType), ast.TypeName(body))
		}
		return loweredArg, targetType, nil
	}

	if !isAssignableInEnv(argType, targetType, env) {
		return nil, nil, typeErr(nodeToken(rest.Value[0], tok), "%s: cannot construct %s from %s (expected %s)",
			name, ast.TypeName(targetType), ast.TypeName(argType), ast.TypeName(targetType))
	}
	return loweredArg, targetType, nil
}

func (c *Checker) checkGenericNominalConstruction(sym *ast.Symbol, def *ast.NominalDef, rest *ast.List, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	if len(rest.Value) != 1 {
		return nil, nil, typeErr(sym.GetToken(), "%s: type constructor expects 1 argument, got %d", sym.Value, len(rest.Value))
	}
	loweredArg, argType, err := c.Check(rest.Value[0], env)
	if err != nil {
		return nil, nil, err
	}

	subst := make(map[string]ast.TypeAsserter, len(def.TypeParams))
	freshVars := make(map[string]bool, len(def.TypeParams))
	freshNames := make([]string, len(def.TypeParams))
	paramSubst := make(map[string]ast.TypeAsserter, len(def.TypeParams))
	for i, tp := range def.TypeParams {
		fn := fmt.Sprintf("$%s#%d", tp, c.freshVarID())
		freshNames[i] = fn
		freshVars[fn] = true
		paramSubst[tp] = &ast.TypeVar{Name: fn}
	}
	instBody := ast.SubstituteType(def.Body, paramSubst)
	emptyVars := make(map[string]bool)

	if def.IsStruct {
		patStruct, ok := instBody.(*ast.StructType)
		if !ok {
			return nil, nil, typeErr(sym.GetToken(), "internal error: struct %s has non-struct body", def.Name.Value)
		}
		actStruct, ok := argType.(*ast.StructType)
		if !ok || actStruct.Entries == nil {
			return nil, nil, typeErr(nodeToken(rest.Value[0], sym.GetToken()), "%s: expected a struct literal, got %s", sym.Value, ast.TypeName(argType))
		}
		rawStruct := def.Body.(*ast.StructType)
		for fieldName, actField := range actStruct.Entries {
			patField, exists := patStruct.Entries[fieldName]
			if !exists {
				return nil, nil, typeErr(nodeToken(rest.Value[0], sym.GetToken()), "%s: unknown field %s", sym.Value, fieldName)
			}
			if err := c.unify(patField.Type, actField.Type, subst, freshVars, emptyVars, env); err != nil {
				return nil, nil, typeErr(nodeToken(rest.Value[0], sym.GetToken()), "%s: field %s: %v", sym.Value, fieldName, err)
			}
		}
		for fieldName, rawField := range rawStruct.Entries {
			if _, provided := actStruct.Entries[fieldName]; !provided {
				if ast.NeedsExplicitInit(rawField.Type) {
					return nil, nil, typeErr(nodeToken(rest.Value[0], sym.GetToken()),
						"%s: missing required field %s (type %s has no default value)",
						sym.Value, fieldName, ast.TypeName(rawField.Type))
				}
				if ast.HasErasedTypeVarZeroDependency(rawField.Type) {
					return nil, nil, typeErr(nodeToken(rest.Value[0], sym.GetToken()),
						"%s: omitted field %s depends on a generic type parameter; provide %s or specify explicit type arguments, e.g. ((%s ...) {...})",
						sym.Value, fieldName, fieldName, sym.Value)
				}
			}
		}
	} else {
		if err := c.unify(instBody, argType, subst, freshVars, emptyVars, env); err != nil {
			return nil, nil, typeErr(nodeToken(rest.Value[0], sym.GetToken()), "%s: cannot construct %s from %s: %v",
				sym.Value, def.Name.Value, ast.TypeName(argType), err)
		}
	}

	resolveSubstTransitive(subst)
	inferredArgs := make([]ast.TypeAsserter, len(def.TypeParams))
	for i, fn := range freshNames {
		bound, ok := subst[fn]
		if !ok || containsAnyFreshVar(bound, freshVars) {
			return nil, nil, typeErr(sym.GetToken(),
				"%s: cannot infer type parameter '%s'; specify type arguments explicitly, e.g. ((%s ...) ...)",
				sym.Value, def.TypeParams[i], sym.Value)
		}
		inferredArgs[i] = bound
	}
	return loweredArg, &ast.NominalType{
		Token:    sym.GetToken(),
		Def:      def,
		TypeArgs: inferredArgs,
	}, nil
}

// checkCallArgs validates argument count and per-argument assignability against a
// concrete (monomorphic or already-instantiated) FnType, including trailing variadic params.
func (c *Checker) checkCallArgs(callTok *tokens.Token, fnName string, fnType *ast.FnType, argNodes []ast.Node, argTypes []ast.TypeAsserter, env *TypeEnv) error {
	minArity, isVariadic := ast.FnArity(fnType)
	if isVariadic {
		if len(argTypes) < minArity {
			return typeErr(callTok, "%s: expected at least %d arguments, got %d", fnName, minArity, len(argTypes))
		}
	} else {
		if len(argTypes) != minArity {
			return typeErr(callTok, "%s: expected %d arguments, got %d", fnName, minArity, len(argTypes))
		}
	}

	var varElem ast.TypeAsserter
	if isVariadic {
		varElem = fnType.Args[minArity].(*ast.VariadicType).ElementType
	}
	for i, argType := range argTypes {
		expected := varElem
		if i < minArity {
			expected = fnType.Args[i]
		}
		if len(c.ambientFrames) > 0 {
			argType = c.resolveAmbientType(argType)
		}
		if !isAssignableInEnv(argType, expected, env) {
			if c.hasUnboundAmbientFresh(argType) && c.unifyWithAmbient(expected, argType, env) {
				continue
			}
			return typeErr(argToken(argNodes, i, callTok), "%s: argument %d: expected %s, got %s",
				fnName, i+1, ast.TypeName(expected), ast.TypeName(argType))
		}
	}
	return nil
}
