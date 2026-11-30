package typechecker

import (
	"strings"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

func (c *Checker) checkProtocol(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	if len(rest.Value) < 3 {
		return nil, typeErr(first.GetToken(), "protocol requires a name, a type parameter vector, and at least one method anno")
	}

	nameSym, ok := rest.Value[0].(*ast.Symbol)
	if !ok {
		return nil, typeErr(rest.Value[0].GetToken(), "expected a symbol for protocol name, got %T", rest.Value[0])
	}
	if !ast.IsUppercaseIdent(nameSym.Value) {
		return nil, typeErr(nameSym.GetToken(), "protocol name '%s' must start with an uppercase letter", nameSym.Value)
	}
	if _, exists := env.GetLocal(nameSym.Value); exists {
		return nil, typeErr(nameSym.GetToken(), "redefinition of '%s'", nameSym.Value)
	}

	paramsVec, ok := rest.Value[1].(*ast.Vector)
	if !ok || len(paramsVec.Value) == 0 {
		return nil, typeErr(rest.Value[1].GetToken(), "protocol %s requires a non-empty vector of type parameters", nameSym.Value)
	}

	typeParams := make([]*ast.Symbol, 0, len(paramsVec.Value))
	typeParamSet := make(map[string]bool, len(paramsVec.Value))
	placeholderEnv := env.Extend()
	for _, p := range paramsVec.Value {
		sym, ok := p.(*ast.Symbol)
		if !ok {
			return nil, typeErr(p.GetToken(), "expected a symbol in protocol type parameters, got %T", p)
		}
		if !ast.IsLowercaseIdent(sym.Value) {
			return nil, typeErr(sym.GetToken(), "protocol type parameter '%s' must start with a lowercase letter", sym.Value)
		}
		if typeParamSet[sym.Value] {
			return nil, typeErr(sym.GetToken(), "duplicate type parameter '%s' in protocol %s", sym.Value, nameSym.Value)
		}
		typeParamSet[sym.Value] = true
		typeParams = append(typeParams, sym)
		tv := &ast.TypeVar{Token: sym.GetToken(), Name: sym.Value}
		placeholderEnv.SetReplace(sym.Value, Binding{Kind: BindType, Type: tv, Def: tv})
	}

	proto := &ast.Protocol{
		Token:        first.GetToken(),
		Name:         nameSym,
		TypeParams:   typeParams,
		Methods:      make(map[string]*ast.ProtocolMethodSpec),
		Fns:          make(map[string]*ast.ProtocolFn),
		ExactTypes:   make(map[string]bool),
		ImplTypeKeys: make(map[string]bool),
	}

	bodyClauses := rest.Value[2:]
	for len(bodyClauses) > 0 {
		whereList, isWhere := IsWhereClause(bodyClauses[0])
		if !isWhere {
			break
		}
		superConstraints, err := ParseWhereClause(whereList, placeholderEnv)
		if err != nil {
			return nil, err
		}
		proto.SuperConstraints = append(proto.SuperConstraints, superConstraints...)
		bodyClauses = bodyClauses[1:]
	}
	if len(bodyClauses) == 0 {
		return nil, typeErr(first.GetToken(), "protocol %s requires at least one method anno", nameSym.Value)
	}

	for _, clause := range bodyClauses {
		clauseList, ok := clause.(*ast.List)
		if !ok || len(clauseList.Value) == 0 || ast.Car(clauseList).TokenLiteral() != "anno" {
			return nil, typeErr(nodeToken(clause, first.GetToken()), "protocol %s body clauses must be 'anno' method declarations", nameSym.Value)
		}
		spec, err := parseProtocolMethodAnno(clauseList, nameSym.Value, typeParamSet, placeholderEnv)
		if err != nil {
			return nil, err
		}
		if _, dup := proto.Methods[spec.Name]; dup {
			return nil, typeErr(nodeToken(clauseList, first.GetToken()), "duplicate method '%s' in protocol %s", spec.Name, nameSym.Value)
		}
		proto.MethodList = append(proto.MethodList, spec)
		proto.Methods[spec.Name] = spec
		proto.Fns[spec.Name] = ast.NewProtocolFn(nodeToken(clauseList, first.GetToken()), proto, spec)
	}

	// Commit protocol into env; protocol messages are invoked via `receiver.msg` / `Protocol.msg`
	// and do not pollute the flat function scope.
	env.MarkLocalProtocol(proto)
	if err := env.Set(nameSym.Value, Binding{Kind: BindProtocol, Type: proto, Def: proto}); err != nil {
		return nil, typeErr(nameSym.GetToken(), "%v", err)
	}
	env.RegisterProtocol(proto)

	return proto, nil
}

// parseProtocolMethodAnno validates one `anno` clause inside a `protocol` block.
func parseProtocolMethodAnno(clause *ast.List, protoName string, typeParamSet map[string]bool, placeholderEnv *TypeEnv) (*ast.ProtocolMethodSpec, error) {
	sigParts := ast.Cdr(clause).Value
	var rawWhere *ast.List
	if len(sigParts) >= 3 {
		if wl, ok := IsWhereClause(sigParts[len(sigParts)-1]); ok {
			rawWhere = wl
			sigParts = sigParts[:len(sigParts)-1]
		}
	}
	if len(sigParts) < 2 || len(sigParts) > 3 {
		return nil, typeErr(nodeToken(clause, nil), "protocol method anno requires (anno name [ArgTypes] ReturnType) or (anno name (Fn [ArgTypes] ReturnType))")
	}
	methodSym, ok := sigParts[0].(*ast.Symbol)
	if !ok {
		return nil, typeErr(sigParts[0].GetToken(), "expected a symbol for protocol method name, got %T", sigParts[0])
	}

	var rawArgs *ast.Vector
	var rawReturn ast.Node

	if len(sigParts) == 3 {
		argsVec, ok := sigParts[1].(*ast.Vector)
		if !ok {
			return nil, typeErr(sigParts[1].GetToken(), "expected a vector of argument types in protocol method anno, got %T", sigParts[1])
		}
		rawArgs = argsVec
		rawReturn = sigParts[2]
	} else {
		fnList, ok := sigParts[1].(*ast.List)
		if !ok || len(fnList.Value) != 3 || ast.Car(fnList).TokenLiteral() != "Fn" {
			return nil, typeErr(sigParts[1].GetToken(), "2-arg protocol method anno requires (Fn [ArgTypes] ReturnType)")
		}
		argsVec, ok := fnList.Value[1].(*ast.Vector)
		if !ok {
			return nil, typeErr(fnList.Value[1].GetToken(), "expected a vector of argument types in Fn, got %T", fnList.Value[1])
		}
		rawArgs = argsVec
		rawReturn = fnList.Value[2]
	}

	// Validate all type references, method-local lowercase type vars, and optional where clauses eagerly.
	if _, err := EvalGenericFnType(clause.GetToken(), methodSym, rawArgs, rawReturn, rawWhere, placeholderEnv, typeParamSet); err != nil {
		return nil, err
	}

	dispatchIndices, minArity, isVariadic, err := ast.FindDispatchIndices(rawArgs, typeParamSet)
	if err != nil {
		return nil, typeErr(rawArgs.GetToken(), "protocol %s method %s: %v", protoName, methodSym.Value, err)
	}
	if len(dispatchIndices) == 0 || dispatchIndices[0] != 0 {
		return nil, typeErr(rawArgs.GetToken(), "protocol %s method %s must reference a protocol type parameter in its first argument (receiver) position", protoName, methodSym.Value)
	}

	return &ast.ProtocolMethodSpec{
		Name:            methodSym.Value,
		RawArgs:         rawArgs,
		RawReturn:       rawReturn,
		RawWhere:        rawWhere,
		DispatchIndices: dispatchIndices,
		MinArity:        minArity,
		IsVariadic:      isVariadic,
	}, nil
}

type pendingImplMethod struct {
	spec      *ast.ProtocolMethodSpec
	pf        *ast.ProtocolFn
	impl      *ast.ProtocolImpl
	bodySig   *ast.FnType
	normArgs  []string
	hasSpread bool
	body      *ast.List
	tok       *tokens.Token
	retTok    *tokens.Token
}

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

	// Track any NominalDefs at receiver position 0 so we check collisions and link ProtocolFns.
	nominalReceivers := make(map[*ast.NominalDef]bool)
	for _, clause := range hdr.MethodClauses {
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
		normArgs, hasSpread, err := ast.ParseDefnParams(argsNode, bodySig)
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
		fnNode := &ast.Fn{
			Token:     clauseTok,
			Name:      methodSym.Value,
			Args:      argsNode,
			Body:      body,
			Type:      callSig,
			NormArgs:  normArgs,
			HasSpread: hasSpread,
		}
		impl := pf.BuildProtocolImpl(fnNode, callSig)
		if len(impl.DispatchTypes) > 0 {
			if nt, ok := impl.DispatchTypes[0].(*ast.NominalType); ok {
				if err := checkNominalMemberCollision(methodSym.GetToken(), nt.Def, methodSym.Value, env, false); err != nil {
					return nil, err
				}
				nominalReceivers[nt.Def] = true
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
			normArgs:  normArgs,
			hasSpread: hasSpread,
			body:      body,
			tok:       clauseTok,
			retTok:    retTok,
		})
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
	nominalSnaps := make(map[*ast.NominalDef]*nominalMethodTable, len(nominalReceivers))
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
			if nt, ok := pm.impl.DispatchTypes[0].(*ast.NominalType); ok {
				env.AddNominalProtocolFn(nt.Def, pm.spec.Name, pm.pf)
			}
		}
	}
	proto.RegisterImplRule(hdr.ImplTypeParams, hdr.ArgTypes, hdr.ImplConstraints)
	env.RegisterProtocol(proto)

	// Statically type-check every message body against its body signature with impl & method constraints active.
	for _, pm := range pending {
		bodyEnv := env.Extend()
		bindParamsToTypeEnv(bodyEnv, pm.normArgs, pm.bodySig)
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
		if !isAssignableInEnv(bodyType, pm.bodySig.ReturnType, bodyEnv) {
			rollbackAll()
			return nil, typeErr(pm.retTok, "impl %s.%s: return type mismatch: expected %s, got %s",
				proto.Name.Value, pm.spec.Name, ast.TypeName(pm.bodySig.ReturnType), ast.TypeName(bodyType))
		}
	}

	return ast.ANilType, nil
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

func (c *Checker) checkProtocolCall(callTok *tokens.Token, pf *ast.ProtocolFn, argNodes []ast.Node, argTypes []ast.TypeAsserter, env *TypeEnv) (ast.TypeAsserter, error) {
	if err := pf.CheckArity(len(argTypes)); err != nil {
		return nil, typeErr(callTok, "%v", err)
	}

	dispatchArgTypes := make([]ast.TypeAsserter, len(pf.Spec.DispatchIndices))
	hasTypeVarDispatch := false
	hasNilDispatch := false
	hasConcreteDispatch := false
	for i, idx := range pf.Spec.DispatchIndices {
		dispatchArgTypes[i] = argTypes[idx]
		if argTypes[idx] == nil {
			hasNilDispatch = true
			continue
		}
		hasConcreteDispatch = true
		if ast.ContainsTypeVar(argTypes[idx]) {
			hasTypeVarDispatch = true
		}
	}

	resolveAndCheckSig := func(sig *ast.FnType) (ast.TypeAsserter, error) {
		if sig.IsGeneric() {
			return c.checkGenericCall(callTok, pf.Name, sig, argNodes, argTypes, env)
		}
		resolvedArgs, err := c.fillDeferredFnArgs(sig, argNodes, argTypes, env)
		if err != nil {
			return nil, err
		}
		if err := checkCallArgs(callTok, pf.Name, sig, argNodes, resolvedArgs, env); err != nil {
			return nil, err
		}
		return sig.ReturnType, nil
	}

	// If some dispatch arg is a deferred unannotated fn (e.g. `fold (fn [acc x] ...) 0 xs`
	// where `xs : IntList` uniquely determines `Foldable IntList Int`), resolve via non-nil positions.
	if hasNilDispatch {
		if !hasConcreteDispatch {
			return nil, typeErr(callTok, "%s: cannot dispatch protocol %s on unannotated anonymous fn; annotate parameter types", pf.Name, pf.Protocol.Name.Value)
		}
		if hasTypeVarDispatch {
			sig, ok, err := c.resolveProtocolSigFromConstraintsPartial(pf, dispatchArgTypes, env)
			if err != nil {
				return nil, typeErr(callTok, "%v", err)
			}
			if ok {
				return resolveAndCheckSig(sig)
			}
		}
		var matches []*ast.ProtocolImpl
		for _, impl := range pf.AllImpls {
			matched := true
			for i, dt := range dispatchArgTypes {
				if dt == nil {
					continue
				}
				if !ast.MatchesDispatchPattern(dt, impl.DispatchTypes[i]) {
					matched = false
					break
				}
			}
			if matched {
				matches = append(matches, impl)
			}
		}
		if len(matches) == 1 {
			return resolveAndCheckSig(matches[0].Sig)
		}
		if len(matches) == 0 {
			return nil, typeErr(callTok, "%s: no implementation of protocol %s matching known arguments", pf.Name, pf.Protocol.Name.Value)
		}
		return nil, typeErr(callTok, "%s: ambiguous dispatch for protocol %s with unannotated anonymous fn; annotate parameter types", pf.Name, pf.Protocol.Name.Value)
	}

	// Case A0: Generic constraint dispatch (dispatch args contain rigid TypeVars from an enclosing generic fn).
	// If no active constraint matches, fall through to Case B (e.g. recursive call inside a concrete impl
	// whose method introduces a method-local TypeVar like `fold [(Fn [b Int] b) b IntList] b`).
	if hasTypeVarDispatch {
		sig, ok, err := c.resolveProtocolSigFromConstraints(pf, dispatchArgTypes, env)
		if err != nil {
			return nil, typeErr(callTok, "%v", err)
		}
		if ok {
			return resolveAndCheckSig(sig)
		}
	}

	// Case A: 1-parameter protocol value (e.g. x : Printable passed to show/describe).
	if len(pf.Protocol.TypeParams) == 1 {
		hasProtocolArg := false
		for _, dt := range dispatchArgTypes {
			if p, ok := dt.(*ast.Protocol); ok && p.Name.Value == pf.Protocol.Name.Value {
				hasProtocolArg = true
				break
			}
		}
		if hasProtocolArg {
			if len(pf.Spec.DispatchIndices) > 1 {
				return nil, typeErr(callTok,
					"%s: cannot call multi-position protocol method %s.%s on existential protocol type %s; use a constrained generic with (where (%s a)) instead",
					pf.Name, pf.Protocol.Name.Value, pf.Name, pf.Protocol.Name.Value, pf.Protocol.Name.Value)
			}
			typeEnv := env.Extend()
			protoParamSet := map[string]bool{pf.Protocol.TypeParams[0].Value: true}
			typeEnv.SetReplace(pf.Protocol.TypeParams[0].Value, Binding{
				Kind: BindProtocol,
				Type: pf.Protocol,
				Def:  pf.Protocol,
			})
			abstractSig, err := EvalGenericFnType(callTok, &ast.Symbol{Value: pf.Name}, pf.Spec.RawArgs, pf.Spec.RawReturn, pf.Spec.RawWhere, typeEnv, protoParamSet)
			if err != nil {
				return nil, err
			}
			return resolveAndCheckSig(abstractSig)
		}
	}

	// Case B0: Built-in Eq (`CrossVariantFalse`) on Unions (including Maybe, Result, Expr),
	// concrete unnamed Structs (`{:a Int}`), or VecLiteralType tuples: enforce common assignable
	// type + full recursive Eq constraint (matching pairwise Eq semantics of `= : [a a ..a] Bool where (Eq a)`).
	if pf.Spec.CrossVariantFalse && len(dispatchArgTypes) == 2 && needsCrossVariantEqCheck(dispatchArgTypes[0], dispatchArgTypes[1]) {
		sig, err := resolveCrossVariantEqSig(callTok, pf, dispatchArgTypes, env)
		if err != nil {
			return nil, err
		}
		return resolveAndCheckSig(sig)
	}

	// Case B: Try direct static resolution first (covers concrete types AND explicit Union/Expr impls).
	if impl, err := pf.ResolveStatic(dispatchArgTypes); err == nil {
		return resolveAndCheckSig(impl.Sig)
	} else {
		if pf.Spec.CrossVariantFalse && len(dispatchArgTypes) == 2 {
			sig, eqErr := resolveCrossVariantEqSig(callTok, pf, dispatchArgTypes, env)
			if eqErr != nil {
				return nil, eqErr
			}
			return resolveAndCheckSig(sig)
		}
		dispatchErrTok := callTok
		if len(pf.Spec.DispatchIndices) == 1 {
			dispatchErrTok = argToken(argNodes, pf.Spec.DispatchIndices[0], callTok)
		}
		// Case C: If any dispatch arg is a Union, check every
		// variant combination against registered impls and combine their return types.
		expanded := expandUnionDispatchTuples(dispatchArgTypes)
		if expanded == nil {
			return nil, typeErr(dispatchErrTok, "%v", err)
		}
		var retTypes []ast.TypeAsserter
		for _, tuple := range expanded {
			impl, uErr := pf.ResolveStatic(tuple)
			if uErr != nil {
				return nil, typeErr(dispatchErrTok, "%v", uErr)
			}
			if impl.Sig.IsGeneric() {
				// Substitute the concrete variant tuple into a copy of argTypes for generic checking.
				variantArgTypes := make([]ast.TypeAsserter, len(argTypes))
				copy(variantArgTypes, argTypes)
				for i, idx := range pf.Spec.DispatchIndices {
					variantArgTypes[idx] = tuple[i]
				}
				rt, gErr := c.checkGenericCall(callTok, pf.Name, impl.Sig, argNodes, variantArgTypes, env)
				if gErr != nil {
					return nil, gErr
				}
				retTypes = append(retTypes, rt)
				continue
			}
			resolvedArgs, fErr := c.fillDeferredFnArgs(impl.Sig, argNodes, argTypes, env)
			if fErr != nil {
				return nil, fErr
			}
			// Check non-dispatch arguments against this impl's signature.
			if err := checkNonDispatchArgs(callTok, pf, impl.Sig, argNodes, resolvedArgs, env); err != nil {
				return nil, err
			}
			retTypes = append(retTypes, impl.Sig.ReturnType)
		}
		return ast.CombineTypes(retTypes...), nil
	}
}

func isUnionOrConcreteStruct(t ast.TypeAsserter) bool {
	if _, isU := t.(*ast.Union); isU {
		return true
	}
	if st, isS := t.(*ast.StructType); isS && st.Entries != nil {
		return true
	}
	return false
}

func needsCrossVariantEqCheck(a, b ast.TypeAsserter) bool {
	if isUnionOrConcreteStruct(a) || isUnionOrConcreteStruct(b) {
		return true
	}
	// Enforce positional tuple compatibility for VecLiteralType pairs so
	// `[1 "a"].= ["a" 1]` matches `= [1 "a"] ["a" 1]` statically.
	_, aLit := a.(*ast.VecLiteralType)
	_, bLit := b.(*ast.VecLiteralType)
	return aLit && bLit
}

func resolveCrossVariantEqSig(callTok *tokens.Token, pf *ast.ProtocolFn, argTypes []ast.TypeAsserter, env *TypeEnv) (*ast.FnType, error) {
	if len(argTypes) != 2 {
		return nil, typeErr(callTok, "%s: expected 2 arguments, got %d", pf.Name, len(argTypes))
	}
	a0, a1 := argTypes[0], argTypes[1]
	var common ast.TypeAsserter
	switch {
	case isAssignableInEnv(a0, a1, env):
		common = a1
	case isAssignableInEnv(a1, a0, env):
		common = a0
	default:
		if widened, ok := widenCompatibleVecLiterals(a0, a1); ok {
			common = widened
		} else {
			return nil, typeErr(callTok, "%s: argument 2: expected %s, got %s", pf.Name, ast.TypeName(a0), ast.TypeName(a1))
		}
	}
	if err := checkConcreteConstraint(pf.Protocol, []ast.TypeAsserter{common}, env); err != nil {
		return nil, typeErr(callTok, "%s: %v", pf.Name, err)
	}
	return &ast.FnType{
		Token:      pf.GetToken(),
		Args:       []ast.TypeAsserter{common, common},
		ReturnType: ast.ABoolType,
	}, nil
}

func (c *Checker) fillDeferredFnArgs(sig *ast.FnType, argNodes []ast.Node, argTypes []ast.TypeAsserter, env *TypeEnv) ([]ast.TypeAsserter, error) {
	hasNil := false
	for _, at := range argTypes {
		if at == nil {
			hasNil = true
			break
		}
	}
	if !hasNil {
		return argTypes, nil
	}
	minArity, isVariadic := ast.FnArity(sig)
	var varElem ast.TypeAsserter
	if isVariadic {
		varElem = sig.Args[minArity].(*ast.VariadicType).ElementType
	}
	out := make([]ast.TypeAsserter, len(argTypes))
	copy(out, argTypes)
	for i, at := range out {
		if at != nil {
			continue
		}
		var expected ast.TypeAsserter
		if i < minArity {
			expected = sig.Args[i]
		} else if isVariadic {
			expected = varElem
		}
		checked, err := c.checkExprWithExpected(argNodes[i], expected, env)
		if err != nil {
			return nil, err
		}
		out[i] = checked
	}
	return out, nil
}

func (c *Checker) resolveProtocolSigFromConstraints(pf *ast.ProtocolFn, dispatchArgTypes []ast.TypeAsserter, env *TypeEnv) (*ast.FnType, bool, error) {
	return c.resolveProtocolSigFromConstraintsPartial(pf, dispatchArgTypes, env)
}

func (c *Checker) resolveProtocolSigFromConstraintsPartial(pf *ast.ProtocolFn, dispatchArgTypes []ast.TypeAsserter, env *TypeEnv) (*ast.FnType, bool, error) {
	active := expandAllActiveConstraints(env)
	for _, cs := range active {
		if cs.ProtocolName != pf.Protocol.Name.Value || len(cs.Args) != len(pf.Protocol.TypeParams) {
			continue
		}
		typeEnv := env.Extend()
		outerSet := make(map[string]bool)
		for i, tp := range pf.Protocol.TypeParams {
			arg := cs.Args[i]
			argNode, _ := arg.(ast.Node)
			typeEnv.SetReplace(tp.Value, Binding{Kind: BindType, Type: arg, Def: argNode})
			outerSet[tp.Value] = true
			for _, tvName := range ast.CollectTypeVars(arg) {
				outerSet[tvName] = true
			}
		}
		sig, err := EvalGenericFnType(pf.GetToken(), &ast.Symbol{Value: pf.Name}, pf.Spec.RawArgs, pf.Spec.RawReturn, pf.Spec.RawWhere, typeEnv, outerSet)
		if err != nil {
			return nil, false, err
		}
		// Instantiate ONLY method-local type variables (sig.TypeParams); rigid type
		// variables from the active constraint (outerSet) remain rigid and must match
		// strictly (e.g. active `(Printable a)` matches `a`, NOT `(List a)`).
		inst, freshVars := c.InstantiateFnType(sig)
		subst := make(map[string]ast.TypeAsserter, len(freshVars))
		emptyVars := make(map[string]bool)
		matched := true
		for i, idx := range pf.Spec.DispatchIndices {
			dt := dispatchArgTypes[i]
			if dt == nil {
				continue
			}
			if _, isPM := dt.(*ast.ProtocolMethodType); isPM {
				if _, isFn := inst.Args[idx].(*ast.FnType); !isFn {
					matched = false
					break
				}
				continue
			}
			if actFn, isFn := dt.(*ast.FnType); isFn && actFn.IsGeneric() {
				argInst, argFresh := c.InstantiateFnType(actFn)
				merged := make(map[string]bool, len(freshVars)+len(argFresh))
				for k := range freshVars {
					merged[k] = true
				}
				for k := range argFresh {
					merged[k] = true
				}
				if err := c.unify(inst.Args[idx], argInst, subst, merged, emptyVars, env); err != nil {
					matched = false
					break
				}
				continue
			}
			if err := c.unify(inst.Args[idx], dt, subst, freshVars, emptyVars, env); err != nil {
				matched = false
				break
			}
		}
		if matched {
			return sig, true, nil
		}
	}
	return nil, false, nil
}

func checkNonDispatchArgs(callTok *tokens.Token, pf *ast.ProtocolFn, sig *ast.FnType, argNodes []ast.Node, argTypes []ast.TypeAsserter, env *TypeEnv) error {
	isDispatch := make(map[int]bool, len(pf.Spec.DispatchIndices))
	for _, idx := range pf.Spec.DispatchIndices {
		isDispatch[idx] = true
	}
	minArity, isVariadic := ast.FnArity(sig)
	for i := 0; i < len(argTypes); i++ {
		if isDispatch[i] {
			continue
		}
		var expected ast.TypeAsserter
		if i < minArity {
			expected = sig.Args[i]
		} else if isVariadic {
			expected = sig.Args[minArity].(*ast.VariadicType).ElementType
		} else {
			return typeErr(callTok, "%s: expected %d arguments, got %d", pf.Name, minArity, len(argTypes))
		}
		if !isAssignableInEnv(argTypes[i], expected, env) {
			return typeErr(argToken(argNodes, i, callTok), "%s: argument %d: expected %s, got %s",
				pf.Name, i+1, ast.TypeName(expected), ast.TypeName(argTypes[i]))
		}
	}
	return nil
}

// expandUnionDispatchTuples expands any Union (or CustomType wrapping Union) in dispatchArgTypes
// into a Cartesian product of variant tuples. Returns nil if no argument is expandable as a union.
func expandUnionDispatchTuples(dispatchArgTypes []ast.TypeAsserter) [][]ast.TypeAsserter {
	hasUnion := false
	variantLists := make([][]ast.TypeAsserter, len(dispatchArgTypes))
	for i, dt := range dispatchArgTypes {
		if variants := unwrapUnionVariants(dt); len(variants) > 0 {
			hasUnion = true
			variantLists[i] = variants
		} else {
			variantLists[i] = []ast.TypeAsserter{dt}
		}
	}
	if !hasUnion {
		return nil
	}

	const maxCombinations = 64
	tuples := [][]ast.TypeAsserter{{}}
	for _, variants := range variantLists {
		var next [][]ast.TypeAsserter
		for _, prefix := range tuples {
			for _, v := range variants {
				if len(next) >= maxCombinations {
					return nil
				}
				row := make([]ast.TypeAsserter, len(prefix)+1)
				copy(row, prefix)
				row[len(prefix)] = v
				next = append(next, row)
			}
		}
		tuples = next
	}
	return tuples
}

func unwrapUnionVariants(t ast.TypeAsserter) []ast.TypeAsserter {
	if t == nil || t == ast.ExpType || t == ast.AAnyType {
		return nil
	}
	if u, ok := t.(*ast.Union); ok {
		return u.Variants
	}
	return nil
}

func formatTypeNames(types []ast.TypeAsserter) string {
	names := make([]string, len(types))
	for i, t := range types {
		names[i] = ast.TypeName(t)
	}
	return strings.Join(names, " ")
}
