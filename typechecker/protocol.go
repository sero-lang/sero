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
		if _, exists := env.GetLocal(spec.Name); exists {
			return nil, typeErr(nodeToken(clauseList, first.GetToken()), "protocol method '%s' collides with existing binding in scope", spec.Name)
		}
		proto.MethodList = append(proto.MethodList, spec)
		proto.Methods[spec.Name] = spec
		proto.Fns[spec.Name] = ast.NewProtocolFn(nodeToken(clauseList, first.GetToken()), proto, spec)
	}

	// Commit protocol and all protocol methods atomically into env.
	if err := env.Set(nameSym.Value, Binding{Kind: BindProtocol, Type: proto, Def: proto}); err != nil {
		return nil, typeErr(nameSym.GetToken(), "%v", err)
	}
	for _, spec := range proto.MethodList {
		pf := proto.Fns[spec.Name]
		if err := env.Set(spec.Name, Binding{Kind: BindValue, Type: &ast.ProtocolMethodType{Fn: pf}, Def: pf}); err != nil {
			return nil, typeErr(pf.GetToken(), "%v", err)
		}
	}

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
	if len(dispatchIndices) == 0 {
		return nil, typeErr(rawArgs.GetToken(), "protocol %s method %s must reference at least one protocol type parameter in its argument types", protoName, methodSym.Value)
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
	normArgs  []string
	hasSpread bool
	body      *ast.List
	tok       *tokens.Token
	retTok    *tokens.Token
}

func (c *Checker) checkImpl(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	if len(rest.Value) < 2 {
		return nil, typeErr(first.GetToken(), "impl requires a protocol name, concrete type(s), and method definitions")
	}

	protoSym, ok := rest.Value[0].(*ast.Symbol)
	if !ok {
		return nil, typeErr(rest.Value[0].GetToken(), "expected a protocol name symbol in impl, got %T", rest.Value[0])
	}
	b, found := env.Get(protoSym.Value)
	if !found || b.Kind != BindProtocol {
		return nil, typeErr(protoSym.GetToken(), "unknown protocol '%s'", protoSym.Value)
	}
	proto := b.Def.(*ast.Protocol)

	numParams := len(proto.TypeParams)
	if len(rest.Value) < 1+numParams {
		return nil, typeErr(first.GetToken(), "impl %s expects %d type argument(s), got %d",
			proto.Name.Value, numParams, len(rest.Value)-1)
	}

	// Evaluate concrete type arguments and bind into typeEnv.
	concreteTypes := make([]ast.TypeAsserter, numParams)
	psubst := make(map[string]ast.TypeAsserter, numParams)
	typeEnv := env.Extend()
	for i := 0; i < numParams; i++ {
		ct, err := EvalTypeExpr(nil, rest.Value[1+i], env)
		if err != nil {
			return nil, err
		}
		concreteTypes[i] = ct
		psubst[proto.TypeParams[i].Value] = ct
		ctNode, _ := ct.(ast.Node)
		typeEnv.SetReplace(proto.TypeParams[i].Value, Binding{Kind: BindType, Type: ct, Def: ctNode})
	}

	// Verify protocol super-constraints (e.g. `protocol Ord [a]\n\twhere (Eq a)`).
	for _, sc := range proto.SuperConstraints {
		instSC := ast.SubstituteConstraint(sc, psubst)
		superProto := resolveProtocolInEnv(sc, env)
		if superProto == nil {
			return nil, typeErr(first.GetToken(), "impl %s: unknown super-protocol '%s'", proto.Name.Value, sc.ProtocolName)
		}
		if err := checkConcreteConstraint(superProto, instSC.Args, env); err != nil {
			return nil, typeErr(first.GetToken(), "impl %s %s requires %s: %v",
				proto.Name.Value, formatTypeNames(concreteTypes), instSC.String(), err)
		}
	}

	methodClauses := rest.Value[1+numParams:]
	if len(methodClauses) == 0 {
		return nil, typeErr(first.GetToken(), "impl %s requires method definitions", proto.Name.Value)
	}

	// Instantiate FnType for each protocol method (preserving any method-local generic vars & where constraints).
	protoParamSet := make(map[string]bool, numParams)
	for _, tp := range proto.TypeParams {
		protoParamSet[tp.Value] = true
	}
	concreteSigs := make(map[string]*ast.FnType, len(proto.MethodList))
	for _, spec := range proto.MethodList {
		sig, err := EvalGenericFnType(first.GetToken(), &ast.Symbol{Value: spec.Name}, spec.RawArgs, spec.RawReturn, spec.RawWhere, typeEnv, protoParamSet)
		if err != nil {
			return nil, err
		}
		concreteSigs[spec.Name] = sig
	}

	// Parse and validate every defn clause before registering anything.
	seen := make(map[string]bool, len(proto.MethodList))
	pending := make([]*pendingImplMethod, 0, len(methodClauses))

	for _, clause := range methodClauses {
		clauseList, ok := clause.(*ast.List)
		if !ok || len(clauseList.Value) < 4 || ast.Car(clauseList).TokenLiteral() != "defn" {
			return nil, typeErr(nodeToken(clause, first.GetToken()), "impl %s clauses must be (defn method [args...] body...)", proto.Name.Value)
		}
		defnRest := ast.Cdr(clauseList)
		methodSym, ok := defnRest.Value[0].(*ast.Symbol)
		if !ok {
			return nil, typeErr(defnRest.Value[0].GetToken(), "expected a symbol for method name in impl, got %T", defnRest.Value[0])
		}
		spec, exists := proto.Methods[methodSym.Value]
		if !exists {
			return nil, typeErr(methodSym.GetToken(), "method '%s' is not declared in protocol %s", methodSym.Value, proto.Name.Value)
		}
		if seen[methodSym.Value] {
			return nil, typeErr(methodSym.GetToken(), "duplicate method '%s' in impl %s", methodSym.Value, proto.Name.Value)
		}
		seen[methodSym.Value] = true

		sig := concreteSigs[methodSym.Value]
		argsNode := defnRest.Value[1]
		normArgs, hasSpread, err := ast.ParseDefnParams(argsNode, sig)
		if err != nil {
			return nil, typeErr(argsNode.GetToken(), "impl %s.%s: %v", proto.Name.Value, methodSym.Value, err)
		}

		pf := proto.Fns[methodSym.Value]
		bodyExprs := ast.Cdr(ast.Cdr(defnRest))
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
			Type:      sig,
			NormArgs:  normArgs,
			HasSpread: hasSpread,
		}
		impl := pf.BuildProtocolImpl(fnNode, sig)
		if pf.HasDispatchKey(impl.DispatchKey) {
			return nil, typeErr(clauseTok, "duplicate implementation of protocol %s method %s for [%s]",
				proto.Name.Value, methodSym.Value, formatTypeNames(impl.DispatchTypes))
		}

		pending = append(pending, &pendingImplMethod{
			spec:      spec,
			pf:        pf,
			impl:      impl,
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

	// Snapshot current protocol state so we can roll back cleanly if any method body fails type checking.
	rollback := proto.Clone()

	// Register provisionally so methods inside this impl can call each other recursively.
	for _, pm := range pending {
		if err := pm.pf.AddImpl(pm.impl); err != nil {
			restoreProtocol(proto, rollback)
			return nil, typeErr(pm.tok, "%v", err)
		}
	}
	proto.RegisterImplType(concreteTypes)

	// Statically type-check every method body against its instantiated signature.
	for _, pm := range pending {
		bodyEnv := env.Extend()
		bindParamsToTypeEnv(bodyEnv, pm.normArgs, pm.impl.Sig)
		if len(pm.impl.Sig.Constraints) > 0 {
			bodyEnv.AddConstraints(pm.impl.Sig.Constraints...)
		}
		bodyType, err := c.Check(pm.body, bodyEnv)
		if err != nil {
			restoreProtocol(proto, rollback)
			return nil, err
		}
		if !isAssignableInEnv(bodyType, pm.impl.Sig.ReturnType, false, bodyEnv) {
			restoreProtocol(proto, rollback)
			return nil, typeErr(pm.retTok, "impl %s.%s: return type mismatch: expected %s, got %s",
				proto.Name.Value, pm.spec.Name, ast.TypeName(pm.impl.Sig.ReturnType), ast.TypeName(bodyType))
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
	for i, idx := range pf.Spec.DispatchIndices {
		dispatchArgTypes[i] = argTypes[idx]
		if ast.ContainsTypeVar(argTypes[idx]) {
			hasTypeVarDispatch = true
		}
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
			if sig.IsGeneric() {
				return c.checkGenericCall(callTok, pf.Name, sig, argNodes, argTypes, env)
			}
			if err := checkCallArgs(callTok, pf.Name, sig, argNodes, argTypes, env); err != nil {
				return nil, err
			}
			return sig.ReturnType, nil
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
			if abstractSig.IsGeneric() {
				return c.checkGenericCall(callTok, pf.Name, abstractSig, argNodes, argTypes, env)
			}
			if err := checkCallArgs(callTok, pf.Name, abstractSig, argNodes, argTypes, env); err != nil {
				return nil, err
			}
			return abstractSig.ReturnType, nil
		}
	}

	// Case B: Try direct static resolution first (covers concrete types AND explicit Union/Expr impls).
	if impl, err := pf.ResolveStatic(dispatchArgTypes); err == nil {
		if impl.Sig.IsGeneric() {
			return c.checkGenericCall(callTok, pf.Name, impl.Sig, argNodes, argTypes, env)
		}
		if err := checkCallArgs(callTok, pf.Name, impl.Sig, argNodes, argTypes, env); err != nil {
			return nil, err
		}
		return impl.Sig.ReturnType, nil
	} else {
		dispatchErrTok := callTok
		if len(pf.Spec.DispatchIndices) == 1 {
			dispatchErrTok = argToken(argNodes, pf.Spec.DispatchIndices[0], callTok)
		}
		// Case C: If any dispatch arg is a Union (or named Union like ExecResult), check every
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
			// Check non-dispatch arguments against this impl's signature.
			if err := checkNonDispatchArgs(callTok, pf, impl.Sig, argNodes, argTypes, env); err != nil {
				return nil, err
			}
			retTypes = append(retTypes, impl.Sig.ReturnType)
		}
		return ast.CombineTypes(retTypes...), nil
	}
}

func (c *Checker) resolveProtocolSigFromConstraints(pf *ast.ProtocolFn, dispatchArgTypes []ast.TypeAsserter, env *TypeEnv) (*ast.FnType, bool, error) {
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
		matched := true
		for i, idx := range pf.Spec.DispatchIndices {
			if !ast.MatchesDispatchPattern(dispatchArgTypes[i], sig.Args[idx], true) {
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
		if !isAssignableInEnv(argTypes[i], expected, false, env) {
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
	if t == nil || t == ast.ExpType {
		return nil
	}
	switch v := t.(type) {
	case *ast.Union:
		return v.Variants
	case *ast.CustomType:
		if u, ok := v.Def.(*ast.Union); ok {
			return u.Variants
		}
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
