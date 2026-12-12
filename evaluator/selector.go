package evaluator

import (
	"fmt"
	"strings"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
	"github.com/sero-lang/lm/typechecker"
)

// resolveRuntimeModuleMember resolves `<module>/<member>` (e.g. `os/args`, `m/User`, `core/os/args`)
// when `<module>` is bound to an *ast.Module in env.
// Returns (exported, true, err) if node is a module-qualified symbol, or (nil, false, nil) otherwise.
func resolveRuntimeModuleMember(node ast.Node, env *ast.Environment) (ast.Node, bool, error) {
	sym, isSym := node.(*ast.Symbol)
	if !isSym {
		return nil, false, nil
	}
	idx := strings.LastIndexByte(sym.Value, '/')
	if idx <= 0 || idx >= len(sym.Value)-1 {
		return nil, false, nil
	}
	modName := sym.Value[:idx]
	memberName := sym.Value[idx+1:]
	raw, exists := env.Get(modName)
	if !exists {
		return nil, false, nil
	}
	mod, isMod := raw.(*ast.Module)
	if !isMod {
		return nil, false, nil
	}
	exported, found := mod.Exports[memberName]
	if !found {
		return nil, true, &EvalError{
			Token:    sym.GetToken(),
			ErrorMsg: fmt.Sprintf("module %s does not export '%s'", mod.String(), memberName),
		}
	}
	return exported, true, nil
}

// resolveRuntimeNamed resolves either a module-qualified symbol `mod/Name` or a plain symbol `Name`.
func resolveRuntimeNamed(node ast.Node, env *ast.Environment) (ast.Node, bool, error) {
	if exported, isMod, err := resolveRuntimeModuleMember(node, env); isMod {
		return exported, err == nil, err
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
	defName := def.DefName().Value
	clauses := rest.Value[1:]
	if len(clauses) == 0 {
		return nil, &EvalError{
			Token:    first.GetToken(),
			ErrorMsg: fmt.Sprintf("impl %s requires at least one message definition", defName),
		}
	}

	var targetTypeArgs []ast.TypeAsserter
	switch tt := targetType.(type) {
	case *ast.NominalType:
		targetTypeArgs = tt.TypeArgs
	case *ast.EnumType:
		targetTypeArgs = tt.TypeArgs
	}

	implScopeEnv := directTypeEnv
	if len(typeParams) > 0 {
		implScopeEnv = directTypeEnv.Extend()
		for i, tp := range typeParams {
			tv := targetTypeArgs[i]
			tvNode, _ := tv.(ast.Node)
			implScopeEnv.SetReplace(tp, typechecker.Binding{Kind: typechecker.BindType, Type: tv, Def: tvNode})
		}
	}

	type stagedAnno struct {
		sig *ast.FnType
		doc string
	}
	annos := make(map[string]stagedAnno)
	var staged []*ast.InherentMethod
	var pendingMsgDoc string
	var hasPendingMsgDoc bool

	for _, clause := range clauses {
		clauseList, ok := clause.(*ast.List)
		if !ok || len(clauseList.Value) == 0 {
			return nil, &EvalError{
				Token:    clause.GetToken(),
				ErrorMsg: fmt.Sprintf("impl %s clauses must be (anno ...) and (msg name [args...] body...)", defName),
			}
		}
		switch ast.Car(clauseList).TokenLiteral() {
		case "doc":
			docText, _, err := typechecker.ParseDocForm(clauseList)
			if err != nil {
				return nil, err
			}
			pendingMsgDoc = docText
			hasPendingMsgDoc = true

		case "anno":
			nameSym, _, callSig, err := typechecker.EvalInherentMethodAnno(clauseList, typeParams, targetType, implScopeEnv)
			if err != nil {
				return nil, err
			}
			sa := stagedAnno{sig: callSig}
			if hasPendingMsgDoc {
				sa.doc = pendingMsgDoc
				pendingMsgDoc = ""
				hasPendingMsgDoc = false
			}
			annos[nameSym.Value] = sa

		case "msg":
			if len(clauseList.Value) < 4 {
				return nil, &EvalError{
					Token:    clauseList.GetToken(),
					ErrorMsg: fmt.Sprintf("impl %s msg requires (msg name [args...] body...)", defName),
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
			sa, hasAnno := annos[nameSym.Value]
			if !hasAnno {
				return nil, &EvalError{
					Token:    nameSym.GetToken(),
					ErrorMsg: fmt.Sprintf("Undeclared message %s.%s, define its type first using 'anno'", defName, nameSym.Value),
				}
			}
			callSig := sa.sig
			msgDoc := sa.doc
			if hasPendingMsgDoc {
				msgDoc = pendingMsgDoc
				pendingMsgDoc = ""
				hasPendingMsgDoc = false
			}
			delete(annos, nameSym.Value)

			argsNode := msgRest.Value[1]
			paramPats, normArgs, hasSpread, err := ast.ParseParamPatterns(argsNode, callSig)
			if err != nil {
				return nil, &EvalError{
					Token:    argsNode.GetToken(),
					ErrorMsg: fmt.Sprintf("impl %s.%s: %v", defName, nameSym.Value, err),
				}
			}
			fnNode := &ast.Fn{
				Token:     clauseList.GetToken(),
				Name:      nameSym.Value,
				Doc:       msgDoc,
				Args:      argsNode,
				Body:      ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, ast.Cdr(ast.Cdr(msgRest))),
				Env:       env,
				Type:      callSig,
				ParamPats: paramPats,
				NormArgs:  normArgs,
				HasSpread: hasSpread,
			}
			staged = append(staged, &ast.InherentMethod{
				Token:      clauseList.GetToken(),
				Name:       nameSym.Value,
				Doc:        msgDoc,
				TypeParams: append([]string(nil), typeParams...),
				Fn:         fnNode,
				Sig:        callSig,
			})

		default:
			return nil, &EvalError{
				Token:    clauseList.GetToken(),
				ErrorMsg: fmt.Sprintf("impl %s clauses must be (anno ...) and (msg name [args...] body...)", defName),
			}
		}
	}

	for _, m := range staged {
		def.RegisterMethod(m)
	}
	return ast.NilValue(), nil
}

func collectRuntimeProtocolFns(recv ast.Node, methodName string, env *ast.Environment) []*ast.ProtocolFn {
	seen := make(map[*ast.ProtocolFn]bool)
	var out []*ast.ProtocolFn
	builtinCandidates := make(map[string]*ast.ProtocolFn)
	var builtinOrder []string
	add := func(pf *ast.ProtocolFn) {
		if pf == nil || seen[pf] {
			return
		}
		if kind := pf.Protocol.BuiltinKind(); kind != "" {
			// Deduplicate built-in protocols (Eq, ToStr) across modules, preferring env's live
			// protocol when it matches recv (safe for REPL staging) and falling back to
			// NominalDef/EnumDef's attached protocol when needed.
			cur, exists := builtinCandidates[kind]
			if !exists {
				builtinCandidates[kind] = pf
				builtinOrder = append(builtinOrder, kind)
			} else if !runtimeProtocolFnMatchesArg0(cur, recv) && runtimeProtocolFnMatchesArg0(pf, recv) {
				builtinCandidates[kind] = pf
			}
			return
		}
		seen[pf] = true
		out = append(out, pf)
	}
	for _, proto := range env.AllProtocols() {
		if pf, ok := proto.Fns[methodName]; ok {
			add(pf)
		}
	}
	if nv, ok := recv.(*ast.NominalValue); ok && nv.Def != nil {
		for _, pf := range nv.Def.ProtocolMethods[methodName] {
			add(pf)
		}
	}
	if ev, ok := recv.(*ast.EnumValue); ok && ev.Def != nil {
		for _, pf := range ev.Def.ProtocolMethods[methodName] {
			add(pf)
		}
	}
	for _, kind := range builtinOrder {
		out = append(out, builtinCandidates[kind])
	}
	return out
}

func runtimeImplMatchesArg0(pf *ast.ProtocolFn, impl *ast.ProtocolImpl, recv ast.Node) bool {
	if len(impl.DispatchTypes) == 0 {
		return false
	}
	dt := impl.DispatchTypes[0]
	if pf != nil && pf.Protocol != nil && pf.Protocol.IsBuiltin() && dt == ast.AAnyStructType {
		_, ok := recv.(*ast.Struct)
		return ok
	}
	return ast.MatchesValue(dt, recv)
}

func runtimeProtocolFnMatchesArg0(pf *ast.ProtocolFn, recv ast.Node) bool {
	if pf == nil || len(pf.Spec.DispatchIndices) == 0 {
		return false
	}
	for _, impl := range pf.AllImpls {
		if runtimeImplMatchesArg0(pf, impl, recv) {
			return true
		}
	}
	return false
}

func runtimeProtocolFnMatchesType(pf *ast.ProtocolFn, t ast.TypeAsserter) bool {
	return runtimeProtocolFnMatchesTypeRec(pf, t, make(map[*ast.Union]bool))
}

func runtimeProtocolFnMatchesTypeRec(pf *ast.ProtocolFn, t ast.TypeAsserter, seen map[*ast.Union]bool) bool {
	if pf == nil || len(pf.Spec.DispatchIndices) == 0 || t == nil {
		return false
	}
	for _, impl := range pf.AllImpls {
		if len(impl.DispatchTypes) > 0 && ast.MatchesDispatchPattern(t, impl.DispatchTypes[0]) {
			return true
		}
	}
	if pf.Protocol != nil && pf.Protocol.IsBuiltin() {
		if u, ok := t.(*ast.Union); ok && len(u.Variants) > 0 {
			if seen[u] {
				return true
			}
			seen[u] = true
			defer delete(seen, u)
			for _, v := range u.Variants {
				if !runtimeProtocolFnMatchesTypeRec(pf, v, seen) {
					return false
				}
			}
			return true
		}
	}
	return false
}

// evalDot evaluates a dot selector expression `(. target member)` in value position.
func evalDot(form *ast.List, first ast.Node, rest *ast.List, env *ast.Environment, module *ast.Module, tc *TaskCtx) (ast.Node, error) {
	if len(rest.Value) != 2 {
		return nil, &EvalError{Token: first.GetToken(), ErrorMsg: "'.' selector requires a target and a member name"}
	}
	memberSym, ok := rest.Value[1].(*ast.Symbol)
	if !ok {
		return nil, &EvalError{Token: rest.Value[1].GetToken(), ErrorMsg: fmt.Sprintf("expected a symbol for member name after '.', got %T", rest.Value[1])}
	}
	dotTok := nodeToken(first, form.GetToken())

	// 1. Type or Protocol unbound message expression (`User.show`, `User.greet`, `Box.get`, `Int.show`, `Printable.show`, `m/User.greet`).
	target := rest.Value[0]
	if named, found, err := resolveRuntimeNamed(target, env); err != nil {
		return nil, err
	} else if found {
		switch n := named.(type) {
		case *ast.Module:
			return nil, &EvalError{Token: dotTok, ErrorMsg: fmt.Sprintf("cannot use '.' on module '%s'; use '%s/%s' instead", target.String(), target.String(), memberSym.Value)}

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
			return resolveRuntimeMethodHostProtocolFn(memberSym, n, env)

		case *ast.EnumDef:
			if m, exists := n.Methods[memberSym.Value]; exists {
				return m.Fn, nil
			}
			if n == ast.OptionDef || n == ast.ResultDef {
				if m, exists := env.GetBuiltinMethod(n.Name.Value, memberSym.Value); exists && m.BuiltIn != nil {
					return m.BuiltIn, nil
				}
			}
			return resolveRuntimeMethodHostProtocolFn(memberSym, n, env)

		case *ast.EnumType:
			if m, exists := n.Def.Methods[memberSym.Value]; exists {
				return m.Fn, nil
			}
			return resolveRuntimeTypeProtocolFn(dotTok, n, n.Def, memberSym.Value, env)

		case *ast.NominalType:
			if m, exists := n.Def.Methods[memberSym.Value]; exists {
				return m.Fn, nil
			}
			if tag := runtimeBuiltinTypeTag(n); tag != "" {
				if m, exists := env.GetBuiltinMethod(tag, memberSym.Value); exists && m.BuiltIn != nil {
					return m.BuiltIn, nil
				}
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
				if et, ok := n.Resolved.(*ast.EnumType); ok {
					if m, exists := et.Def.Methods[memberSym.Value]; exists {
						return m.Fn, nil
					}
					return resolveRuntimeTypeProtocolFn(dotTok, et, et.Def, memberSym.Value, env)
				}
				if tag := runtimeBuiltinTypeTag(n.Resolved); tag != "" {
					if m, exists := env.GetBuiltinMethod(tag, memberSym.Value); exists && m.BuiltIn != nil {
						return m.BuiltIn, nil
					}
				}
				return resolveRuntimeTypeProtocolFn(dotTok, n.Resolved, nil, memberSym.Value, env)
			}

		default:
			if ta, isTA := named.(ast.TypeAsserter); isTA {
				if tag := runtimeBuiltinTypeTag(ta); tag != "" {
					if m, exists := env.GetBuiltinMethod(tag, memberSym.Value); exists && m.BuiltIn != nil {
						return m.BuiltIn, nil
					}
				}
				return resolveRuntimeTypeProtocolFn(dotTok, ta, nil, memberSym.Value, env)
			}
		}
	}

	// 3. Value receiver (`u.greet`, `u.show`, `1.=`).
	recv, err := evalRuntime(target, env, module, tc, false)
	if err != nil {
		return nil, err
	}

	// 3a. Inherent method bound to receiver.
	if nv, ok := recv.(*ast.NominalValue); ok && nv.Def != nil {
		if m, exists := nv.Def.Methods[memberSym.Value]; exists {
			sig := m.Sig
			if nv.Type != nil {
				sig = typechecker.InstantiateInherentMethodSig(m, nv.Type.TypeArgs)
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
	if ev, ok := recv.(*ast.EnumValue); ok && ev.Def != nil {
		if m, exists := ev.Def.Methods[memberSym.Value]; exists {
			sig := m.Sig
			if ev.Type != nil {
				sig = typechecker.InstantiateInherentMethodSig(m, ev.Type.TypeArgs)
			}
			return &ast.BoundMethod{
				Token:    dotTok,
				Name:     memberSym.Value,
				Receiver: ev,
				Fn:       m.Fn,
				Type:     ast.StripReceiverFnType(sig),
			}, nil
		}
	}

	// 3a-builtin. Built-in inherent method bound to receiver.
	if tag := runtimeBuiltinNodeTag(recv); tag != "" {
		if m, exists := env.GetBuiltinMethod(tag, memberSym.Value); exists && m.BuiltIn != nil {
			return &ast.BoundMethod{
				Token:    dotTok,
				Name:     memberSym.Value,
				Receiver: recv,
				BuiltIn:  m.BuiltIn,
				Type:     ast.StripReceiverFnType(m.Sig),
			}, nil
		}
	}

	// 3b. Protocol message bound to receiver.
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
			ErrorMsg: fmt.Sprintf("%s has no message '%s'", ast.DescribeValueType(recv), memberSym.Value),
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
			if runtimeImplMatchesArg0(pf, impl, recv) && impl.Sig != nil {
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

func runtimeMethodHostOfType(t ast.TypeAsserter) ast.MethodHost {
	switch v := t.(type) {
	case *ast.NominalType:
		return v.Def
	case *ast.EnumType:
		return v.Def
	default:
		return nil
	}
}

func resolveRuntimeMethodHostProtocolFn(memberSym *ast.Symbol, host ast.MethodHost, env *ast.Environment) (ast.Node, error) {
	rawPFs := append([]*ast.ProtocolFn(nil), host.GetProtocolMethods()[memberSym.Value]...)
	for _, proto := range env.AllProtocols() {
		if pf, ok := proto.Fns[memberSym.Value]; ok {
			for _, impl := range pf.AllImpls {
				if len(impl.DispatchTypes) > 0 && runtimeMethodHostOfType(impl.DispatchTypes[0]) == host {
					rawPFs = append(rawPFs, pf)
					break
				}
			}
		}
	}
	seenPF := make(map[*ast.ProtocolFn]bool, len(rawPFs))
	pfs := make([]*ast.ProtocolFn, 0, len(rawPFs))
	for _, pf := range rawPFs {
		if pf == nil {
			continue
		}
		if kind := pf.Protocol.BuiltinKind(); kind != "" {
			if envProto := resolveRuntimeBuiltinProtocol(env, kind); envProto != nil {
				if livePF, ok := envProto.Fns[pf.Name]; ok {
					pf = livePF
				}
			}
		}
		if !seenPF[pf] {
			seenPF[pf] = true
			pfs = append(pfs, pf)
		}
	}
	if len(pfs) == 1 {
		return pfs[0], nil
	}
	if len(pfs) > 1 {
		return nil, &EvalError{Token: memberSym.GetToken(), ErrorMsg: fmt.Sprintf("ambiguous message '%s' on type %s; qualify with Protocol.%s", memberSym.Value, host.DefName().Value, memberSym.Value)}
	}
	return nil, &EvalError{Token: memberSym.GetToken(), ErrorMsg: fmt.Sprintf("type %s has no message '%s'", host.DefName().Value, memberSym.Value)}
}

func resolveRuntimeTypeProtocolFn(tok *tokens.Token, targetType ast.TypeAsserter, def ast.MethodHost, methodName string, env *ast.Environment) (ast.Node, error) {
	seen := make(map[*ast.ProtocolFn]bool)
	var matched []*ast.ProtocolFn
	builtinMatched := make(map[string]*ast.ProtocolFn)
	var builtinOrder []string
	check := func(pf *ast.ProtocolFn) {
		if pf == nil || seen[pf] {
			return
		}
		seen[pf] = true
		if runtimeProtocolFnMatchesType(pf, targetType) {
			if kind := pf.Protocol.BuiltinKind(); kind != "" {
				if _, exists := builtinMatched[kind]; !exists {
					builtinMatched[kind] = pf
					builtinOrder = append(builtinOrder, kind)
				}
				return
			}
			matched = append(matched, pf)
		}
	}
	for _, proto := range env.AllProtocols() {
		if pf, ok := proto.Fns[methodName]; ok {
			check(pf)
		}
	}
	if def != nil {
		for _, pf := range def.GetProtocolMethods()[methodName] {
			check(pf)
		}
	}
	for _, kind := range builtinOrder {
		matched = append(matched, builtinMatched[kind])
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
func applyDirectDotCall(dotForm *ast.List, params *ast.List, env *ast.Environment, module *ast.Module, tc *TaskCtx, tail bool) (ast.Node, error) {
	target, memberSym, dotTok, _ := typechecker.IsDotList(dotForm)

	// 1. Type or Protocol unbound message call (`Printable.show u`, `User.greet u "hi"`, `Box.get b`, `m/User.greet u "hi"`).
	if named, found, err := resolveRuntimeNamed(target, env); err != nil {
		return nil, err
	} else if found {
		switch named.(type) {
		case *ast.Module:
			return nil, &EvalError{Token: dotTok, ErrorMsg: fmt.Sprintf("cannot use '.' on module '%s'; use '%s/%s' instead", target.String(), target.String(), memberSym.Value)}
		case *ast.Protocol, *ast.NominalDef, *ast.NominalType, *ast.EnumDef, *ast.EnumType, *ast.TypeAlias, ast.TypeAsserter:
			callee, err := evalDot(dotForm, dotForm.Value[0], ast.Cdr(dotForm), env, module, tc)
			if err != nil {
				return nil, err
			}
			return applyResolved(callee, dotTok, params, env, module, tc, tail)
		}
	}

	// 3. Value receiver call (`u.greet "hi"`, `u.show`, `1.= 2`).
	recv, err := evalRuntime(target, env, module, tc, false)
	if err != nil {
		return nil, err
	}

	evaledParams, err := evalParams(params, env, tc)
	if err != nil {
		return nil, err
	}
	allArgs := make([]ast.Node, 1+len(evaledParams.Value))
	allArgs[0] = recv
	copy(allArgs[1:], evaledParams.Value)

	// 3a. Inherent method fast path.
	if nv, ok := recv.(*ast.NominalValue); ok && nv.Def != nil {
		if m, exists := nv.Def.Methods[memberSym.Value]; exists {
			return callFnOrBounce(m.Fn, allArgs, dotTok, env, tc, tail)
		}
	}
	if ev, ok := recv.(*ast.EnumValue); ok && ev.Def != nil {
		if m, exists := ev.Def.Methods[memberSym.Value]; exists {
			return callFnOrBounce(m.Fn, allArgs, dotTok, env, tc, tail)
		}
	}

	// 3a-builtin. Built-in inherent method fast path.
	if tag := runtimeBuiltinNodeTag(recv); tag != "" {
		if m, exists := env.GetBuiltinMethod(tag, memberSym.Value); exists && m.BuiltIn != nil {
			return applyBuiltIn(m.BuiltIn, allArgs, dotTok, env, tc)
		}
	}

	// 3b. Protocol message fast path.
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
			ErrorMsg: fmt.Sprintf("%s has no message '%s'", ast.DescribeValueType(recv), memberSym.Value),
		}
	}
	if len(matched) > 1 {
		return nil, &EvalError{
			Token:    memberSym.GetToken(),
			ErrorMsg: fmt.Sprintf("ambiguous message '%s' on %s; qualify with Protocol.%s", memberSym.Value, ast.DescribeValueType(recv), memberSym.Value),
		}
	}
	return applyProtocolFn(matched[0], allArgs, dotTok, env, tc, tail)
}

func applyBoundMethod(bm *ast.BoundMethod, evaledArgs []ast.Node, callTok *tokens.Token, env *ast.Environment, tc *TaskCtx, tail bool) (ast.Node, error) {
	allArgs := make([]ast.Node, 1+len(evaledArgs))
	allArgs[0] = bm.Receiver
	copy(allArgs[1:], evaledArgs)
	if bm.Fn != nil {
		return callFnOrBounce(bm.Fn, allArgs, callTok, env, tc, tail)
	}
	if bm.BuiltIn != nil {
		return applyBuiltIn(bm.BuiltIn, allArgs, callTok, env, tc)
	}
	if bm.ProtocolFn != nil {
		return applyProtocolFn(bm.ProtocolFn, allArgs, callTok, env, tc, tail)
	}
	return nil, &EvalError{Token: callTok, ErrorMsg: fmt.Sprintf("bound message %s has no target implementation", bm.Name)}
}

func runtimeBuiltinNodeTag(n ast.Node) string {
	switch v := n.(type) {
	case *ast.List:
		return "List"
	case *ast.Vector:
		return "Vec"
	case *ast.String:
		return "Str"
	case *ast.Bytes:
		return "Bytes"
	case *ast.Number:
		return "Int"
	case *ast.Boolean:
		return "Bool"
	case *ast.Symbol:
		return "Symbol"
	case *ast.Keyword:
		return "Keyword"
	case *ast.Struct:
		return "Struct"
	case *ast.ScopeValue:
		return "Scope"
	case *ast.TaskValue:
		return "Task"
	case *ast.ChanValue:
		return "Chan"
	case *ast.NominalValue:
		if v.Def == ast.Utf8ErrorDef {
			return "Utf8Error"
		}
		return ""
	case *ast.EnumValue:
		if v.Def == ast.OptionDef {
			return "Option"
		}
		if v.Def == ast.ResultDef {
			return "Result"
		}
		return ""
	default:
		return ""
	}
}

func runtimeBuiltinTypeTag(t ast.TypeAsserter) string {
	return runtimeBuiltinTypeTagRec(t, make(map[*ast.Union]bool))
}

func runtimeBuiltinTypeTagRec(t ast.TypeAsserter, seen map[*ast.Union]bool) string {
	if t == nil || t == ast.ExpType {
		return ""
	}
	switch v := t.(type) {
	case *ast.ListType:
		return "List"
	case *ast.VecType, *ast.VecLiteralType:
		return "Vec"
	case *ast.StrType:
		return "Str"
	case *ast.BytesType:
		return "Bytes"
	case *ast.IntType:
		return "Int"
	case *ast.BoolType:
		return "Bool"
	case *ast.SymbolType:
		return "Symbol"
	case *ast.KeywordType:
		return "Keyword"
	case *ast.StructType:
		return "Struct"
	case *ast.ScopeType:
		return "Scope"
	case *ast.TaskType:
		return "Task"
	case *ast.ChanType:
		return "Chan"
	case *ast.NominalType:
		if v.Def == ast.Utf8ErrorDef {
			return "Utf8Error"
		}
		return ""
	case *ast.EnumType:
		if v.Def == ast.OptionDef {
			return "Option"
		}
		if v.Def == ast.ResultDef {
			return "Result"
		}
		return ""
	case *ast.Union:
		if len(v.Variants) == 0 || seen[v] {
			return ""
		}
		seen[v] = true
		defer delete(seen, v)
		common := ""
		for _, variant := range v.Variants {
			tag := runtimeBuiltinTypeTagRec(variant, seen)
			if tag == "" {
				return ""
			}
			if common == "" {
				common = tag
			} else if common != tag {
				return ""
			}
		}
		return common
	default:
		return ""
	}
}
