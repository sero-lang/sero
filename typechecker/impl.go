package typechecker

import (
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

type pendingImplMethod struct {
	clauseIdx  int
	clauseList *ast.List
	methodSym  *ast.Symbol
	argsNode   ast.Node
	bodyExprs  *ast.List
	spec       *ast.ProtocolMethodSpec
	pf         *ast.ProtocolFn
	impl       *ast.ProtocolImpl
	bodySig    *ast.FnType
	paramPats  []ast.Node
	hasSpread  bool
	body       *ast.List
	isDefault  bool
	tok        *tokens.Token
	retTok     *tokens.Token
}

// checkImpl statically validates and lowers an `impl` block. If the target is not a Protocol,
// it delegates to checkInherentImpl (`impl Type`). For protocol impls, it checks
// super-constraints, non-overlap coherence, function completeness, and body types,
// rolling back protocol state via restoreProtocol if any function fails.
func (c *Checker) checkImpl(form *ast.List, first ast.Node, rest *ast.List, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	if len(rest.Value) < 2 {
		return nil, nil, typeErr(first.GetToken(), "impl requires a protocol or nominal type target and function definitions")
	}

	// Route `impl Type` / `impl (Box t)` (type functions) when the head is not a Protocol.
	var proto *ast.Protocol
	if b, found, err := resolveNamedBinding(rest.Value[0], env); err != nil {
		return nil, nil, err
	} else if found && b.Kind == BindProtocol {
		proto = env.CloneProtocol(b.Def.(*ast.Protocol))
		if merged := env.ProtocolByIdentity(proto); merged != nil {
			proto = merged
		}
	} else {
		return c.checkInherentImpl(form, first, rest, env)
	}

	hdr, err := ParseImplHeader(first, rest, proto, env)
	if err != nil {
		return nil, nil, err
	}
	if c.Observer != nil {
		if protoSym, ok := rest.Value[0].(*ast.Symbol); ok {
			if b, mod, mem, _, isMod, rErr := resolveModuleMemberDetail(protoSym, env); isMod && rErr == nil {
				c.observeSymbolRef(protoSym, b, mod, mem, env)
			} else if b, ok := env.Get(protoSym.Value); ok {
				c.observeSymbolRef(protoSym, b, nil, "", env)
			}
		}
		for i := 1; i < len(rest.Value)-len(hdr.MethodClauses); i++ {
			c.observeTypeExpr(rest.Value[i], env)
		}
	}

	// Enforce Rust-style package orphan rule when the protocol does not already
	// implement this exact type tuple (so duplicate built-in impls like `impl Eq Int`
	// still report their duplicate-coherence error cleanly).
	if !protoAlreadyImplsTuple(proto, hdr.ArgTypes) {
		if err := c.checkProtocolOrphanRule(first.GetToken(), proto, hdr.ArgTypes); err != nil {
			return nil, nil, err
		}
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
			return nil, nil, typeErr(first.GetToken(), "impl %s: unknown super-protocol '%s'", proto.Name.Value, sc.ProtocolName)
		}
		if err := checkConcreteConstraint(superProto, instSC.Args, constraintEnv); err != nil {
			return nil, nil, typeErr(first.GetToken(), "impl %s %s requires %s: %v",
				proto.Name.Value, formatTypeNames(hdr.ArgTypes), instSC.String(), err)
		}
	}

	allHaveDefaults := true
	for _, spec := range proto.MethodList {
		if !spec.HasDefault() {
			allHaveDefaults = false
			break
		}
	}
	if len(hdr.MethodClauses) == 0 && !allHaveDefaults {
		return nil, nil, typeErr(first.GetToken(), "impl %s requires function definitions", proto.Name.Value)
	}

	// Parse and validate every `defn` clause before registering anything.
	seen := make(map[string]bool, len(proto.MethodList))
	pending := make([]*pendingImplMethod, 0, len(hdr.MethodClauses))

	// Track any NominalDefs/EnumDefs at receiver position 0 so we check collisions and link ProtocolFns.
	nominalReceivers := make(map[ast.MethodHost]bool)
	var pendingFnDoc *ast.PendingDoc
	clauseStartIdx := len(rest.Value) - len(hdr.MethodClauses)
	for ci, clause := range hdr.MethodClauses {
		if dl, isDoc := IsDocForm(clause); isDoc {
			docText, docTok, err := ParseDocForm(dl)
			if err != nil {
				return nil, nil, err
			}
			if pendingFnDoc != nil {
				return nil, nil, typeErr(docTok, "duplicate doc comment in impl %s", proto.Name.Value)
			}
			pendingFnDoc = &ast.PendingDoc{Text: docText, Token: docTok}
			continue
		}
		clauseList, ok := clause.(*ast.List)
		if !ok || len(clauseList.Value) < 4 || ast.Car(clauseList).TokenLiteral() != "defn" {
			return nil, nil, typeErr(nodeToken(clause, first.GetToken()), "impl %s clauses must be (defn name [args...] body...)", proto.Name.Value)
		}
		fnRest := ast.Cdr(clauseList)
		methodSym, ok := fnRest.Value[0].(*ast.Symbol)
		if !ok {
			return nil, nil, typeErr(fnRest.Value[0].GetToken(), "expected a symbol for function name in impl, got %T", fnRest.Value[0])
		}
		spec, exists := proto.Methods[methodSym.Value]
		if !exists {
			return nil, nil, typeErr(methodSym.GetToken(), "method '%s' is not declared in protocol %s", methodSym.Value, proto.Name.Value)
		}
		if seen[methodSym.Value] {
			return nil, nil, typeErr(methodSym.GetToken(), "duplicate method '%s' in impl %s", methodSym.Value, proto.Name.Value)
		}
		seen[methodSym.Value] = true

		bodySig := hdr.BodySigs[methodSym.Value]
		callSig := hdr.CallSigs[methodSym.Value]
		argsNode := fnRest.Value[1]
		paramPats, normArgs, hasSpread, err := ast.ParseParamPatterns(argsNode, bodySig)
		if err != nil {
			return nil, nil, typeErr(argsNode.GetToken(), "impl %s.%s: %v", proto.Name.Value, methodSym.Value, err)
		}

		pf := proto.Fns[methodSym.Value]
		bodyExprs := ast.Cdr(ast.Cdr(fnRest))
		body := ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, bodyExprs)
		clauseTok := nodeToken(clauseList, first.GetToken())
		retTok := clauseTok
		if len(bodyExprs.Value) > 0 {
			retTok = nodeToken(bodyExprs.Value[len(bodyExprs.Value)-1], clauseTok)
		}
		var fnDoc string
		if pendingFnDoc != nil {
			fnDoc = pendingFnDoc.Text
			pendingFnDoc = nil
		}
		fnNode := &ast.Fn{
			Token:     clauseTok,
			Name:      methodSym.Value,
			Doc:       fnDoc,
			Args:      argsNode,
			Body:      body,
			Type:      callSig,
			ParamPats: paramPats,
			NormArgs:  normArgs,
			HasSpread: hasSpread,
		}
		impl := pf.BuildProtocolImplForTargets(fnNode, callSig, hdr.ArgTypes)
		impl.DictConstraints = ast.FilterDictConstraints(hdr.ImplConstraints)
		if len(impl.DispatchTypes) > 0 {
			if host := methodHostOfType(impl.DispatchTypes[0]); host != nil {
				if err := checkNominalMemberCollision(methodSym.GetToken(), host, methodSym.Value, env, false); err != nil {
					return nil, nil, err
				}
				nominalReceivers[host] = true
			} else if tag, ok := builtinMethodTypeTag(impl.DispatchTypes[0]); ok {
				if _, hasBuiltin := env.GetBuiltinMethod(tag, methodSym.Value); hasBuiltin {
					return nil, nil, typeErr(methodSym.GetToken(), "protocol function '%s' collides with built-in function '%s' on %s",
						methodSym.Value, methodSym.Value, tag)
				}
			}
		}
		if pf.HasDispatchKey(impl.DispatchKey) {
			return nil, nil, typeErr(clauseTok, "duplicate implementation of protocol %s method %s for [%s]",
				proto.Name.Value, methodSym.Value, formatTypeNames(impl.DispatchTypes))
		}
		for _, existing := range pf.AllImpls {
			if dispatchTuplesOverlapForSpec(impl.DispatchTypes, existing.DispatchTypes, spec.IsAssociated()) {
				return nil, nil, typeErr(clauseTok, "overlapping implementation of protocol %s method %s for [%s] conflicts with existing implementation for [%s]",
					proto.Name.Value, methodSym.Value, formatTypeNames(impl.DispatchTypes), formatTypeNames(existing.DispatchTypes))
			}
		}

		pending = append(pending, &pendingImplMethod{
			clauseIdx:  clauseStartIdx + ci,
			clauseList: clauseList,
			methodSym:  methodSym,
			argsNode:   argsNode,
			bodyExprs:  bodyExprs,
			spec:       spec,
			pf:         pf,
			impl:       impl,
			bodySig:    bodySig,
			paramPats:  paramPats,
			hasSpread:  hasSpread,
			body:       body,
			tok:        clauseTok,
			retTok:     retTok,
		})
	}
	if pendingFnDoc != nil {
		return nil, nil, typeErr(pendingFnDoc.Token, "dangling doc comment at end of impl %s", proto.Name.Value)
	}

	// Completeness check: synthesize default implementations for omitted methods that provide
	// a default body, and report any required methods that are still missing.
	var missing []string
	for _, spec := range proto.MethodList {
		if seen[spec.Name] {
			continue
		}
		if !spec.HasDefault() {
			missing = append(missing, spec.Name)
			continue
		}
		pf := proto.Fns[spec.Name]
		callSig := hdr.CallSigs[spec.Name]
		impl := pf.BuildProtocolImplForTargets(spec.DefaultFn, callSig, hdr.ArgTypes)
		impl.NativeFn = spec.DefaultNativeFn
		if len(impl.DispatchTypes) > 0 {
			if host := methodHostOfType(impl.DispatchTypes[0]); host != nil {
				if err := checkNominalMemberCollision(first.GetToken(), host, spec.Name, env, false); err != nil {
					return nil, nil, err
				}
				nominalReceivers[host] = true
			} else if tag, ok := builtinMethodTypeTag(impl.DispatchTypes[0]); ok {
				if _, hasBuiltin := env.GetBuiltinMethod(tag, spec.Name); hasBuiltin {
					return nil, nil, typeErr(first.GetToken(), "protocol function '%s' collides with built-in function '%s' on %s",
						spec.Name, spec.Name, tag)
				}
			}
		}
		if pf.HasDispatchKey(impl.DispatchKey) {
			return nil, nil, typeErr(first.GetToken(), "duplicate implementation of protocol %s method %s for [%s]",
				proto.Name.Value, spec.Name, formatTypeNames(impl.DispatchTypes))
		}
		for _, existing := range pf.AllImpls {
			if dispatchTuplesOverlapForSpec(impl.DispatchTypes, existing.DispatchTypes, spec.IsAssociated()) {
				return nil, nil, typeErr(first.GetToken(), "overlapping implementation of protocol %s method %s for [%s] conflicts with existing implementation for [%s]",
					proto.Name.Value, spec.Name, formatTypeNames(impl.DispatchTypes), formatTypeNames(existing.DispatchTypes))
			}
		}
		pending = append(pending, &pendingImplMethod{
			spec:      spec,
			pf:        pf,
			impl:      impl,
			isDefault: true,
			tok:       first.GetToken(),
		})
	}
	if len(missing) > 0 {
		return nil, nil, typeErr(first.GetToken(), "incomplete impl for protocol %s: missing method(s) %s",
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
			return nil, nil, typeErr(pm.tok, "%v", err)
		}
		if len(pm.impl.DispatchTypes) > 0 {
			if host := methodHostOfType(pm.impl.DispatchTypes[0]); host != nil {
				env.AddNominalProtocolFn(host, pm.spec.Name, pm.pf)
			}
		}
	}
	proto.RegisterImplRule(hdr.ImplTypeParams, hdr.ArgTypes, hdr.ImplConstraints)
	env.RegisterProtocol(proto)

	loweredRest := make([]ast.Node, len(rest.Value))
	copy(loweredRest, rest.Value)

	// Statically type-check and lower every explicit method body against its body signature with impl & method constraints active.
	for _, pm := range pending {
		if pm.isDefault {
			continue
		}
		if c.Observer != nil {
			c.observeDef(DefEvent{
				Kind:         DefImplMethod,
				Name:         pm.methodSym.Value,
				Token:        pm.methodSym.GetToken(),
				FormToken:    pm.tok,
				EndToken:     formLastToken(pm.clauseList),
				Type:         pm.bodySig,
				Doc:          pm.spec.Doc,
				OwnerKey:     proto.ModuleKey,
				OwnerName:    proto.Name.Value,
				ScopeID:      env.ScopeID(),
				DefNode:      proto,
				IsAssociated: pm.spec.IsAssociated(),
			})
		}
		parentEnv := env
		if len(hdr.ImplTypeParams) > 0 || len(pm.bodySig.TypeParams) > 0 {
			typeParamEnv := env.Extend()
			for _, tp := range hdr.ImplTypeParams {
				tv := &ast.TypeVar{Token: pm.tok, Name: tp}
				typeParamEnv.SetReplace(tp, Binding{Kind: BindType, Type: tv, Def: tv})
			}
			for _, tp := range pm.bodySig.TypeParams {
				tv := &ast.TypeVar{Token: pm.tok, Name: tp}
				typeParamEnv.SetReplace(tp, Binding{Kind: BindType, Type: tv, Def: tv})
			}
			parentEnv = typeParamEnv
		}
		bodyEnv := parentEnv.Extend()
		bodyEnv.SetScopeID(c.nextScopeID())
		if err := c.bindParamPatternsObserved(bodyEnv, pm.paramPats, pm.bodySig, parentEnv, false); err != nil {
			if c.CollectErrors {
				c.recordError(err)
				continue
			}
			rollbackAll()
			return nil, nil, err
		}
		if len(hdr.ImplConstraints) > 0 {
			bodyEnv.AddConstraints(hdr.ImplConstraints...)
		}
		if len(pm.bodySig.Constraints) > 0 {
			bodyEnv.AddConstraints(pm.bodySig.Constraints...)
		}
		allDictConstraints := append(
			append([]*ast.TypeConstraint(nil), hdr.ImplConstraints...),
			pm.bodySig.Constraints...,
		)
		dictCount := bindDictConstraintsInEnv(bodyEnv, allDictConstraints)
		loweredBody, bodyType, err := c.checkExprWithExpected(pm.body, pm.bodySig.ReturnType, bodyEnv)
		c.observeScope(pm.tok, formLastToken(pm.clauseList), bodyEnv.ScopeID(), bodyEnv)
		if err != nil {
			if c.CollectErrors {
				c.recordError(err)
				continue
			}
			rollbackAll()
			return nil, nil, err
		}
		if err := checkNoDanglingDoc(bodyEnv, "block"); err != nil {
			if c.CollectErrors {
				c.recordError(err)
				bodyEnv.ClearPendingDoc()
			} else {
				rollbackAll()
				return nil, nil, err
			}
		}
		if !isAssignableInEnv(bodyType, pm.bodySig.ReturnType, bodyEnv) {
			err := typeErr(pm.retTok, "impl %s.%s: return type mismatch: expected %s, got %s",
				proto.Name.Value, pm.spec.Name, ast.TypeName(pm.bodySig.ReturnType), ast.TypeName(bodyType))
			if c.CollectErrors {
				c.recordError(err)
				continue
			}
			rollbackAll()
			return nil, nil, err
		}
		loweredExprs := unwrapDoBody(loweredBody, pm.bodyExprs)
		fnTail := make([]ast.Node, 2+len(loweredExprs))
		fnTail[0] = pm.methodSym
		fnTail[1] = prependDictParams(pm.argsNode, dictCount)
		copy(fnTail[2:], loweredExprs)
		loweredRest[pm.clauseIdx] = rebuildListWithHead(pm.clauseList, pm.clauseList.Value[0], fnTail)
	}

	return rebuildListWithHead(form, first, loweredRest), ast.ANilType, nil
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

func displayPackageName(pkgID string) string {
	if pkgID == "" {
		return "<local>"
	}
	return pkgID
}

func protoAlreadyImplsTuple(proto *ast.Protocol, argTypes []ast.TypeAsserter) bool {
	if proto == nil {
		return false
	}
	canonKey := ast.CanonicalTupleTypeKey(argTypes)
	if proto.ImplTypeKeys[ast.TupleTypeKey(argTypes)] || proto.ImplTypeKeys[canonKey] {
		return true
	}
	for _, rule := range proto.ImplRules {
		if ast.CanonicalTupleTypeKey(rule.Args) == canonKey {
			return true
		}
	}
	return false
}

func (c *Checker) checkProtocolOrphanRule(tok *tokens.Token, proto *ast.Protocol, argTypes []ast.TypeAsserter) error {
	if proto == nil || proto.PackageID == c.CurrentPackageID {
		return nil
	}
	for _, arg := range argTypes {
		if typeContainsLocalDef(arg, c.CurrentPackageID, make(map[ast.TypeAsserter]bool)) {
			return nil
		}
	}
	return typeErr(tok,
		"orphan impl: cannot implement external protocol %s (from package %q) for external type(s) %s in package %q; either the protocol or a target nominal/enum type must be defined in the current package",
		proto.Name.Value, displayPackageName(proto.PackageID), formatTypeNames(argTypes), displayPackageName(c.CurrentPackageID))
}

func typeContainsLocalDef(t ast.TypeAsserter, currentPkg string, seen map[ast.TypeAsserter]bool) bool {
	if t == nil || seen[t] {
		return false
	}
	seen[t] = true
	defer delete(seen, t)

	switch v := t.(type) {
	case *ast.NominalType:
		if v.Def != nil && v.Def.PackageID == currentPkg {
			return true
		}
		for _, a := range v.TypeArgs {
			if typeContainsLocalDef(a, currentPkg, seen) {
				return true
			}
		}
		return false
	case *ast.EnumType:
		if v.Def != nil && v.Def.PackageID == currentPkg {
			return true
		}
		for _, a := range v.TypeArgs {
			if typeContainsLocalDef(a, currentPkg, seen) {
				return true
			}
		}
		return false
	case *ast.ListType:
		return typeContainsLocalDef(v.ElementType, currentPkg, seen)
	case *ast.VecType:
		return typeContainsLocalDef(v.ElementType, currentPkg, seen)
	case *ast.VecLiteralType:
		for _, el := range v.ElementType {
			if typeContainsLocalDef(el, currentPkg, seen) {
				return true
			}
		}
		return false
	case *ast.MapType:
		return typeContainsLocalDef(v.KeyType, currentPkg, seen) || typeContainsLocalDef(v.ValueType, currentPkg, seen)
	case *ast.StructType:
		for _, ft := range v.Entries {
			if typeContainsLocalDef(ft.Type, currentPkg, seen) {
				return true
			}
		}
		return false
	case *ast.Union:
		if v == ast.ExpType {
			return false
		}
		for _, vr := range v.Variants {
			if typeContainsLocalDef(vr, currentPkg, seen) {
				return true
			}
		}
		return false
	case *ast.FnType:
		for _, a := range v.Args {
			if typeContainsLocalDef(a, currentPkg, seen) {
				return true
			}
		}
		return typeContainsLocalDef(v.ReturnType, currentPkg, seen)
	case *ast.VariadicType:
		return typeContainsLocalDef(v.ElementType, currentPkg, seen)
	case *ast.ScopeType:
		return typeContainsLocalDef(v.ErrorType, currentPkg, seen)
	case *ast.TaskType:
		return typeContainsLocalDef(v.ElementType, currentPkg, seen)
	case *ast.ChanType:
		return typeContainsLocalDef(v.ElementType, currentPkg, seen)
	case *ast.SelectCaseType:
		return typeContainsLocalDef(v.ResultType, currentPkg, seen)
	case *ast.AtomType:
		return typeContainsLocalDef(v.ElementType, currentPkg, seen)
	default:
		return false
	}
}
