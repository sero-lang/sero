package typechecker

import (
	"fmt"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

// prependDictParams returns a new *ast.Vector with dictCount leading synthetic
// `$__dict_i` parameter symbols prepended before the user parameters in argsNode.
func prependDictParams(argsNode ast.Node, dictCount int) ast.Node {
	if dictCount <= 0 {
		return argsNode
	}
	vec, ok := argsNode.(*ast.Vector)
	if !ok {
		return argsNode
	}
	elems := make([]ast.Node, 0, dictCount+len(vec.Value))
	for i := 0; i < dictCount; i++ {
		name := ast.DictParamName(i)
		elems = append(elems, &ast.Symbol{
			Token: &tokens.Token{Type: tokens.SYMBOL, Literal: name},
			Value: name,
			Type:  ast.ASymbolType,
		})
	}
	elems = append(elems, vec.Value...)
	return &ast.Vector{
		Token: vec.Token,
		Value: elems,
		Type:  vec.Type,
	}
}

// bindDictConstraintsInEnv binds `$__dict_0`, `$__dict_1`, ... in env for every
// constraint in constraints whose protocol requires witness dictionary passing,
// returning the number of bound dict parameters.
func bindDictConstraintsInEnv(env *TypeEnv, constraints []*ast.TypeConstraint) int {
	idx := 0
	for _, cs := range constraints {
		if cs == nil {
			continue
		}
		proto := resolveProtocolInEnv(cs, env)
		if proto == nil {
			proto = cs.Protocol
		}
		if proto == nil || !proto.NeedsDict() {
			continue
		}
		env.BindDict(cs, proto, ast.DictParamName(idx))
		idx++
	}
	return idx
}

func typeArgsMatchExact(a, b []ast.TypeAsserter) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if ast.TypeKey(a[i]) != ast.TypeKey(b[i]) {
			return false
		}
	}
	return true
}

// lookupDictExprInEnv searches active `$__dict_i` bindings (and their transitive
// super-constraints) for a witness satisfying (proto targetArgs...).
func lookupDictExprInEnv(tok *tokens.Token, proto *ast.Protocol, targetArgs []ast.TypeAsserter, env *TypeEnv) (*ast.DictExpr, bool) {
	if env == nil || proto == nil {
		return nil, false
	}
	for _, db := range env.AllDictBindings() {
		if db.Proto.SameIdentity(proto) && typeArgsMatchExact(db.Constraint.Args, targetArgs) {
			return &ast.DictExpr{
				Token:   tok,
				VarName: db.VarName,
			}, true
		}
		if path, ok := findSuperDictPath(db.Proto, db.Constraint.Args, proto, targetArgs, env, make(map[string]bool)); ok {
			return &ast.DictExpr{
				Token:     tok,
				VarName:   db.VarName,
				SuperPath: path,
			}, true
		}
	}
	return nil, false
}

func findSuperDictPath(curProto *ast.Protocol, curArgs []ast.TypeAsserter, targetProto *ast.Protocol, targetArgs []ast.TypeAsserter, env *TypeEnv, seen map[string]bool) ([]string, bool) {
	if curProto == nil || len(curProto.SuperConstraints) == 0 || len(curProto.TypeParams) != len(curArgs) {
		return nil, false
	}
	key := ast.ProtocolDictKey(curProto) + ":" + ast.TupleTypeKey(curArgs)
	if seen[key] {
		return nil, false
	}
	seen[key] = true

	subst := make(map[string]ast.TypeAsserter, len(curProto.TypeParams))
	for i, tp := range curProto.TypeParams {
		subst[tp.Value] = curArgs[i]
	}
	for _, sc := range curProto.SuperConstraints {
		sp := resolveProtocolInEnv(sc, env)
		if sp == nil {
			sp = sc.Protocol
		}
		if sp == nil || !sp.NeedsDict() {
			continue
		}
		instSC := ast.SubstituteConstraint(sc, subst)
		hop := ast.ProtocolDictKey(sp)
		if sp.SameIdentity(targetProto) && typeArgsMatchExact(instSC.Args, targetArgs) {
			return []string{hop}, true
		}
		if subPath, ok := findSuperDictPath(sp, instSC.Args, targetProto, targetArgs, env, seen); ok {
			return append([]string{hop}, subPath...), true
		}
	}
	return nil, false
}

// synthesizeDictExpr constructs a *ast.DictExpr providing a runtime witness
// dictionary for (proto targetArgs...) at call site tok in env.
func synthesizeDictExpr(tok *tokens.Token, proto *ast.Protocol, targetArgs []ast.TypeAsserter, env *TypeEnv) (*ast.DictExpr, error) {
	return synthesizeDictExprRec(tok, proto, targetArgs, env, 0)
}

func synthesizeDictExprRec(tok *tokens.Token, proto *ast.Protocol, targetArgs []ast.TypeAsserter, env *TypeEnv, depth int) (*ast.DictExpr, error) {
	if depth > maxConstraintDepth {
		return nil, typeErr(tok, "dictionary synthesis depth exceeded for (%s %s)", proto.Name.Value, formatTypeNames(targetArgs))
	}
	if merged := env.ProtocolByIdentity(proto); merged != nil {
		proto = merged
	}
	if de, ok := lookupDictExprInEnv(tok, proto, targetArgs, env); ok {
		return de, nil
	}

	if len(proto.MethodList) == 0 {
		return nil, typeErr(tok, "protocol %s has no methods", proto.Name.Value)
	}
	// Resolve the concrete or blanket ProtocolImpl via the first method's table
	// (every method of a protocol shares the same impl blocks and DispatchTypes).
	firstMethod := proto.MethodList[0]
	pf0 := proto.Fns[firstMethod.Name]
	if pf0 == nil {
		return nil, typeErr(tok, "internal error: protocol %s missing method %s", proto.Name.Value, firstMethod.Name)
	}

	var impl *ast.ProtocolImpl
	var err error
	if firstMethod.IsAssociated() || len(firstMethod.DispatchIndices) == len(targetArgs) {
		impl, err = pf0.ResolveStatic(targetArgs)
	} else {
		// Multi-position receiver method where DispatchIndices repeats targetArgs[0] (e.g. [a a]).
		repeated := make([]ast.TypeAsserter, len(firstMethod.DispatchIndices))
		for i := range repeated {
			repeated[i] = targetArgs[0]
		}
		impl, err = pf0.ResolveStatic(repeated)
	}
	if err != nil {
		return nil, typeErr(tok, "cannot synthesize witness for (%s %s): %v", proto.Name.Value, formatTypeNames(targetArgs), err)
	}

	// Match the impl rule to obtain substitution for any blanket `where` constraints.
	var subDicts []*ast.DictExpr
	for _, rule := range proto.ImplRules {
		ruleSubst, _, matched := matchRuleUnify(rule, targetArgs)
		if !matched {
			continue
		}
		for _, cs := range rule.Constraints {
			subProto := resolveProtocolInEnv(cs, env)
			if subProto == nil {
				subProto = cs.Protocol
			}
			if subProto == nil || !subProto.NeedsDict() {
				continue
			}
			instCS := ast.SubstituteConstraint(cs, ruleSubst)
			subDE, err := synthesizeDictExprRec(tok, subProto, instCS.Args, env, depth+1)
			if err != nil {
				return nil, err
			}
			subDicts = append(subDicts, subDE)
		}
		break
	}

	// Synthesize any dict-requiring super-protocol witnesses.
	var superDicts map[string]*ast.DictExpr
	if len(proto.SuperConstraints) > 0 && len(proto.TypeParams) == len(targetArgs) {
		psubst := make(map[string]ast.TypeAsserter, len(proto.TypeParams))
		for i, tp := range proto.TypeParams {
			psubst[tp.Value] = targetArgs[i]
		}
		for _, sc := range proto.SuperConstraints {
			sp := resolveProtocolInEnv(sc, env)
			if sp == nil {
				sp = sc.Protocol
			}
			if sp == nil || !sp.NeedsDict() {
				continue
			}
			instSC := ast.SubstituteConstraint(sc, psubst)
			supDE, err := synthesizeDictExprRec(tok, sp, instSC.Args, env, depth+1)
			if err != nil {
				return nil, err
			}
			if superDicts == nil {
				superDicts = make(map[string]*ast.DictExpr)
			}
			superDicts[ast.ProtocolDictKey(sp)] = supDE
		}
	}

	return &ast.DictExpr{
		Token:        tok,
		LiveProto:    env.LiveProtocol(proto),
		OwnerName:    proto.Name.Value,
		ModuleKey:    proto.ModuleKey,
		BuiltinProto: proto.BuiltinKind(),
		ExactKey:     impl.ExactKey,
		DispatchKey:  impl.DispatchKey,
		SubDicts:     subDicts,
		SuperDicts:   superDicts,
	}, nil
}

// synthesizeDictArgsForConstraints synthesizes *ast.DictExpr call arguments for
// every constraint in constraints whose protocol requires dictionary passing,
// substituting subst into each constraint's arguments first.
func synthesizeDictArgsForConstraints(tok *tokens.Token, constraints []*ast.TypeConstraint, subst map[string]ast.TypeAsserter, env *TypeEnv) ([]ast.Node, error) {
	var out []ast.Node
	for _, cs := range constraints {
		if cs == nil {
			continue
		}
		proto := resolveProtocolInEnv(cs, env)
		if proto == nil {
			proto = cs.Protocol
		}
		if proto == nil || !proto.NeedsDict() {
			continue
		}
		instCS := ast.SubstituteConstraint(cs, subst)
		de, err := synthesizeDictExpr(tok, proto, instCS.Args, env)
		if err != nil {
			return nil, err
		}
		out = append(out, de)
	}
	return out, nil
}

// resolveImplTargetSubst unifies an impl's DispatchTypes[0] against concrete/parameterized
// targetType and returns the substitution map from impl-level type params (e.g. `a` in `impl FromJson (Vec a)`).
func resolveImplTargetSubst(tok *tokens.Token, impl *ast.ProtocolImpl, targetType ast.TypeAsserter, env *TypeEnv) (map[string]ast.TypeAsserter, error) {
	if impl == nil || len(impl.DispatchTypes) == 0 {
		return nil, nil
	}
	pattern := impl.DispatchTypes[0]
	tvs := ast.CollectTypeVars(pattern)
	if len(tvs) == 0 {
		return nil, nil
	}
	freshSet := make(map[string]bool, len(tvs))
	renameSubst := make(map[string]ast.TypeAsserter, len(tvs))
	origNames := make(map[string]string, len(tvs))
	for i, name := range tvs {
		fn := fmt.Sprintf("$impl#%d_%s", i, name)
		freshSet[fn] = true
		renameSubst[name] = &ast.TypeVar{Name: fn}
		origNames[fn] = name
	}
	renamedPat := ast.SubstituteType(pattern, renameSubst)
	tmp := &Checker{}
	rawSubst := make(map[string]ast.TypeAsserter, len(tvs))
	if err := tmp.unify(renamedPat, targetType, rawSubst, freshSet, make(map[string]bool), env); err != nil {
		return nil, typeErr(tok, "cannot match target type %s against impl pattern %s: %v",
			ast.TypeName(targetType), ast.TypeName(pattern), err)
	}
	resolveSubstTransitive(rawSubst)
	out := make(map[string]ast.TypeAsserter, len(tvs))
	for fn, orig := range origNames {
		if bound, ok := rawSubst[fn]; ok {
			out[orig] = bound
		}
	}
	return out, nil
}

// instantiateAssociatedProtocolSig specializes impl.Sig for targetType using
// implSubst, verifies all concrete/active impl-level `where` constraints, and
// returns the specialized *ast.FnType along with synthesized leading dict args.
func instantiateAssociatedProtocolSig(tok *tokens.Token, pf *ast.ProtocolFn, impl *ast.ProtocolImpl, targetType ast.TypeAsserter, env *TypeEnv) (*ast.FnType, []ast.Node, error) {
	if impl == nil || impl.Sig == nil {
		return nil, nil, typeErr(tok, "%s: missing implementation signature for %s", pf.Name, ast.TypeName(targetType))
	}
	subst, err := resolveImplTargetSubst(tok, impl, targetType, env)
	if err != nil {
		return nil, nil, err
	}

	// Verify all impl-level constraints (including non-dict constraints like Hash/Eq)
	// and collect any remaining method-local type params & constraints.
	boundImplVars := make(map[string]bool, len(subst))
	for k := range subst {
		boundImplVars[k] = true
	}
	remainingParams := make([]string, 0, len(impl.Sig.TypeParams))
	for _, tp := range impl.Sig.TypeParams {
		if !boundImplVars[tp] {
			remainingParams = append(remainingParams, tp)
		}
	}

	// Check impl-level constraints (those whose vars do not reference remaining method-local params).
	remSet := make(map[string]bool, len(remainingParams))
	for _, tp := range remainingParams {
		remSet[tp] = true
	}
	var remainingConstraints []*ast.TypeConstraint
	for _, cs := range impl.Sig.Constraints {
		instCS := ast.SubstituteConstraint(cs, subst)
		usesMethodLocal := false
		for _, a := range instCS.Args {
			for _, tv := range ast.CollectTypeVars(a) {
				if remSet[tv] {
					usesMethodLocal = true
					break
				}
			}
		}
		if usesMethodLocal {
			remainingConstraints = append(remainingConstraints, instCS)
			continue
		}
		subProto := resolveProtocolInEnv(instCS, env)
		if subProto == nil {
			subProto = instCS.Protocol
		}
		if subProto != nil {
			if err := checkConcreteConstraint(subProto, instCS.Args, env); err != nil {
				return nil, nil, typeErr(tok, "%s: %v", pf.Name, err)
			}
		}
	}

	instArgs := make([]ast.TypeAsserter, len(impl.Sig.Args))
	for i, a := range impl.Sig.Args {
		instArgs[i] = ast.SubstituteType(a, subst)
	}
	instSig := &ast.FnType{
		Token:       impl.Sig.Token,
		TypeParams:  remainingParams,
		Constraints: remainingConstraints,
		Args:        instArgs,
		ReturnType:  ast.SubstituteType(impl.Sig.ReturnType, subst),
	}

	dictArgs, err := synthesizeDictArgsForConstraints(tok, impl.DictConstraints, subst, env)
	if err != nil {
		return nil, nil, err
	}
	return instSig, dictArgs, nil
}

// resolveAssociatedProtocolOnConstraint resolves `a.method` when `a` (or targetType)
// is satisfied directly by an active `where` constraint in env, lowering to *ast.DictMethodExpr.
func (c *Checker) resolveAssociatedProtocolOnConstraint(dotTok *tokens.Token, pf *ast.ProtocolFn, targetType ast.TypeAsserter, env *TypeEnv) (ast.TypeAsserter, ast.Node, error) {
	if len(pf.Protocol.TypeParams) != 1 {
		return nil, nil, typeErr(dotTok, "associated protocol function %s.%s requires a 1-parameter protocol", pf.Protocol.Name.Value, pf.Name)
	}
	typeEnv := env.Extend()
	outerSet := make(map[string]bool)
	tpName := pf.Protocol.TypeParams[0].Value
	targetNode, _ := targetType.(ast.Node)
	typeEnv.SetReplace(tpName, Binding{Kind: BindType, Type: targetType, Def: targetNode})
	outerSet[tpName] = true
	for _, tvName := range ast.CollectTypeVars(targetType) {
		outerSet[tvName] = true
	}
	var sig *ast.FnType
	if pf.Spec.TemplateSig != nil {
		sig = instantiateMethodTemplateSig(pf.Spec, pf.Protocol.TypeParams, []ast.TypeAsserter{targetType}, outerSet)
	} else {
		var err error
		sig, err = EvalGenericFnType(dotTok, &ast.Symbol{Value: pf.Name}, pf.Spec.RawArgs, pf.Spec.RawReturn, pf.Spec.RawWhere, typeEnv, outerSet)
		if err != nil {
			return nil, nil, err
		}
	}
	dictExpr, err := synthesizeDictExpr(dotTok, pf.Protocol, []ast.TypeAsserter{targetType}, env)
	if err != nil {
		return nil, nil, err
	}
	return sig, &ast.DictMethodExpr{
		Token:  dotTok,
		Dict:   dictExpr,
		Method: pf.Name,
		Type:   sig,
	}, nil
}

// resolveAssociatedProtocolFnExpr resolves `Type.method` (e.g. `Int.from_json`,
// `User.from_json`, `(Vec a).from_json`, `(Map Str (Page User)).from_json`) for an
// associated protocol function, returning its specialized signature and lowered node.
func (c *Checker) resolveAssociatedProtocolFnExpr(dotTok *tokens.Token, pf *ast.ProtocolFn, targetType ast.TypeAsserter, env *TypeEnv) (ast.TypeAsserter, ast.Node, error) {
	// If targetType itself is covered directly by an active constraint in env (e.g. `where (FromJson (Box a))`),
	// dispatch through its active witness dictionary.
	if ast.ContainsTypeVar(targetType) {
		if _, ok := lookupDictExprInEnv(dotTok, pf.Protocol, []ast.TypeAsserter{targetType}, env); ok {
			return c.resolveAssociatedProtocolOnConstraint(dotTok, pf, targetType, env)
		}
	}

	impl, err := pf.ResolveStatic([]ast.TypeAsserter{targetType})
	if err != nil {
		return nil, nil, typeErr(dotTok, "%v", err)
	}
	instSig, dictArgs, err := instantiateAssociatedProtocolSig(dotTok, pf, impl, targetType, env)
	if err != nil {
		return nil, nil, err
	}
	ref := buildProtocolResolvedRef(dotTok, pf, instSig, impl, true, env)
	ref.IsAssociated = true
	ref.ExactKey = impl.ExactKey
	ref.DispatchKey = impl.DispatchKey
	if len(dictArgs) == 0 {
		return instSig, ref, nil
	}
	return instSig, &ast.BoundArgsExpr{
		Token:      dotTok,
		Callee:     ref,
		PrefixArgs: dictArgs,
		Type:       instSig,
	}, nil
}
