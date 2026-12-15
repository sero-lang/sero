package evaluator

import (
	"fmt"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
	"github.com/sero-lang/sero/typechecker"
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

func evalInherentImpl(first ast.Node, rest *ast.List, env *ast.Environment, res *ast.DotResolutionTable) (ast.Node, error) {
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
			ErrorMsg: fmt.Sprintf("impl %s requires at least one function definition", defName),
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
		sig          *ast.FnType
		isAssociated bool
		doc          string
	}
	annos := make(map[string]stagedAnno)
	var staged []*ast.TypeFn
	var pendingFnDoc string
	var hasPendingFnDoc bool

	for _, clause := range clauses {
		clauseList, ok := clause.(*ast.List)
		if !ok || len(clauseList.Value) == 0 {
			return nil, &EvalError{
				Token:    clause.GetToken(),
				ErrorMsg: fmt.Sprintf("impl %s clauses must be (anno ...) and (defn name [args...] body...)", defName),
			}
		}
		switch ast.Car(clauseList).TokenLiteral() {
		case "doc":
			docText, _, err := typechecker.ParseDocForm(clauseList)
			if err != nil {
				return nil, err
			}
			pendingFnDoc = docText
			hasPendingFnDoc = true

		case "anno":
			nameSym, _, callSig, isAssociated, err := typechecker.EvalInherentMethodAnno(clauseList, typeParams, targetType, implScopeEnv)
			if err != nil {
				return nil, err
			}
			sa := stagedAnno{sig: callSig, isAssociated: isAssociated}
			if hasPendingFnDoc {
				sa.doc = pendingFnDoc
				pendingFnDoc = ""
				hasPendingFnDoc = false
			}
			annos[nameSym.Value] = sa

		case "defn":
			if len(clauseList.Value) < 4 {
				return nil, &EvalError{
					Token:    clauseList.GetToken(),
					ErrorMsg: fmt.Sprintf("impl %s defn requires (defn name [args...] body...)", defName),
				}
			}
			fnRest := ast.Cdr(clauseList)
			nameSym, ok := fnRest.Value[0].(*ast.Symbol)
			if !ok {
				return nil, &EvalError{
					Token:    fnRest.Value[0].GetToken(),
					ErrorMsg: fmt.Sprintf("expected a symbol for function name in impl, got %T", fnRest.Value[0]),
				}
			}
			sa, hasAnno := annos[nameSym.Value]
			if !hasAnno {
				return nil, &EvalError{
					Token:    nameSym.GetToken(),
					ErrorMsg: fmt.Sprintf("Undeclared function %s.%s, define its type first using 'anno'", defName, nameSym.Value),
				}
			}
			callSig := sa.sig
			fnDoc := sa.doc
			if hasPendingFnDoc {
				fnDoc = pendingFnDoc
				pendingFnDoc = ""
				hasPendingFnDoc = false
			}
			delete(annos, nameSym.Value)

			argsNode := fnRest.Value[1]
			paramPats, normArgs, hasSpread, err := ast.ParseParamPatterns(argsNode, callSig)
			if err != nil {
				return nil, &EvalError{
					Token:    argsNode.GetToken(),
					ErrorMsg: fmt.Sprintf("impl %s.%s: %v", defName, nameSym.Value, err),
				}
			}
			fnNode := &ast.Fn{
				Token:        clauseList.GetToken(),
				Name:         nameSym.Value,
				Doc:          fnDoc,
				Args:         argsNode,
				Body:         ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, ast.Cdr(ast.Cdr(fnRest))),
				Env:          env,
				Type:         callSig,
				ParamPats:    paramPats,
				NormArgs:     normArgs,
				HasSpread:    hasSpread,
				ResolvedDots: res,
			}
			staged = append(staged, &ast.TypeFn{
				Token:        clauseList.GetToken(),
				Name:         nameSym.Value,
				Doc:          fnDoc,
				TypeParams:   append([]string(nil), typeParams...),
				IsAssociated: sa.isAssociated,
				Fn:           fnNode,
				Sig:          callSig,
			})

		default:
			return nil, &EvalError{
				Token:    clauseList.GetToken(),
				ErrorMsg: fmt.Sprintf("impl %s clauses must be (anno ...) and (defn name [args...] body...)", defName),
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

// resolveRuntimeProtocolForDot locates the live runtime *ast.ProtocolFn from a Phase 2
// DotResolution without scanning env.AllProtocols().
func resolveRuntimeProtocolForDot(dotRes *ast.DotResolution, env *ast.Environment) *ast.ProtocolFn {
	if dotRes == nil {
		return nil
	}
	if dotRes.LiveProto != nil {
		if pf, ok := dotRes.LiveProto.Fns[dotRes.Name]; ok {
			return pf
		}
	}
	if dotRes.BuiltinProto != "" {
		if p := resolveRuntimeBuiltinProtocol(env, dotRes.BuiltinProto); p != nil {
			if pf, ok := p.Fns[dotRes.Name]; ok {
				return pf
			}
		}
	}
	if dotRes.ProtoName != "" {
		if raw, ok := env.Get(dotRes.ProtoName); ok {
			if p, isProto := raw.(*ast.Protocol); isProto {
				if dotRes.ProtoModuleKey == "" || p.ModuleKey == dotRes.ProtoModuleKey {
					if pf, exists := p.Fns[dotRes.Name]; exists {
						return pf
					}
				}
			}
		}
		for _, p := range env.AllProtocols() {
			if p != nil && p.Name != nil && p.Name.Value == dotRes.ProtoName &&
				(dotRes.ProtoModuleKey == "" || p.ModuleKey == dotRes.ProtoModuleKey) {
				if pf, exists := p.Fns[dotRes.Name]; exists {
					return pf
				}
			}
		}
	}
	return nil
}

// invokeProtocolWithHint uses Phase 2's cached ExactKey or DispatchKey for a single
// O(1) map lookup on pf, falling back to full applyProtocolFn if the key misses
// (e.g. generic/existential/union dispatch, cross-module built-in protocol impls, or
// alpha-renamed REPL blanket impl redefinitions).
func invokeProtocolWithHint(pf *ast.ProtocolFn, exactKey, dispatchKey string, allArgs []ast.Node, callTok *tokens.Token, env *ast.Environment, tc *TaskCtx, tail bool) (ast.Node, error) {
	if tc != nil && tc.IsCancelled() {
		return nil, ErrTaskCancelled
	}
	if exactKey != "" {
		if impl, ok := pf.ExactImpls[exactKey]; ok {
			return invokeProtocolImpl(pf, impl, allArgs, callTok, env, tc, tail)
		}
	} else if dispatchKey != "" {
		if impl, ok := pf.ByDispatchKey[dispatchKey]; ok {
			return invokeProtocolImpl(pf, impl, allArgs, callTok, env, tc, tail)
		}
	}
	return applyProtocolFn(pf, allArgs, callTok, env, tc, tail)
}

func partialProtocolSig(pf *ast.ProtocolFn, exactKey, dispatchKey string, recv ast.Node) *ast.FnType {
	if exactKey != "" {
		if impl, ok := pf.ExactImpls[exactKey]; ok && impl.Sig != nil {
			return ast.StripReceiverFnType(impl.Sig)
		}
	} else if dispatchKey != "" {
		if impl, ok := pf.ByDispatchKey[dispatchKey]; ok && impl.Sig != nil {
			return ast.StripReceiverFnType(impl.Sig)
		}
	}
	if impl, err := pf.Dispatch([]ast.Node{recv}); err == nil && impl.Sig != nil {
		return ast.StripReceiverFnType(impl.Sig)
	}
	for _, impl := range pf.AllImpls {
		if runtimeImplMatchesArg0(pf, impl, recv) && impl.Sig != nil {
			return ast.StripReceiverFnType(impl.Sig)
		}
	}
	return nil
}

// resolveRuntimeTypeTarget checks whether target is a named type/protocol/module or a
// parameterized type expression (e.g. `(Box Int)`, `(Map Str Int)`).
func resolveRuntimeTypeTarget(target ast.Node, env *ast.Environment) (ast.Node, bool, error) {
	if named, found, err := resolveRuntimeNamed(target, env); err != nil {
		return nil, true, err
	} else if found {
		if p, isProto := named.(*ast.Protocol); isProto {
			if local := findRuntimeProtocolByIdentity(env, p); local != nil {
				return local, true, nil
			}
			return p, true, nil
		}
		switch named.(type) {
		case *ast.Module, *ast.NominalDef, *ast.NominalType, *ast.EnumDef, *ast.EnumType, *ast.TypeAlias, ast.TypeAsserter:
			return named, true, nil
		}
	}
	if l, ok := target.(*ast.List); ok && len(l.Value) >= 2 {
		head, found, err := resolveRuntimeNamed(l.Value[0], env)
		if err != nil {
			return nil, true, err
		}
		if found {
			isParamTypeHead := false
			switch head.(type) {
			case *ast.NominalDef, *ast.EnumDef, *ast.TypeAlias:
				isParamTypeHead = true
			default:
				if head == ast.AVecType || head == ast.AListType || head == ast.AMapType ||
					head == ast.AChanType || head == ast.AAtomType || head == ast.AScopeType ||
					head == ast.ATaskType || head == ast.ASelectCaseType {
					isParamTypeHead = true
				}
			}
			if isParamTypeHead {
				if _, isNomDef := head.(*ast.NominalDef); isNomDef {
					if len(l.Value) == 2 {
						if st, isStruct := l.Value[1].(*ast.Struct); isStruct && len(st.Entries) == 0 {
							return nil, false, nil
						}
					}
					ta, err := typechecker.EvalTypeExpr(nil, l, typechecker.FromEnvDirect(env))
					if err != nil {
						return nil, false, nil
					}
					if node, ok := ta.(ast.Node); ok {
						return node, true, nil
					}
					return nil, false, nil
				}
				ta, err := typechecker.EvalTypeExpr(nil, l, typechecker.FromEnvDirect(env))
				if err != nil {
					return nil, true, err
				}
				if node, ok := ta.(ast.Node); ok {
					return node, true, nil
				}
			}
		}
	}
	return nil, false, nil
}

// evalDot evaluates a dot selector expression `(. target member)` in value position.
func evalDot(form *ast.List, first ast.Node, rest *ast.List, env *ast.Environment, module *ast.Module, tc *TaskCtx, res *ast.DotResolutionTable) (ast.Node, error) {
	if len(rest.Value) != 2 {
		return nil, &EvalError{Token: first.GetToken(), ErrorMsg: "'.' selector requires a target and a member name"}
	}
	memberSym, ok := rest.Value[1].(*ast.Symbol)
	if !ok {
		return nil, &EvalError{Token: rest.Value[1].GetToken(), ErrorMsg: fmt.Sprintf("expected a symbol for member name after '.', got %T", rest.Value[1])}
	}
	dotTok := nodeToken(first, form.GetToken())
	target := rest.Value[0]

	// Fast path: Phase 2 statically resolved this dot selector.
	if dotRes := res.Get(form); dotRes != nil {
		if dotRes.IsTypeTarget {
			switch dotRes.Kind {
			case ast.DotNominalFn:
				if dotRes.Host != nil {
					if m, exists := dotRes.Host.GetMethods()[dotRes.Name]; exists && m.Fn != nil {
						return m.Fn, nil
					}
				}
			case ast.DotBuiltinFn:
				if m, exists := env.GetBuiltinMethod(dotRes.BuiltinTag, dotRes.Name); exists && m.BuiltIn != nil {
					return m.BuiltIn, nil
				}
			case ast.DotProtocolFn:
				if pf := resolveRuntimeProtocolForDot(dotRes, env); pf != nil {
					return pf, nil
				}
			}
		} else {
			recv, err := evalRuntime(target, env, module, tc, res, false)
			if err != nil {
				return nil, err
			}
			switch dotRes.Kind {
			case ast.DotNominalFn:
				if nv, ok := recv.(*ast.NominalValue); ok && nv.Def != nil {
					if m, exists := nv.Def.Methods[dotRes.Name]; exists {
						sig := m.Sig
						if nv.Type != nil {
							sig = typechecker.InstantiateInherentMethodSig(m, nv.Type.TypeArgs)
						}
						return &ast.PartialFn{
							Token:    dotTok,
							Name:     dotRes.Name,
							Receiver: nv,
							Fn:       m.Fn,
							Type:     ast.StripReceiverFnType(sig),
						}, nil
					}
				}
				if ev, ok := recv.(*ast.EnumValue); ok && ev.Def != nil {
					if m, exists := ev.Def.Methods[dotRes.Name]; exists {
						sig := m.Sig
						if ev.Type != nil {
							sig = typechecker.InstantiateInherentMethodSig(m, ev.Type.TypeArgs)
						}
						return &ast.PartialFn{
							Token:    dotTok,
							Name:     dotRes.Name,
							Receiver: ev,
							Fn:       m.Fn,
							Type:     ast.StripReceiverFnType(sig),
						}, nil
					}
				}
			case ast.DotBuiltinFn:
				if m, exists := env.GetBuiltinMethod(dotRes.BuiltinTag, dotRes.Name); exists && m.BuiltIn != nil {
					return &ast.PartialFn{
						Token:    dotTok,
						Name:     dotRes.Name,
						Receiver: recv,
						BuiltIn:  m.BuiltIn,
						Type:     ast.StripReceiverFnType(m.Sig),
					}, nil
				}
			case ast.DotProtocolFn:
				if pf := resolveRuntimeProtocolForDot(dotRes, env); pf != nil {
					return &ast.PartialFn{
						Token:       dotTok,
						Name:        dotRes.Name,
						Receiver:    recv,
						ProtocolFn:  pf,
						ExactKey:    dotRes.ExactKey,
						DispatchKey: dotRes.DispatchKey,
						Type:        partialProtocolSig(pf, dotRes.ExactKey, dotRes.DispatchKey, recv),
					}, nil
				}
			}
		}
	}

	// Dynamic fallback (untyped Phase 1 defmacro bodies and EvalExpanded without resolutions).
	// 1. Type or Protocol unbound function expression (`User.show`, `User.greet`, `Box.get`, `(Map Str Int).empty`, `Int.show`, `Printable.show`, `m/User.greet`).
	if named, found, err := resolveRuntimeTypeTarget(target, env); err != nil {
		return nil, err
	} else if found {
		switch n := named.(type) {
		case *ast.Module:
			return nil, &EvalError{Token: dotTok, ErrorMsg: fmt.Sprintf("cannot use '.' on module '%s'; use '%s/%s' instead", target.String(), target.String(), memberSym.Value)}

		case *ast.Protocol:
			pf, exists := n.Fns[memberSym.Value]
			if !exists {
				return nil, &EvalError{Token: memberSym.GetToken(), ErrorMsg: fmt.Sprintf("protocol %s has no function '%s'", n.Name.Value, memberSym.Value)}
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
	recv, err := evalRuntime(target, env, module, tc, res, false)
	if err != nil {
		return nil, err
	}

	// 3a. Type function partially applied to value.
	if nv, ok := recv.(*ast.NominalValue); ok && nv.Def != nil {
		if m, exists := nv.Def.Methods[memberSym.Value]; exists {
			if m.IsAssociated {
				return nil, &EvalError{
					Token:    memberSym.GetToken(),
					ErrorMsg: fmt.Sprintf("%s.%s is an associated function; call %s.%s instead of on a value", nv.Def.Name.Value, memberSym.Value, nv.Def.Name.Value, memberSym.Value),
				}
			}
			sig := m.Sig
			if nv.Type != nil {
				sig = typechecker.InstantiateInherentMethodSig(m, nv.Type.TypeArgs)
			}
			return &ast.PartialFn{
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
			if m.IsAssociated {
				return nil, &EvalError{
					Token:    memberSym.GetToken(),
					ErrorMsg: fmt.Sprintf("%s.%s is an associated function; call %s.%s instead of on a value", ev.Def.Name.Value, memberSym.Value, ev.Def.Name.Value, memberSym.Value),
				}
			}
			sig := m.Sig
			if ev.Type != nil {
				sig = typechecker.InstantiateInherentMethodSig(m, ev.Type.TypeArgs)
			}
			return &ast.PartialFn{
				Token:    dotTok,
				Name:     memberSym.Value,
				Receiver: ev,
				Fn:       m.Fn,
				Type:     ast.StripReceiverFnType(sig),
			}, nil
		}
	}

	// 3a-builtin. Built-in type function partially applied to value.
	if tag := runtimeBuiltinNodeTag(recv); tag != "" {
		if m, exists := env.GetBuiltinMethod(tag, memberSym.Value); exists && m.BuiltIn != nil {
			if m.IsAssociated {
				return nil, &EvalError{
					Token:    memberSym.GetToken(),
					ErrorMsg: fmt.Sprintf("%s.%s is an associated function; call %s.%s instead of on a value", tag, memberSym.Value, tag, memberSym.Value),
				}
			}
			return &ast.PartialFn{
				Token:    dotTok,
				Name:     memberSym.Value,
				Receiver: recv,
				BuiltIn:  m.BuiltIn,
				Type:     ast.StripReceiverFnType(m.Sig),
			}, nil
		}
	}

	// 3b. Protocol function partially applied to value.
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
			ErrorMsg: fmt.Sprintf("%s has no function '%s'", ast.DescribeValueType(recv), memberSym.Value),
		}
	}
	if len(matched) > 1 {
		return nil, &EvalError{
			Token:    memberSym.GetToken(),
			ErrorMsg: fmt.Sprintf("ambiguous function '%s' on %s; qualify with Protocol.%s", memberSym.Value, ast.DescribeValueType(recv), memberSym.Value),
		}
	}

	pf := matched[0]
	return &ast.PartialFn{
		Token:      dotTok,
		Name:       memberSym.Value,
		Receiver:   recv,
		ProtocolFn: pf,
		Type:       partialProtocolSig(pf, "", "", recv),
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
		return nil, &EvalError{Token: memberSym.GetToken(), ErrorMsg: fmt.Sprintf("ambiguous function '%s' on type %s; qualify with Protocol.%s", memberSym.Value, host.DefName().Value, memberSym.Value)}
	}
	return nil, &EvalError{Token: memberSym.GetToken(), ErrorMsg: fmt.Sprintf("type %s has no function '%s'", host.DefName().Value, memberSym.Value)}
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
		return nil, &EvalError{Token: tok, ErrorMsg: fmt.Sprintf("type %s has no function '%s'", ast.TypeName(targetType), methodName)}
	}
	if len(matched) > 1 {
		return nil, &EvalError{Token: tok, ErrorMsg: fmt.Sprintf("ambiguous function '%s' on type %s; qualify with Protocol.%s", methodName, ast.TypeName(targetType), methodName)}
	}
	return matched[0], nil
}

// applyDirectDotCall executes `((. target member) args...)` directly without allocating
// an intermediate PartialFn when invoking a type or protocol function immediately.
func applyDirectDotCall(dotForm *ast.List, params *ast.List, env *ast.Environment, module *ast.Module, tc *TaskCtx, res *ast.DotResolutionTable, tail bool) (ast.Node, error) {
	target, memberSym, dotTok, _ := typechecker.IsDotList(dotForm)

	// Fast path: Phase 2 statically resolved this dot selector.
	if dotRes := res.Get(dotForm); dotRes != nil {
		if dotRes.IsTypeTarget {
			switch dotRes.Kind {
			case ast.DotNominalFn:
				if dotRes.Host != nil {
					if m, exists := dotRes.Host.GetMethods()[dotRes.Name]; exists && m.Fn != nil {
						evaledParams, err := evalParams(params, env, tc, res)
						if err != nil {
							return nil, err
						}
						return callFnOrBounce(m.Fn, evaledParams.Value, dotTok, env, tc, tail)
					}
				}
			case ast.DotBuiltinFn:
				if m, exists := env.GetBuiltinMethod(dotRes.BuiltinTag, dotRes.Name); exists && m.BuiltIn != nil {
					evaledParams, err := evalParams(params, env, tc, res)
					if err != nil {
						return nil, err
					}
					return applyBuiltIn(m.BuiltIn, evaledParams.Value, dotTok, env, tc)
				}
			case ast.DotProtocolFn:
				if pf := resolveRuntimeProtocolForDot(dotRes, env); pf != nil {
					evaledParams, err := evalParams(params, env, tc, res)
					if err != nil {
						return nil, err
					}
					return invokeProtocolWithHint(pf, dotRes.ExactKey, dotRes.DispatchKey, evaledParams.Value, dotTok, env, tc, tail)
				}
			}
		} else {
			recv, err := evalRuntime(target, env, module, tc, res, false)
			if err != nil {
				return nil, err
			}
			evaledParams, err := evalParams(params, env, tc, res)
			if err != nil {
				return nil, err
			}
			allArgs := make([]ast.Node, 1+len(evaledParams.Value))
			allArgs[0] = recv
			copy(allArgs[1:], evaledParams.Value)

			switch dotRes.Kind {
			case ast.DotNominalFn:
				if nv, ok := recv.(*ast.NominalValue); ok && nv.Def != nil {
					if m, exists := nv.Def.Methods[dotRes.Name]; exists {
						return callFnOrBounce(m.Fn, allArgs, dotTok, env, tc, tail)
					}
				}
				if ev, ok := recv.(*ast.EnumValue); ok && ev.Def != nil {
					if m, exists := ev.Def.Methods[dotRes.Name]; exists {
						return callFnOrBounce(m.Fn, allArgs, dotTok, env, tc, tail)
					}
				}
			case ast.DotBuiltinFn:
				if m, exists := env.GetBuiltinMethod(dotRes.BuiltinTag, dotRes.Name); exists && m.BuiltIn != nil {
					return applyBuiltIn(m.BuiltIn, allArgs, dotTok, env, tc)
				}
			case ast.DotProtocolFn:
				if pf := resolveRuntimeProtocolForDot(dotRes, env); pf != nil {
					return invokeProtocolWithHint(pf, dotRes.ExactKey, dotRes.DispatchKey, allArgs, dotTok, env, tc, tail)
				}
			}
			// If a hint lookup missed unexpectedly, finish dynamically without re-evaluating target/params.
			return dispatchDynamicValueDotCall(recv, allArgs, memberSym, dotTok, env, tc, tail)
		}
	}

	// Dynamic fallback (untyped Phase 1 defmacro bodies, same-block local types, EvalExpanded without resolutions).
	// 1. Type or Protocol unbound function call (`Printable.show u`, `User.greet u "hi"`, `Box.get b`, `(Map Str Int).empty`, `m/User.greet u "hi"`).
	if named, found, err := resolveRuntimeTypeTarget(target, env); err != nil {
		return nil, err
	} else if found {
		switch named.(type) {
		case *ast.Module:
			return nil, &EvalError{Token: dotTok, ErrorMsg: fmt.Sprintf("cannot use '.' on module '%s'; use '%s/%s' instead", target.String(), target.String(), memberSym.Value)}
		default:
			callee, err := evalDot(dotForm, dotForm.Value[0], ast.Cdr(dotForm), env, module, tc, res)
			if err != nil {
				return nil, err
			}
			return applyResolved(callee, dotTok, params, env, module, tc, res, tail)
		}
	}

	// 3. Value receiver call (`u.greet "hi"`, `u.show`, `1.= 2`).
	recv, err := evalRuntime(target, env, module, tc, res, false)
	if err != nil {
		return nil, err
	}

	evaledParams, err := evalParams(params, env, tc, res)
	if err != nil {
		return nil, err
	}
	allArgs := make([]ast.Node, 1+len(evaledParams.Value))
	allArgs[0] = recv
	copy(allArgs[1:], evaledParams.Value)

	return dispatchDynamicValueDotCall(recv, allArgs, memberSym, dotTok, env, tc, tail)
}

func dispatchDynamicValueDotCall(recv ast.Node, allArgs []ast.Node, memberSym *ast.Symbol, dotTok *tokens.Token, env *ast.Environment, tc *TaskCtx, tail bool) (ast.Node, error) {
	// 3a. Nominal/enum type function.
	if nv, ok := recv.(*ast.NominalValue); ok && nv.Def != nil {
		if m, exists := nv.Def.Methods[memberSym.Value]; exists {
			if m.IsAssociated {
				return nil, &EvalError{
					Token:    memberSym.GetToken(),
					ErrorMsg: fmt.Sprintf("%s.%s is an associated function; call %s.%s instead of on a value", nv.Def.Name.Value, memberSym.Value, nv.Def.Name.Value, memberSym.Value),
				}
			}
			return callFnOrBounce(m.Fn, allArgs, dotTok, env, tc, tail)
		}
	}
	if ev, ok := recv.(*ast.EnumValue); ok && ev.Def != nil {
		if m, exists := ev.Def.Methods[memberSym.Value]; exists {
			if m.IsAssociated {
				return nil, &EvalError{
					Token:    memberSym.GetToken(),
					ErrorMsg: fmt.Sprintf("%s.%s is an associated function; call %s.%s instead of on a value", ev.Def.Name.Value, memberSym.Value, ev.Def.Name.Value, memberSym.Value),
				}
			}
			return callFnOrBounce(m.Fn, allArgs, dotTok, env, tc, tail)
		}
	}

	// 3a-builtin. Built-in type function.
	if tag := runtimeBuiltinNodeTag(recv); tag != "" {
		if m, exists := env.GetBuiltinMethod(tag, memberSym.Value); exists && m.BuiltIn != nil {
			if m.IsAssociated {
				return nil, &EvalError{
					Token:    memberSym.GetToken(),
					ErrorMsg: fmt.Sprintf("%s.%s is an associated function; call %s.%s instead of on a value", tag, memberSym.Value, tag, memberSym.Value),
				}
			}
			return applyBuiltIn(m.BuiltIn, allArgs, dotTok, env, tc)
		}
	}

	// 3b. Protocol function.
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
			ErrorMsg: fmt.Sprintf("%s has no function '%s'", ast.DescribeValueType(recv), memberSym.Value),
		}
	}
	if len(matched) > 1 {
		return nil, &EvalError{
			Token:    memberSym.GetToken(),
			ErrorMsg: fmt.Sprintf("ambiguous function '%s' on %s; qualify with Protocol.%s", memberSym.Value, ast.DescribeValueType(recv), memberSym.Value),
		}
	}
	return applyProtocolFn(matched[0], allArgs, dotTok, env, tc, tail)
}

func applyPartialFn(p *ast.PartialFn, evaledArgs []ast.Node, callTok *tokens.Token, env *ast.Environment, tc *TaskCtx, tail bool) (ast.Node, error) {
	allArgs := make([]ast.Node, 1+len(evaledArgs))
	allArgs[0] = p.Receiver
	copy(allArgs[1:], evaledArgs)
	if p.Fn != nil {
		return callFnOrBounce(p.Fn, allArgs, callTok, env, tc, tail)
	}
	if p.BuiltIn != nil {
		return applyBuiltIn(p.BuiltIn, allArgs, callTok, env, tc)
	}
	if p.ProtocolFn != nil {
		return invokeProtocolWithHint(p.ProtocolFn, p.ExactKey, p.DispatchKey, allArgs, callTok, env, tc, tail)
	}
	return nil, &EvalError{Token: callTok, ErrorMsg: fmt.Sprintf("partial function %s has no target implementation", p.Name)}
}

func runtimeBuiltinNodeTag(n ast.Node) string {
	switch v := n.(type) {
	case *ast.List:
		return "List"
	case *ast.Vector:
		return "Vec"
	case *ast.Map:
		return "Map"
	case *ast.String:
		return "Str"
	case *ast.Bytes:
		return "Bytes"
	case *ast.Number:
		return "Int"
	case *ast.Float:
		return "Float"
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
	case *ast.AtomValue:
		return "Atom"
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
	case *ast.MapType:
		return "Map"
	case *ast.StrType:
		return "Str"
	case *ast.BytesType:
		return "Bytes"
	case *ast.IntType:
		return "Int"
	case *ast.FloatType:
		return "Float"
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
	case *ast.AtomType:
		return "Atom"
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
