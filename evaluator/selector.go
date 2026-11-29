package evaluator

import (
	"fmt"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
	"github.com/sero-lang/lm/typechecker"
)

// resolveRuntimeNamed resolves either a plain symbol or a module-qualified selector `mod.Name`.
func resolveRuntimeNamed(node ast.Node, env *ast.Environment) (ast.Node, bool, error) {
	if target, member, _, ok := typechecker.IsDotList(node); ok {
		if modSym, isSym := target.(*ast.Symbol); isSym {
			if raw, exists := env.Get(modSym.Value); exists {
				if mod, isMod := raw.(*ast.Module); isMod {
					exported, found := mod.Exports[member.Value]
					if !found {
						return nil, false, &EvalError{
							Token:    member.GetToken(),
							ErrorMsg: fmt.Sprintf("module %s does not export '%s'", mod.String(), member.Value),
						}
					}
					return exported, true, nil
				}
			}
		}
		return nil, false, nil
	}
	if sym, ok := node.(*ast.Symbol); ok {
		val, exists := env.Get(sym.Value)
		return val, exists, nil
	}
	return nil, false, nil
}

func evalInherentImpl(first ast.Node, rest *ast.List, env *ast.Environment) (ast.Node, error) {
	directTypeEnv := typechecker.FromEnvDirect(env)
	def, targetType, typeParams, err := typechecker.ParseInherentImplTarget(rest.Value[0], directTypeEnv)
	if err != nil {
		return nil, err
	}
	clauses := rest.Value[1:]
	if len(clauses) == 0 {
		return nil, &EvalError{
			Token:    first.GetToken(),
			ErrorMsg: fmt.Sprintf("impl %s requires at least one message definition", def.Name.Value),
		}
	}

	implScopeEnv := directTypeEnv
	if len(typeParams) > 0 {
		implScopeEnv = directTypeEnv.Extend()
		for i, tp := range typeParams {
			tv := targetType.TypeArgs[i]
			tvNode, _ := tv.(ast.Node)
			implScopeEnv.SetReplace(tp, typechecker.Binding{Kind: typechecker.BindType, Type: tv, Def: tvNode})
		}
	}

	annos := make(map[string]*ast.FnType)
	var staged []*ast.InherentMethod

	for _, clause := range clauses {
		clauseList, ok := clause.(*ast.List)
		if !ok || len(clauseList.Value) == 0 {
			return nil, &EvalError{
				Token:    clause.GetToken(),
				ErrorMsg: fmt.Sprintf("impl %s clauses must be (anno ...) and (msg name [args...] body...)", def.Name.Value),
			}
		}
		switch ast.Car(clauseList).TokenLiteral() {
		case "anno":
			nameSym, _, callSig, err := typechecker.EvalInherentMethodAnno(clauseList, typeParams, targetType, implScopeEnv)
			if err != nil {
				return nil, err
			}
			annos[nameSym.Value] = callSig

		case "msg":
			if len(clauseList.Value) < 4 {
				return nil, &EvalError{
					Token:    clauseList.GetToken(),
					ErrorMsg: fmt.Sprintf("impl %s msg requires (msg name [args...] body...)", def.Name.Value),
				}
			}
			msgRest := ast.Cdr(clauseList)
			nameSym, ok := msgRest.Value[0].(*ast.Symbol)
			if !ok {
				return nil, &EvalError{
					Token:    msgRest.Value[0].GetToken(),
					ErrorMsg: fmt.Sprintf("expected a symbol for message name in impl, got %T", msgRest.Value[0]),
				}
			}
			callSig, hasAnno := annos[nameSym.Value]
			if !hasAnno {
				return nil, &EvalError{
					Token:    nameSym.GetToken(),
					ErrorMsg: fmt.Sprintf("Undeclared message %s.%s, define its type first using 'anno'", def.Name.Value, nameSym.Value),
				}
			}
			delete(annos, nameSym.Value)

			argsNode := msgRest.Value[1]
			normArgs, hasSpread, err := ast.ParseDefnParams(argsNode, callSig)
			if err != nil {
				return nil, &EvalError{
					Token:    argsNode.GetToken(),
					ErrorMsg: fmt.Sprintf("impl %s.%s: %v", def.Name.Value, nameSym.Value, err),
				}
			}
			fnNode := &ast.Fn{
				Token:     clauseList.GetToken(),
				Name:      nameSym.Value,
				Args:      argsNode,
				Body:      ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, ast.Cdr(ast.Cdr(msgRest))),
				Env:       env,
				Type:      callSig,
				NormArgs:  normArgs,
				HasSpread: hasSpread,
			}
			staged = append(staged, &ast.InherentMethod{
				Token:      clauseList.GetToken(),
				Name:       nameSym.Value,
				TypeParams: append([]string(nil), typeParams...),
				Fn:         fnNode,
				Sig:        callSig,
			})

		default:
			return nil, &EvalError{
				Token:    clauseList.GetToken(),
				ErrorMsg: fmt.Sprintf("impl %s clauses must be (anno ...) and (msg name [args...] body...)", def.Name.Value),
			}
		}
	}

	for _, m := range staged {
		def.RegisterMethod(m)
	}
	return &ast.Nil{Token: &tokens.Token{Type: tokens.NIL, Literal: tokens.NIL}, Type: ast.ANilType}, nil
}

func lookupRuntimeStructField(owner ast.Node, fieldName string) (ast.Node, bool) {
	switch v := owner.(type) {
	case *ast.Struct:
		if entry, ok := v.Entries[fieldName]; ok {
			return entry.Value, true
		}
	case *ast.NominalValue:
		if v.Def != nil && v.Def.IsStruct {
			if s, ok := v.Value.(*ast.Struct); ok {
				if entry, exists := s.Entries[fieldName]; exists {
					return entry.Value, true
				}
			}
		}
	}
	return nil, false
}

func runtimeStructOf(owner ast.Node) (*ast.Struct, bool) {
	switch v := owner.(type) {
	case *ast.Struct:
		return v, true
	case *ast.NominalValue:
		if v.Def != nil && v.Def.IsStruct {
			s, ok := v.Value.(*ast.Struct)
			return s, ok
		}
	}
	return nil, false
}

func collectRuntimeProtocolFns(recv ast.Node, methodName string, env *ast.Environment) []*ast.ProtocolFn {
	seen := make(map[*ast.ProtocolFn]bool)
	var out []*ast.ProtocolFn
	add := func(pf *ast.ProtocolFn) {
		if pf != nil && !seen[pf] {
			seen[pf] = true
			out = append(out, pf)
		}
	}
	if nv, ok := recv.(*ast.NominalValue); ok && nv.Def != nil {
		for _, pf := range nv.Def.ProtocolMethods[methodName] {
			add(pf)
		}
	}
	for _, proto := range env.AllProtocols() {
		if pf, ok := proto.Fns[methodName]; ok {
			add(pf)
		}
	}
	return out
}

func runtimeProtocolFnMatchesArg0(pf *ast.ProtocolFn, recv ast.Node) bool {
	if pf == nil || len(pf.Spec.DispatchIndices) == 0 {
		return false
	}
	for _, impl := range pf.AllImpls {
		if len(impl.DispatchTypes) > 0 && ast.MatchesValue(impl.DispatchTypes[0], recv) {
			return true
		}
	}
	return false
}

func runtimeProtocolFnMatchesType(pf *ast.ProtocolFn, t ast.TypeAsserter) bool {
	if pf == nil || len(pf.Spec.DispatchIndices) == 0 {
		return false
	}
	for _, impl := range pf.AllImpls {
		if len(impl.DispatchTypes) > 0 && ast.MatchesDispatchPattern(t, impl.DispatchTypes[0]) {
			return true
		}
	}
	return false
}

// evalDot evaluates a dot selector expression `(. target member)` in value position.
func evalDot(form *ast.List, first ast.Node, rest *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	if len(rest.Value) != 2 {
		return nil, &EvalError{Token: first.GetToken(), ErrorMsg: "'.' selector requires a target and a member name"}
	}
	memberSym, ok := rest.Value[1].(*ast.Symbol)
	if !ok {
		return nil, &EvalError{Token: rest.Value[1].GetToken(), ErrorMsg: fmt.Sprintf("expected a symbol for member name after '.', got %T", rest.Value[1])}
	}
	dotTok := nodeToken(first, form.GetToken())

	// 1. Module member access (`m.User`, `m.add`, `m.val`).
	if exported, isMod, err := resolveRuntimeNamed(form, env); err != nil {
		return nil, err
	} else if isMod {
		return exported, nil
	}

	// 2. Type or Protocol unbound message expression (`User.show`, `User.greet`, `Box.get`, `Int.show`, `Printable.show`).
	target := rest.Value[0]
	if named, found, err := resolveRuntimeNamed(target, env); err != nil {
		return nil, err
	} else if found {
		switch n := named.(type) {
		case *ast.Protocol:
			pf, exists := n.Fns[memberSym.Value]
			if !exists {
				return nil, &EvalError{Token: memberSym.GetToken(), ErrorMsg: fmt.Sprintf("protocol %s has no message '%s'", n.Name.Value, memberSym.Value)}
			}
			return pf, nil

		case *ast.NominalDef:
			if m, exists := n.Methods[memberSym.Value]; exists {
				return m.Fn, nil
			}
			pfs := n.ProtocolMethods[memberSym.Value]
			if len(pfs) == 1 {
				return pfs[0], nil
			}
			if len(pfs) > 1 {
				return nil, &EvalError{Token: memberSym.GetToken(), ErrorMsg: fmt.Sprintf("ambiguous message '%s' on type %s; qualify with Protocol.%s", memberSym.Value, n.Name.Value, memberSym.Value)}
			}
			return nil, &EvalError{Token: memberSym.GetToken(), ErrorMsg: fmt.Sprintf("type %s has no message '%s'", n.Name.Value, memberSym.Value)}

		case *ast.NominalType:
			if m, exists := n.Def.Methods[memberSym.Value]; exists {
				return m.Fn, nil
			}
			return resolveRuntimeTypeProtocolFn(dotTok, n, n.Def, memberSym.Value, env)

		case *ast.TypeAlias:
			if n.Resolved != nil {
				if nt, ok := n.Resolved.(*ast.NominalType); ok {
					if m, exists := nt.Def.Methods[memberSym.Value]; exists {
						return m.Fn, nil
					}
					return resolveRuntimeTypeProtocolFn(dotTok, nt, nt.Def, memberSym.Value, env)
				}
				return resolveRuntimeTypeProtocolFn(dotTok, n.Resolved, nil, memberSym.Value, env)
			}

		default:
			if ta, isTA := named.(ast.TypeAsserter); isTA {
				return resolveRuntimeTypeProtocolFn(dotTok, ta, nil, memberSym.Value, env)
			}
		}
	}

	// 3. Value receiver (`u.name`, `u.greet`, `u.show`, `1.=`, `(get_user 1).name`).
	recv, err := evalRuntime(target, env, module)
	if err != nil {
		return nil, err
	}

	// 3a. Struct field read.
	if val, isField := lookupRuntimeStructField(recv, memberSym.Value); isField {
		return val, nil
	}

	// 3b. Inherent method bound to receiver.
	if nv, ok := recv.(*ast.NominalValue); ok && nv.Def != nil {
		if m, exists := nv.Def.Methods[memberSym.Value]; exists {
			sig := m.Sig
			if nv.Type != nil {
				sig = typechecker.InstantiateInherentMethodSig(m, nv.Type)
			}
			return &ast.BoundMethod{
				Token:    dotTok,
				Name:     memberSym.Value,
				Receiver: nv,
				Fn:       m.Fn,
				Type:     ast.StripReceiverFnType(sig),
			}, nil
		}
	}

	// 3c. Protocol message bound to receiver.
	candidates := collectRuntimeProtocolFns(recv, memberSym.Value, env)
	var matched []*ast.ProtocolFn
	for _, pf := range candidates {
		if runtimeProtocolFnMatchesArg0(pf, recv) {
			matched = append(matched, pf)
		}
	}
	if len(matched) == 0 {
		return nil, &EvalError{
			Token:    memberSym.GetToken(),
			ErrorMsg: fmt.Sprintf("%s has no field or message '%s'", ast.DescribeValueType(recv), memberSym.Value),
		}
	}
	if len(matched) > 1 {
		return nil, &EvalError{
			Token:    memberSym.GetToken(),
			ErrorMsg: fmt.Sprintf("ambiguous message '%s' on %s; qualify with Protocol.%s", memberSym.Value, ast.DescribeValueType(recv), memberSym.Value),
		}
	}

	pf := matched[0]
	var boundType *ast.FnType
	if impl, err := pf.Dispatch([]ast.Node{recv}); err == nil && impl.Sig != nil {
		boundType = ast.StripReceiverFnType(impl.Sig)
	} else {
		for _, impl := range pf.AllImpls {
			if len(impl.DispatchTypes) > 0 && ast.MatchesValue(impl.DispatchTypes[0], recv) && impl.Sig != nil {
				boundType = ast.StripReceiverFnType(impl.Sig)
				break
			}
		}
	}
	return &ast.BoundMethod{
		Token:      dotTok,
		Name:       memberSym.Value,
		Receiver:   recv,
		ProtocolFn: pf,
		Type:       boundType,
	}, nil
}

func resolveRuntimeTypeProtocolFn(tok *tokens.Token, targetType ast.TypeAsserter, def *ast.NominalDef, methodName string, env *ast.Environment) (ast.Node, error) {
	seen := make(map[*ast.ProtocolFn]bool)
	var matched []*ast.ProtocolFn
	check := func(pf *ast.ProtocolFn) {
		if pf == nil || seen[pf] {
			return
		}
		seen[pf] = true
		if runtimeProtocolFnMatchesType(pf, targetType) {
			matched = append(matched, pf)
		}
	}
	if def != nil {
		for _, pf := range def.ProtocolMethods[methodName] {
			check(pf)
		}
	}
	for _, proto := range env.AllProtocols() {
		if pf, ok := proto.Fns[methodName]; ok {
			check(pf)
		}
	}
	if len(matched) == 0 {
		return nil, &EvalError{Token: tok, ErrorMsg: fmt.Sprintf("type %s has no message '%s'", ast.TypeName(targetType), methodName)}
	}
	if len(matched) > 1 {
		return nil, &EvalError{Token: tok, ErrorMsg: fmt.Sprintf("ambiguous message '%s' on type %s; qualify with Protocol.%s", methodName, ast.TypeName(targetType), methodName)}
	}
	return matched[0], nil
}

// applyDirectDotCall executes `((. target member) args...)` directly without allocating
// an intermediate BoundMethod when invoking a message immediately.
func applyDirectDotCall(dotForm *ast.List, params *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	target, memberSym, dotTok, _ := typechecker.IsDotList(dotForm)

	// 1. Module call (`m.User {...}`, `m.add 1 2`).
	if exported, isMod, err := resolveRuntimeNamed(dotForm, env); err != nil {
		return nil, err
	} else if isMod {
		return applyResolved(exported, dotTok, params, env, module)
	}

	// 2. Type or Protocol unbound message call (`Printable.show u`, `User.greet u "hi"`, `Box.get b`).
	if named, found, err := resolveRuntimeNamed(target, env); err != nil {
		return nil, err
	} else if found {
		switch named.(type) {
		case *ast.Protocol, *ast.NominalDef, *ast.NominalType, *ast.TypeAlias, ast.TypeAsserter:
			callee, err := evalDot(dotForm, dotForm.Value[0], ast.Cdr(dotForm), env, module)
			if err != nil {
				return nil, err
			}
			return applyResolved(callee, dotTok, params, env, module)
		}
	}

	// 3. Value receiver call (`u.greet "hi"`, `u.show`, `1.= 2`, `btn.on_click "ok"`).
	recv, err := evalRuntime(target, env, module)
	if err != nil {
		return nil, err
	}

	// 3a. Struct field holding a callable (`btn.on_click "ok"`).
	if fieldVal, isField := lookupRuntimeStructField(recv, memberSym.Value); isField {
		return applyResolved(fieldVal, dotTok, params, env, module)
	}

	evaledParams, err := evalParams(params, env)
	if err != nil {
		return nil, err
	}
	allArgs := make([]ast.Node, 1+len(evaledParams.Value))
	allArgs[0] = recv
	copy(allArgs[1:], evaledParams.Value)

	// 3b. Inherent method fast path.
	if nv, ok := recv.(*ast.NominalValue); ok && nv.Def != nil {
		if m, exists := nv.Def.Methods[memberSym.Value]; exists {
			return applyFn(m.Fn, allArgs, dotTok, env)
		}
	}

	// 3c. Protocol message fast path.
	candidates := collectRuntimeProtocolFns(recv, memberSym.Value, env)
	var matched []*ast.ProtocolFn
	for _, pf := range candidates {
		if runtimeProtocolFnMatchesArg0(pf, recv) {
			matched = append(matched, pf)
		}
	}
	if len(matched) == 0 {
		return nil, &EvalError{
			Token:    memberSym.GetToken(),
			ErrorMsg: fmt.Sprintf("%s has no field or message '%s'", ast.DescribeValueType(recv), memberSym.Value),
		}
	}
	if len(matched) > 1 {
		return nil, &EvalError{
			Token:    memberSym.GetToken(),
			ErrorMsg: fmt.Sprintf("ambiguous message '%s' on %s; qualify with Protocol.%s", memberSym.Value, ast.DescribeValueType(recv), memberSym.Value),
		}
	}
	return applyProtocolFn(matched[0], allArgs, dotTok, env)
}

func applyBoundMethod(bm *ast.BoundMethod, evaledArgs []ast.Node, callTok *tokens.Token, env *ast.Environment) (ast.Node, error) {
	allArgs := make([]ast.Node, 1+len(evaledArgs))
	allArgs[0] = bm.Receiver
	copy(allArgs[1:], evaledArgs)
	if bm.Fn != nil {
		return applyFn(bm.Fn, allArgs, callTok, env)
	}
	if bm.ProtocolFn != nil {
		return applyProtocolFn(bm.ProtocolFn, allArgs, callTok, env)
	}
	return nil, &EvalError{Token: callTok, ErrorMsg: fmt.Sprintf("bound message %s has no target implementation", bm.Name)}
}

func evalSet(first ast.Node, rest *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	if len(rest.Value) != 2 {
		return nil, &EvalError{Token: first.GetToken(), ErrorMsg: "set requires a struct field target and a value"}
	}
	targetExpr, fieldSym, _, ok := typechecker.IsDotList(rest.Value[0])
	if !ok {
		return nil, &EvalError{Token: rest.Value[0].GetToken(), ErrorMsg: "set target must be a struct field selector (e.g. u.name)"}
	}
	owner, err := evalRuntime(targetExpr, env, module)
	if err != nil {
		return nil, err
	}
	s, isStruct := runtimeStructOf(owner)
	if !isStruct {
		return nil, &EvalError{Token: targetExpr.GetToken(), ErrorMsg: fmt.Sprintf("set target must be a struct, got %s", ast.DescribeValueType(owner))}
	}
	val, err := evalRuntime(rest.Value[1], env, module)
	if err != nil {
		return nil, err
	}
	entry, exists := s.Entries[fieldSym.Value]
	if !exists {
		return nil, &EvalError{Token: fieldSym.GetToken(), ErrorMsg: fmt.Sprintf("field %s does not exist", fieldSym.Value)}
	}
	entry.Value = val
	return &ast.Nil{Token: &tokens.Token{Type: tokens.NIL, Literal: tokens.NIL}, Type: ast.ANilType}, nil
}
