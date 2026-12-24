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
			fnBody := ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, ast.Cdr(ast.Cdr(fnRest)))
			fnNode := &ast.Fn{
				Token:            clauseList.GetToken(),
				Name:             nameSym.Value,
				Doc:              fnDoc,
				Args:             argsNode,
				Body:             fnBody,
				Env:              env,
				Type:             callSig,
				ParamPats:        paramPats,
				NormArgs:         normArgs,
				HasSpread:        hasSpread,
				BodyImmutableEnv: !exprMutatesEnv(fnBody),
			}
			staged = append(staged, &ast.TypeFn{
				Token:        clauseList.GetToken(),
				NameToken:    nameSym.GetToken(),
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

func extractMethodHost(n ast.Node) ast.MethodHost {
	switch v := n.(type) {
	case ast.MethodHost:
		return v
	case *ast.NominalType:
		return v.Def
	case *ast.EnumType:
		return v.Def
	default:
		return nil
	}
}

func resolveNominalHostForRef(ref *ast.ResolvedRef, env *ast.Environment) ast.MethodHost {
	if ref == nil {
		return nil
	}
	if ref.Host != nil {
		return ref.Host
	}
	if ref.ModuleKey != "" {
		if mod, ok := moduleRegistery[ref.ModuleKey]; ok && mod != nil {
			if exported, exists := mod.Exports[ref.OwnerName]; exists {
				if host := extractMethodHost(exported); host != nil {
					return host
				}
			}
		}
	}
	if ref.OwnerName != "" {
		if raw, ok := env.Get(ref.OwnerName); ok {
			if host := extractMethodHost(raw); host != nil {
				return host
			}
		}
	}
	return nil
}

// resolveRuntimeProtocolForRef locates the live runtime *ast.ProtocolFn from a Phase 2
// *ast.ResolvedRef without scanning env.AllProtocols() in the common case.
func resolveRuntimeProtocolForRef(ref *ast.ResolvedRef, env *ast.Environment) *ast.ProtocolFn {
	if ref == nil {
		return nil
	}
	if ref.LiveProto != nil {
		if pf, ok := ref.LiveProto.Fns[ref.Name]; ok {
			return pf
		}
	}
	if ref.BuiltinProto != "" {
		if p := resolveRuntimeBuiltinProtocol(env, ref.BuiltinProto); p != nil {
			if pf, ok := p.Fns[ref.Name]; ok {
				return pf
			}
		}
	}
	if ref.OwnerName != "" {
		if raw, ok := env.Get(ref.OwnerName); ok {
			if p, isProto := raw.(*ast.Protocol); isProto {
				if ref.ModuleKey == "" || p.ModuleKey == ref.ModuleKey {
					if pf, exists := p.Fns[ref.Name]; exists {
						return pf
					}
				}
			}
		}
		if ref.ModuleKey != "" {
			if mod, ok := moduleRegistery[ref.ModuleKey]; ok && mod != nil {
				if exported, exists := mod.Exports[ref.OwnerName]; exists {
					if p, isProto := exported.(*ast.Protocol); isProto {
						if pf, ok := p.Fns[ref.Name]; ok {
							return pf
						}
					}
				}
			}
		}
		for _, p := range env.AllProtocols() {
			if p != nil && p.Name != nil && p.Name.Value == ref.OwnerName &&
				(ref.ModuleKey == "" || p.ModuleKey == ref.ModuleKey) {
				if pf, exists := p.Fns[ref.Name]; exists {
					return pf
				}
			}
		}
	}
	return nil
}

// evalResolvedRef evaluates a lowered *ast.ResolvedRef in value position
// (e.g. `Int.+`, `User.label`, `Printable.show`, `os/args`).
func evalResolvedRef(ref *ast.ResolvedRef, env *ast.Environment) (ast.Node, error) {
	switch ref.Kind {
	case ast.ResolvedModuleMember:
		return ref.ModuleValue, nil
	case ast.ResolvedNominalFn:
		if host := resolveNominalHostForRef(ref, env); host != nil {
			if m, exists := host.GetMethods()[ref.Name]; exists && m.Fn != nil {
				return m.Fn, nil
			}
		}
		return nil, &EvalError{Token: ref.GetToken(), ErrorMsg: fmt.Sprintf("type %s has no function '%s'", ref.OwnerName, ref.Name)}
	case ast.ResolvedBuiltinFn:
		if m, exists := env.GetBuiltinMethod(ref.BuiltinTag, ref.Name); exists && m.BuiltIn != nil {
			return m.BuiltIn, nil
		}
		return nil, &EvalError{Token: ref.GetToken(), ErrorMsg: fmt.Sprintf("type %s has no function '%s'", ref.BuiltinTag, ref.Name)}
	case ast.ResolvedProtocolFn:
		if pf := resolveRuntimeProtocolForRef(ref, env); pf != nil {
			if ref.IsAssociated {
				if impl := lookupProtocolImplByKey(pf, ref.ExactKey, ref.DispatchKey); impl != nil && impl.Fn != nil {
					return impl.Fn, nil
				}
				for _, p := range env.AllProtocols() {
					if p != nil && p.SameIdentity(pf.Protocol) {
						if impl := lookupProtocolImplByKey(p.Fns[ref.Name], ref.ExactKey, ref.DispatchKey); impl != nil && impl.Fn != nil {
							return impl.Fn, nil
						}
					}
				}
			}
			return pf, nil
		}
		return nil, &EvalError{Token: ref.GetToken(), ErrorMsg: fmt.Sprintf("protocol %s has no function '%s'", ref.OwnerName, ref.Name)}
	default:
		return nil, &EvalError{Token: ref.GetToken(), ErrorMsg: fmt.Sprintf("invalid resolved reference %s", ref.String())}
	}
}

// applyResolvedRef invokes a lowered call `(<ResolvedRef> args...)` directly in O(1).
func applyResolvedRef(ref *ast.ResolvedRef, params []ast.Node, env *ast.Environment, module *ast.Module, tc *TaskCtx, tail bool) (ast.Node, error) {
	callTok := ref.GetToken()
	switch ref.Kind {
	case ast.ResolvedModuleMember:
		return applyResolved(ref.ModuleValue, callTok, params, env, module, tc, tail)

	case ast.ResolvedBuiltinFn:
		m, exists := env.GetBuiltinMethod(ref.BuiltinTag, ref.Name)
		if !exists || m.BuiltIn == nil {
			return nil, &EvalError{Token: callTok, ErrorMsg: fmt.Sprintf("type %s has no function '%s'", ref.BuiltinTag, ref.Name)}
		}
		evaledParams, err := evalParams(params, env, tc)
		if err != nil {
			return nil, err
		}
		return applyBuiltIn(m.BuiltIn, evaledParams, callTok, env, tc)

	case ast.ResolvedNominalFn:
		evaledParams, err := evalParams(params, env, tc)
		if err != nil {
			return nil, err
		}
		if ref.Host != nil {
			if m, exists := ref.Host.GetMethods()[ref.Name]; exists && m.Fn != nil {
				return callFnOrBounce(m.Fn, evaledParams, callTok, env, tc, tail)
			}
		}
		if !ref.IsAssociated && len(evaledParams) > 0 {
			if nv, ok := evaledParams[0].(*ast.NominalValue); ok && nv.Def != nil {
				if m, exists := nv.Def.Methods[ref.Name]; exists && m.Fn != nil {
					return callFnOrBounce(m.Fn, evaledParams, callTok, env, tc, tail)
				}
			}
			if ev, ok := evaledParams[0].(*ast.EnumValue); ok && ev.Def != nil {
				if m, exists := ev.Def.Methods[ref.Name]; exists && m.Fn != nil {
					return callFnOrBounce(m.Fn, evaledParams, callTok, env, tc, tail)
				}
			}
		}
		if host := resolveNominalHostForRef(ref, env); host != nil {
			if m, exists := host.GetMethods()[ref.Name]; exists && m.Fn != nil {
				return callFnOrBounce(m.Fn, evaledParams, callTok, env, tc, tail)
			}
		}
		return nil, &EvalError{Token: callTok, ErrorMsg: fmt.Sprintf("type %s has no function '%s'", ref.OwnerName, ref.Name)}

	case ast.ResolvedProtocolFn:
		pf := resolveRuntimeProtocolForRef(ref, env)
		if pf == nil {
			return nil, &EvalError{Token: callTok, ErrorMsg: fmt.Sprintf("protocol %s has no function '%s'", ref.OwnerName, ref.Name)}
		}
		evaledParams, err := evalParams(params, env, tc)
		if err != nil {
			return nil, err
		}
		return invokeProtocolWithHint(pf, ref.ExactKey, ref.DispatchKey, evaledParams, callTok, env, tc, tail)

	default:
		return nil, &EvalError{Token: callTok, ErrorMsg: fmt.Sprintf("invalid resolved reference %s", ref.String())}
	}
}

// evalPartialExpr evaluates a lowered *ast.PartialExpr (`def f (expr).fn`):
// evaluates Receiver once eagerly and returns a *ast.PartialFn bound to Ref.
func evalPartialExpr(pe *ast.PartialExpr, env *ast.Environment, module *ast.Module, tc *TaskCtx) (ast.Node, error) {
	recv, err := evalRuntime(pe.Receiver, env, module, tc, false)
	if err != nil {
		return nil, err
	}
	ref := pe.Ref
	tok := pe.GetToken()
	var reboundSig *ast.FnType
	if ft, ok := pe.Type.(*ast.FnType); ok {
		if rebound, ok := rebindRuntimeNominalTypes(ft, env).(*ast.FnType); ok {
			reboundSig = rebound
		} else {
			reboundSig = ft
		}
	}

	switch ref.Kind {
	case ast.ResolvedNominalFn:
		if nv, ok := recv.(*ast.NominalValue); ok && nv.Def != nil {
			if m, exists := nv.Def.Methods[ref.Name]; exists {
				sig := reboundSig
				if sig == nil {
					mSig := m.Sig
					if nv.Type != nil {
						mSig = typechecker.InstantiateInherentMethodSig(m, nv.Type.TypeArgs)
					}
					sig = ast.StripReceiverFnType(mSig)
				}
				return &ast.PartialFn{
					Token:    tok,
					Name:     ref.Name,
					Receiver: nv,
					Fn:       m.Fn,
					Type:     sig,
				}, nil
			}
		}
		if ev, ok := recv.(*ast.EnumValue); ok && ev.Def != nil {
			if m, exists := ev.Def.Methods[ref.Name]; exists {
				sig := reboundSig
				if sig == nil {
					mSig := m.Sig
					if ev.Type != nil {
						mSig = typechecker.InstantiateInherentMethodSig(m, ev.Type.TypeArgs)
					}
					sig = ast.StripReceiverFnType(mSig)
				}
				return &ast.PartialFn{
					Token:    tok,
					Name:     ref.Name,
					Receiver: ev,
					Fn:       m.Fn,
					Type:     sig,
				}, nil
			}
		}
		if host := resolveNominalHostForRef(ref, env); host != nil {
			if m, exists := host.GetMethods()[ref.Name]; exists {
				sig := reboundSig
				if sig == nil {
					sig = ast.StripReceiverFnType(m.Sig)
				}
				return &ast.PartialFn{
					Token:    tok,
					Name:     ref.Name,
					Receiver: recv,
					Fn:       m.Fn,
					Type:     sig,
				}, nil
			}
		}
		return nil, &EvalError{Token: tok, ErrorMsg: fmt.Sprintf("type %s has no function '%s'", ref.OwnerName, ref.Name)}

	case ast.ResolvedBuiltinFn:
		if m, exists := env.GetBuiltinMethod(ref.BuiltinTag, ref.Name); exists && m.BuiltIn != nil {
			sig := reboundSig
			if sig == nil {
				sig = ast.StripReceiverFnType(m.Sig)
			}
			return &ast.PartialFn{
				Token:    tok,
				Name:     ref.Name,
				Receiver: recv,
				BuiltIn:  m.BuiltIn,
				Type:     sig,
			}, nil
		}
		return nil, &EvalError{Token: tok, ErrorMsg: fmt.Sprintf("type %s has no function '%s'", ref.BuiltinTag, ref.Name)}

	case ast.ResolvedProtocolFn:
		if pf := resolveRuntimeProtocolForRef(ref, env); pf != nil {
			sig := reboundSig
			if sig == nil {
				sig = partialProtocolSig(pf, ref.ExactKey, ref.DispatchKey, recv)
			}
			return &ast.PartialFn{
				Token:       tok,
				Name:        ref.Name,
				Receiver:    recv,
				ProtocolFn:  pf,
				ExactKey:    ref.ExactKey,
				DispatchKey: ref.DispatchKey,
				Type:        sig,
			}, nil
		}
		return nil, &EvalError{Token: tok, ErrorMsg: fmt.Sprintf("protocol %s has no function '%s'", ref.OwnerName, ref.Name)}

	default:
		return nil, &EvalError{Token: tok, ErrorMsg: fmt.Sprintf("invalid partial target %s", ref.String())}
	}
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
	if pf.Spec.IsAssociated() {
		for _, p := range env.AllProtocols() {
			if p != nil && p.SameIdentity(pf.Protocol) {
				if impl := lookupProtocolImplByKey(p.Fns[pf.Name], exactKey, dispatchKey); impl != nil {
					return invokeProtocolImpl(p.Fns[pf.Name], impl, allArgs, callTok, env, tc, tail)
				}
			}
		}
		return nil, &EvalError{
			Token:    callTok,
			ErrorMsg: fmt.Sprintf("%s: no implementation of associated protocol %s.%s for key %q", pf.Name, pf.Protocol.Name.Value, pf.Name, dispatchKey),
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
