package typechecker

import (
	"strings"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

type pendingImplMethod struct {
	spec      *ast.ProtocolMethodSpec
	pf        *ast.ProtocolFn
	impl      *ast.ProtocolImpl
	bodySig   *ast.FnType
	paramPats []ast.Node
	hasSpread bool
	body      *ast.List
	tok       *tokens.Token
	retTok    *tokens.Token
}

// checkImpl statically validates an `impl` block. If the target is not a Protocol,
// it delegates to checkInherentImpl (`impl Type`). For protocol impls, it checks
// super-constraints, non-overlap coherence, method completeness, and body types,
// rolling back protocol state via restoreProtocol if any method fails.
func (c *Checker) checkImpl(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	if len(rest.Value) < 2 {
		return nil, typeErr(first.GetToken(), "impl requires a protocol or nominal type target and message definitions")
	}

	// Route `impl Type` / `impl (Box t)` (inherent messages) when the head is not a Protocol.
	var proto *ast.Protocol
	if b, found, err := resolveNamedBinding(rest.Value[0], env); err != nil {
		return nil, err
	} else if found && b.Kind == BindProtocol {
		proto = env.CloneProtocol(b.Def.(*ast.Protocol))
	} else {
		return c.checkInherentImpl(first, rest, env)
	}

	hdr, err := ParseImplHeader(first, rest, proto, env)
	if err != nil {
		return nil, err
	}

	// Verify protocol super-constraints (e.g. `protocol Ord [a]\n    where (Eq a)`),
	// with any impl-level `where` constraints active in scope.
	psubst := make(map[string]ast.TypeAsserter, len(proto.TypeParams))
	for i, tp := range proto.TypeParams {
		psubst[tp.Value] = hdr.ArgTypes[i]
	}
	constraintEnv := env
	if len(hdr.ImplConstraints) > 0 {
		constraintEnv = env.Extend()
		constraintEnv.AddConstraints(hdr.ImplConstraints...)
	}
	for _, sc := range proto.SuperConstraints {
		instSC := ast.SubstituteConstraint(sc, psubst)
		superProto := resolveProtocolInEnv(sc, env)
		if superProto == nil {
			return nil, typeErr(first.GetToken(), "impl %s: unknown super-protocol '%s'", proto.Name.Value, sc.ProtocolName)
		}
		if err := checkConcreteConstraint(superProto, instSC.Args, constraintEnv); err != nil {
			return nil, typeErr(first.GetToken(), "impl %s %s requires %s: %v",
				proto.Name.Value, formatTypeNames(hdr.ArgTypes), instSC.String(), err)
		}
	}

	if len(hdr.MethodClauses) == 0 {
		return nil, typeErr(first.GetToken(), "impl %s requires message definitions", proto.Name.Value)
	}

	// Parse and validate every `msg` clause before registering anything.
	seen := make(map[string]bool, len(proto.MethodList))
	pending := make([]*pendingImplMethod, 0, len(hdr.MethodClauses))

	// Track any NominalDefs/EnumDefs at receiver position 0 so we check collisions and link ProtocolFns.
	nominalReceivers := make(map[ast.MethodHost]bool)
	var pendingMsgDoc *ast.PendingDoc
	for _, clause := range hdr.MethodClauses {
		if dl, isDoc := IsDocForm(clause); isDoc {
			docText, docTok, err := ParseDocForm(dl)
			if err != nil {
				return nil, err
			}
			if pendingMsgDoc != nil {
				return nil, typeErr(docTok, "duplicate doc comment in impl %s", proto.Name.Value)
			}
			pendingMsgDoc = &ast.PendingDoc{Text: docText, Token: docTok}
			continue
		}
		clauseList, ok := clause.(*ast.List)
		if !ok || len(clauseList.Value) < 4 || ast.Car(clauseList).TokenLiteral() != "msg" {
			return nil, typeErr(nodeToken(clause, first.GetToken()), "impl %s clauses must be (msg name [args...] body...)", proto.Name.Value)
		}
		msgRest := ast.Cdr(clauseList)
		methodSym, ok := msgRest.Value[0].(*ast.Symbol)
		if !ok {
			return nil, typeErr(msgRest.Value[0].GetToken(), "expected a symbol for message name in impl, got %T", msgRest.Value[0])
		}
		spec, exists := proto.Methods[methodSym.Value]
		if !exists {
			return nil, typeErr(methodSym.GetToken(), "method '%s' is not declared in protocol %s", methodSym.Value, proto.Name.Value)
		}
		if seen[methodSym.Value] {
			return nil, typeErr(methodSym.GetToken(), "duplicate method '%s' in impl %s", methodSym.Value, proto.Name.Value)
		}
		seen[methodSym.Value] = true

		bodySig := hdr.BodySigs[methodSym.Value]
		callSig := hdr.CallSigs[methodSym.Value]
		argsNode := msgRest.Value[1]
		paramPats, normArgs, hasSpread, err := ast.ParseParamPatterns(argsNode, bodySig)
		if err != nil {
			return nil, typeErr(argsNode.GetToken(), "impl %s.%s: %v", proto.Name.Value, methodSym.Value, err)
		}

		pf := proto.Fns[methodSym.Value]
		bodyExprs := ast.Cdr(ast.Cdr(msgRest))
		body := ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, bodyExprs)
		clauseTok := nodeToken(clauseList, first.GetToken())
		retTok := clauseTok
		if len(bodyExprs.Value) > 0 {
			retTok = nodeToken(bodyExprs.Value[len(bodyExprs.Value)-1], clauseTok)
		}
		var msgDoc string
		if pendingMsgDoc != nil {
			msgDoc = pendingMsgDoc.Text
			pendingMsgDoc = nil
		}
		fnNode := &ast.Fn{
			Token:     clauseTok,
			Name:      methodSym.Value,
			Doc:       msgDoc,
			Args:      argsNode,
			Body:      body,
			Type:      callSig,
			ParamPats: paramPats,
			NormArgs:  normArgs,
			HasSpread: hasSpread,
		}
		impl := pf.BuildProtocolImpl(fnNode, callSig)
		if len(impl.DispatchTypes) > 0 {
			if host := methodHostOfType(impl.DispatchTypes[0]); host != nil {
				if err := checkNominalMemberCollision(methodSym.GetToken(), host, methodSym.Value, env, false); err != nil {
					return nil, err
				}
				nominalReceivers[host] = true
			} else if tag, ok := builtinMethodTypeTag(impl.DispatchTypes[0]); ok {
				if _, hasBuiltin := env.GetBuiltinMethod(tag, methodSym.Value); hasBuiltin {
					return nil, typeErr(methodSym.GetToken(), "protocol message '%s' collides with built-in message '%s' on %s",
						methodSym.Value, methodSym.Value, tag)
				}
			}
		}
		if pf.HasDispatchKey(impl.DispatchKey) {
			return nil, typeErr(clauseTok, "duplicate implementation of protocol %s method %s for [%s]",
				proto.Name.Value, methodSym.Value, formatTypeNames(impl.DispatchTypes))
		}
		for _, existing := range pf.AllImpls {
			if dispatchTuplesOverlap(impl.DispatchTypes, existing.DispatchTypes) {
				return nil, typeErr(clauseTok, "overlapping implementation of protocol %s method %s for [%s] conflicts with existing implementation for [%s]",
					proto.Name.Value, methodSym.Value, formatTypeNames(impl.DispatchTypes), formatTypeNames(existing.DispatchTypes))
			}
		}

		pending = append(pending, &pendingImplMethod{
			spec:      spec,
			pf:        pf,
			impl:      impl,
			bodySig:   bodySig,
			paramPats: paramPats,
			hasSpread: hasSpread,
			body:      body,
			tok:       clauseTok,
			retTok:    retTok,
		})
	}
	if pendingMsgDoc != nil {
		return nil, typeErr(pendingMsgDoc.Token, "dangling doc comment at end of impl %s", proto.Name.Value)
	}

	// Completeness check: every protocol method must be implemented.
	var missing []string
	for _, spec := range proto.MethodList {
		if !seen[spec.Name] {
			missing = append(missing, spec.Name)
		}
	}
	if len(missing) > 0 {
		return nil, typeErr(first.GetToken(), "incomplete impl for protocol %s: missing method(s) %s",
			proto.Name.Value, strings.Join(missing, ", "))
	}

	// Snapshot current protocol & nominal state so we can roll back cleanly if any msg body fails type checking.
	rollback := proto.Clone()
	nominalSnaps := make(map[ast.MethodHost]*nominalMethodTable, len(nominalReceivers))
	for def := range nominalReceivers {
		nominalSnaps[def] = env.SnapshotNominalTable(def)
	}
	rollbackAll := func() {
		restoreProtocol(proto, rollback)
		for def, snap := range nominalSnaps {
			env.RestoreNominalTable(def, snap)
		}
	}

	// Register provisionally so messages inside this impl can call each other recursively.
	for _, pm := range pending {
		if err := pm.pf.AddImpl(pm.impl); err != nil {
			rollbackAll()
			return nil, typeErr(pm.tok, "%v", err)
		}
		if len(pm.impl.DispatchTypes) > 0 {
			if host := methodHostOfType(pm.impl.DispatchTypes[0]); host != nil {
				env.AddNominalProtocolFn(host, pm.spec.Name, pm.pf)
			}
		}
	}
	proto.RegisterImplRule(hdr.ImplTypeParams, hdr.ArgTypes, hdr.ImplConstraints)
	env.RegisterProtocol(proto)

	// Statically type-check every message body against its body signature with impl & method constraints active.
	for _, pm := range pending {
		bodyEnv := env.Extend()
		if err := bindParamPatternsToTypeEnv(bodyEnv, pm.paramPats, pm.bodySig, env); err != nil {
			rollbackAll()
			return nil, err
		}
		if len(hdr.ImplConstraints) > 0 {
			bodyEnv.AddConstraints(hdr.ImplConstraints...)
		}
		if len(pm.bodySig.Constraints) > 0 {
			bodyEnv.AddConstraints(pm.bodySig.Constraints...)
		}
		bodyType, err := c.checkExprWithExpected(pm.body, pm.bodySig.ReturnType, bodyEnv)
		if err != nil {
			rollbackAll()
			return nil, err
		}
		if err := checkNoDanglingDoc(bodyEnv, "block"); err != nil {
			rollbackAll()
			return nil, err
		}
		if !isAssignableInEnv(bodyType, pm.bodySig.ReturnType, bodyEnv) {
			rollbackAll()
			return nil, typeErr(pm.retTok, "impl %s.%s: return type mismatch: expected %s, got %s",
				proto.Name.Value, pm.spec.Name, ast.TypeName(pm.bodySig.ReturnType), ast.TypeName(bodyType))
		}
	}

	return ast.ANilType, nil
}

func methodHostOfType(t ast.TypeAsserter) ast.MethodHost {
	switch v := t.(type) {
	case *ast.NominalType:
		return v.Def
	case *ast.EnumType:
		return v.Def
	default:
		return nil
	}
}

func restoreProtocol(dst, snap *ast.Protocol) {
	dst.SuperConstraints = snap.SuperConstraints
	dst.ExactTypes = snap.ExactTypes
	dst.FallbackTypes = snap.FallbackTypes
	dst.ImplTypeKeys = snap.ImplTypeKeys
	dst.ImplTuples = snap.ImplTuples
	dst.ImplRules = snap.ImplRules
	for name, snapPF := range snap.Fns {
		if dstPF, ok := dst.Fns[name]; ok {
			dstPF.ExactImpls = snapPF.ExactImpls
			dstPF.FallbackImpls = snapPF.FallbackImpls
			dstPF.ByDispatchKey = snapPF.ByDispatchKey
			dstPF.AllImpls = snapPF.AllImpls
		}
	}
}
