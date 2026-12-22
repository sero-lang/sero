package typechecker

import (
	"fmt"
	"sort"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

// verifyConstraints checks every constraint in constraints after substitution,
// propagating any output type variables from multi-parameter protocols (e.g. Merge a b out).
func (c *Checker) verifyConstraints(callTok *tokens.Token, fnName string, constraints []*ast.TypeConstraint, subst map[string]ast.TypeAsserter, freshVars map[string]bool, emptyVars map[string]bool, env *TypeEnv) error {
	// Iterative passes so chained constraints like (Merge a b out) (Printable out)
	// resolve `out` in pass 1 and verify `(Printable out)` in pass 2.
	pending := make([]*ast.TypeConstraint, len(constraints))
	copy(pending, constraints)

	for pass := 0; len(pending) > 0 && pass <= len(constraints)+1; pass++ {
		var next []*ast.TypeConstraint
		progressed := false

		for _, cs := range pending {
			instCS := ast.SubstituteConstraint(cs, subst)
			proto := resolveProtocolInEnv(cs, env)
			if proto == nil {
				return typeErr(callTok, "%s: unknown protocol '%s' in constraint", fnName, cs.ProtocolName)
			}

			hasUnboundFresh := false
			for _, a := range instCS.Args {
				if containsAnyFreshVar(a, freshVars) {
					hasUnboundFresh = true
					break
				}
			}

			if !hasUnboundFresh {
				if err := checkConcreteConstraint(proto, instCS.Args, env); err != nil {
					return typeErr(callTok, "%s: %v", fnName, err)
				}
				progressed = true
				continue
			}

			// Try to solve unbound output fresh vars (e.g. `out` in `Merge Str Int $out`)
			// from active constraints or concrete ImplTuples.
			solved, err := solveConstraintOutputVars(proto, instCS.Args, subst, freshVars, env)
			if err != nil {
				return typeErr(callTok, "%s: %v", fnName, err)
			}
			if solved {
				resolveSubstTransitive(subst)
				progressed = true
			} else {
				next = append(next, cs)
			}
		}

		if len(next) == 0 {
			return nil
		}
		if !progressed {
			// For built-in protocols (Eq, ToStr), if every remaining unbound fresh var came exclusively
			// from empty containers (e.g. `'().= '()`, `[].= []`, `'().to_str`, `None.to_str`),
			// discharge vacuously since empty containers have zero elements to inspect.
			allEmptyBuiltin := len(emptyVars) > 0
			if allEmptyBuiltin {
				for _, cs := range next {
					instCS := ast.SubstituteConstraint(cs, subst)
					proto := resolveProtocolInEnv(cs, env)
					if proto == nil || !proto.IsBuiltin() || !constraintFreshVarsAllIn(instCS, freshVars, emptyVars) {
						allEmptyBuiltin = false
						break
					}
				}
			}
			if allEmptyBuiltin {
				return nil
			}
			first := ast.SubstituteConstraint(next[0], subst)
			return typeErr(callTok, "%s: cannot satisfy constraint %s (unbound type variable)", fnName, first.String())
		}
		pending = next
	}
	return nil
}

func constraintFreshVarsAllIn(cs *ast.TypeConstraint, freshVars, allowed map[string]bool) bool {
	found := false
	for _, a := range cs.Args {
		for _, tv := range ast.CollectTypeVars(a) {
			if freshVars[tv] {
				found = true
				if !allowed[tv] {
					return false
				}
			}
		}
	}
	return found
}

func constraintOnlyUsesEmptyVars(cs *ast.TypeConstraint, ruleSubst map[string]ast.TypeAsserter, emptyRuleVars map[string]bool) bool {
	found := false
	for _, a := range cs.Args {
		for _, tv := range ast.CollectTypeVars(a) {
			if _, bound := ruleSubst[tv]; bound {
				return false
			}
			if !emptyRuleVars[tv] {
				return false
			}
			found = true
		}
	}
	return found
}

// checkConcreteConstraint verifies that proto is satisfied for args (which may be concrete types,
// parameterized containers covered by blanket `impl` rules, or rigid enclosing TypeVars covered by
// active TypeEnv constraints).
func checkConcreteConstraint(proto *ast.Protocol, args []ast.TypeAsserter, env *TypeEnv) error {
	return checkConstraintRec(proto, args, env, make(map[string]bool), make(map[string]bool), 0)
}

const maxConstraintDepth = 32

// checkConstraintRec recursively discharges a protocol constraint (proto args...)
// against active env constraints, concrete impls, and blanket impl rules with `where`
// sub-constraints. Uses visited (cycle detection), coinductive (recursive union
// aliases such as Tree), and maxConstraintDepth to guarantee termination.
func checkConstraintRec(proto *ast.Protocol, args []ast.TypeAsserter, env *TypeEnv, visited map[string]bool, coinductive map[string]bool, depth int) error {
	if depth > maxConstraintDepth {
		return fmt.Errorf("constraint resolution depth exceeded for (%s %s)", proto.Name.Value, formatTypeNames(args))
	}

	// 1. Check active constraints in env (including transitive super-constraints).
	if envSatisfiesConstraint(proto, args, env) {
		return nil
	}

	// 1a. Existential 1-parameter single-dispatch protocol value (e.g. `r : Reader`)
	// satisfies `where (Reader r)` soundly because every method dispatches only on arg 0.
	if len(args) == 1 && proto.IsSingleDispatch() {
		if actProto, ok := args[0].(*ast.Protocol); ok && actProto.SameIdentity(proto) {
			return nil
		}
	}

	visitKey := proto.Name.Value + ":" + ast.TupleTypeKey(args)
	if coinductive[visitKey] {
		return nil
	}
	if visited[visitKey] {
		return fmt.Errorf("cyclic constraint (%s %s)", proto.Name.Value, formatTypeNames(args))
	}

	// 1b. Built-in protocols (Eq, ToStr) on a concrete unnamed struct `{:k T ...}`: every field must satisfy proto.
	if proto.IsBuiltin() && len(args) == 1 {
		if st, ok := args[0].(*ast.StructType); ok && st.Entries != nil {
			visited[visitKey] = true
			defer delete(visited, visitKey)
			fieldNames := make([]string, 0, len(st.Entries))
			for k := range st.Entries {
				fieldNames = append(fieldNames, k)
			}
			sort.Strings(fieldNames)
			for _, k := range fieldNames {
				ft := st.Entries[k]
				if err := checkConstraintRec(proto, []ast.TypeAsserter{ft.Type}, env, visited, coinductive, depth+1); err != nil {
					return fmt.Errorf("field %s of %s: %v", k, ast.TypeName(st), err)
				}
			}
			return nil
		}
	}

	// 2. Single-parameter protocol: check concrete fast path and coinductive Union discharge
	// (including Expr and recursive union aliases like `alias Tree [a] (Union a (List (Tree a)))`).
	if len(proto.TypeParams) == 1 && len(args) == 1 {
		if !ast.ContainsTypeVar(args[0]) && proto.HasImplForType(args[0]) {
			return nil
		}
		if u, ok := args[0].(*ast.Union); ok && len(u.Variants) > 0 {
			coinductive[visitKey] = true
			allMatch := true
			for _, v := range u.Variants {
				// Crossing a recursive Union boundary makes any cycle back to an outer
				// container (e.g. `(Vec Json)` -> `Json` -> `(Vec Json)`) coinductively
				// guarded by `coinductive[visitKey]`, so start a fresh `visited` map
				// for non-union cycle detection inside each variant.
				if err := checkConstraintRec(proto, []ast.TypeAsserter{v}, env, make(map[string]bool), coinductive, depth+1); err != nil {
					allMatch = false
					break
				}
			}
			delete(coinductive, visitKey)
			if allMatch {
				return nil
			}
		}
	}

	visited[visitKey] = true
	defer delete(visited, visitKey)

	// 3. Multi-parameter exact concrete key fast path.
	if len(proto.TypeParams) > 1 && proto.ImplTypeKeys[ast.TupleTypeKey(args)] {
		return nil
	}

	// 4. Match against registered ImplRules (both concrete and blanket/generic rules with `where`).
	for _, rule := range proto.ImplRules {
		ruleSubst, emptyRuleVars, matched := matchRuleUnify(rule, args)
		if !matched {
			continue
		}
		if len(rule.Constraints) == 0 {
			return nil
		}
		var subErr error
		for _, cs := range rule.Constraints {
			if len(emptyRuleVars) > 0 && constraintOnlyUsesEmptyVars(cs, ruleSubst, emptyRuleVars) {
				subProto := resolveProtocolInEnv(cs, env)
				if subProto != nil && subProto.IsBuiltin() {
					continue
				}
			}
			instCS := ast.SubstituteConstraint(cs, ruleSubst)
			subProto := resolveProtocolInEnv(cs, env)
			if subProto == nil {
				subErr = fmt.Errorf("unknown protocol '%s' in impl constraint", cs.ProtocolName)
				break
			}
			if err := checkConstraintRec(subProto, instCS.Args, env, visited, coinductive, depth+1); err != nil {
				subErr = err
				break
			}
		}
		if subErr == nil {
			return nil
		}
		return subErr
	}

	if len(args) == 1 {
		return fmt.Errorf("type %s does not satisfy constraint (%s %s)",
			ast.TypeName(args[0]), proto.Name.Value, ast.TypeName(args[0]))
	}
	return fmt.Errorf("types [%s] do not satisfy constraint (%s %s)",
		formatTypeNames(args), proto.Name.Value, formatTypeNames(args))
}

// solveConstraintOutputVars infers unbound output type variables in a multi-parameter
// constraint (e.g. `out` in `where (Merge a b out)`) from active env constraints or
// registered impl rules matching the already-bound input positions.
// Called iteratively by verifyConstraints until a fixed point is reached.
func solveConstraintOutputVars(proto *ast.Protocol, instArgs []ast.TypeAsserter, subst map[string]ast.TypeAsserter, freshVars map[string]bool, env *TypeEnv) (bool, error) {
	// Identify which positions are already bound (not fresh vars).
	boundPositions := make([]bool, len(instArgs))
	boundCount := 0
	for i, a := range instArgs {
		if !containsAnyFreshVar(a, freshVars) {
			boundPositions[i] = true
			boundCount++
		}
	}
	if boundCount == 0 {
		return false, nil
	}

	// First check active constraints in env (expanded with super-constraints).
	for _, active := range expandAllActiveConstraints(env) {
		if !constraintMatchesProtocol(active, proto) || len(active.Args) != len(instArgs) {
			continue
		}
		matched := true
		for i := range instArgs {
			if boundPositions[i] && ast.TypeKey(instArgs[i]) != ast.TypeKey(active.Args[i]) {
				matched = false
				break
			}
		}
		if matched {
			for i, a := range instArgs {
				if tv, ok := a.(*ast.TypeVar); ok && freshVars[tv.Name] {
					subst[tv.Name] = active.Args[i]
				}
			}
			return true, nil
		}
	}

	// Match registered ImplRules (both concrete and blanket/generic rules) on bound positions
	// and solve remaining fresh output vars.
	type ruleMatch struct {
		resolvedArgs []ast.TypeAsserter
		rule         *ast.ProtocolImplRule
		ruleSubst    map[string]ast.TypeAsserter
	}
	hasRigidBound := false
	for i, a := range instArgs {
		if boundPositions[i] && ast.ContainsTypeVar(a) {
			hasRigidBound = true
			break
		}
	}

	var matches []ruleMatch
	for _, rule := range proto.ImplRules {
		if len(rule.Args) != len(instArgs) {
			continue
		}
		if len(rule.TypeParams) == 0 {
			if hasRigidBound {
				continue
			}
			matched := true
			for i := range instArgs {
				if boundPositions[i] && !ast.IsAssignableTo(instArgs[i], rule.Args[i]) {
					matched = false
					break
				}
			}
			if matched {
				matches = append(matches, ruleMatch{resolvedArgs: rule.Args, rule: rule})
			}
			continue
		}

		freshNames := make(map[string]string, len(rule.TypeParams))
		ruleFresh := make(map[string]bool, len(rule.TypeParams))
		renameSubst := make(map[string]ast.TypeAsserter, len(rule.TypeParams))
		for i, tp := range rule.TypeParams {
			fn := fmt.Sprintf("$srule#%d_%s", i, tp)
			freshNames[tp] = fn
			ruleFresh[fn] = true
			renameSubst[tp] = &ast.TypeVar{Name: fn}
		}
		tmp := &Checker{}
		rSubst := make(map[string]ast.TypeAsserter, len(rule.TypeParams))
		emptyVars := make(map[string]bool)
		matched := true
		for i := range instArgs {
			if !boundPositions[i] {
				continue
			}
			pat := ast.SubstituteType(rule.Args[i], renameSubst)
			if err := tmp.unify(pat, instArgs[i], rSubst, ruleFresh, emptyVars, env); err != nil {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}
		resolveSubstTransitive(rSubst)
		origSubst := make(map[string]ast.TypeAsserter, len(rule.TypeParams))
		allRuleVarsBound := true
		for _, tp := range rule.TypeParams {
			fn := freshNames[tp]
			bound, ok := rSubst[fn]
			if !ok || containsAnyFreshVar(bound, ruleFresh) {
				allRuleVarsBound = false
				break
			}
			origSubst[tp] = bound
		}
		if !allRuleVarsBound {
			continue
		}
		resolved := make([]ast.TypeAsserter, len(rule.Args))
		for i, a := range rule.Args {
			resolved[i] = ast.SubstituteType(a, origSubst)
		}
		matches = append(matches, ruleMatch{resolvedArgs: resolved, rule: rule, ruleSubst: origSubst})
	}
	if len(matches) == 0 {
		if hasRigidBound {
			return false, fmt.Errorf("no matching constraint (%s %s) in scope", proto.Name.Value, formatTypeNames(instArgs))
		}
		return false, fmt.Errorf("no implementation of protocol %s matching (%s %s)",
			proto.Name.Value, proto.Name.Value, formatTypeNames(instArgs))
	}
	if len(matches) > 1 {
		// Wait if more positions may get bound in a later pass.
		return false, nil
	}
	m := matches[0]
	for _, cs := range m.rule.Constraints {
		instCS := ast.SubstituteConstraint(cs, m.ruleSubst)
		subProto := resolveProtocolInEnv(cs, env)
		if subProto == nil {
			return false, fmt.Errorf("unknown protocol '%s' in impl constraint", cs.ProtocolName)
		}
		if err := checkConcreteConstraint(subProto, instCS.Args, env); err != nil {
			return false, err
		}
	}
	tmp := &Checker{}
	emptyVars := make(map[string]bool)
	for i, a := range instArgs {
		if !boundPositions[i] {
			if err := tmp.unify(a, m.resolvedArgs[i], subst, freshVars, emptyVars, env); err != nil {
				return false, err
			}
		}
	}
	return true, nil
}

// expandAllActiveConstraints returns all constraints in env plus any transitive
// protocol SuperConstraints (e.g. `where (Ord a)` implies `(Eq a)`).
func expandAllActiveConstraints(env *TypeEnv) []*ast.TypeConstraint {
	if env == nil {
		return nil
	}
	queue := append([]*ast.TypeConstraint(nil), env.Constraints()...)
	seen := make(map[string]bool, len(queue))
	var result []*ast.TypeConstraint

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		key := cur.Key()
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, cur)

		proto := resolveProtocolInEnv(cur, env)
		if proto == nil || len(proto.SuperConstraints) == 0 || len(proto.TypeParams) != len(cur.Args) {
			continue
		}
		psubst := make(map[string]ast.TypeAsserter, len(proto.TypeParams))
		for i, tp := range proto.TypeParams {
			psubst[tp.Value] = cur.Args[i]
		}
		for _, sc := range proto.SuperConstraints {
			expanded := ast.SubstituteConstraint(sc, psubst)
			if !seen[expanded.Key()] {
				queue = append(queue, expanded)
			}
		}
	}
	return result
}

func envSatisfiesConstraint(proto *ast.Protocol, args []ast.TypeAsserter, env *TypeEnv) bool {
	if env == nil || proto == nil {
		return false
	}
	targetArgsKey := ast.TupleTypeKey(args)
	for _, active := range expandAllActiveConstraints(env) {
		if constraintMatchesProtocol(active, proto) && ast.TupleTypeKey(active.Args) == targetArgsKey {
			return true
		}
	}
	return false
}

// isAssignableInEnv extends ast.IsAssignableTo with constraint awareness so a rigid
// TypeVar `a` with `where (Printable a)` can flow to existential parameter `Printable`,
// and a generic FnType (e.g. `id`) can flow where a compatible concrete FnType is expected.
func isAssignableInEnv(actual, expected ast.TypeAsserter, env *TypeEnv) bool {
	if ast.IsAssignableTo(actual, expected) {
		return true
	}
	if expProto, ok := expected.(*ast.Protocol); ok && len(expProto.TypeParams) == 1 {
		if env != nil {
			if merged := env.ProtocolByIdentity(expProto); merged != nil {
				expProto = merged
			}
		}
		if checkConcreteConstraint(expProto, []ast.TypeAsserter{actual}, env) == nil {
			return true
		}
	}
	// Allow passing a protocol function (e.g. `Printable.show`) where a compatible concrete FnType is expected,
	// including via blanket/generic protocol impls (e.g. `(Fn [(Box Int)] Str)`).
	if actPM, ok := actual.(*ast.ProtocolFnType); ok {
		if expFn, ok := expected.(*ast.FnType); ok && !expFn.IsGeneric() {
			tmp := &Checker{}
			if err := tmp.unifyProtocolMethodArg(expFn, actPM, make(map[string]ast.TypeAsserter), nil, env); err == nil {
				return true
			}
		}
	}
	// Allow passing a generic FnType (e.g. `id`) where a compatible concrete FnType is expected.
	if actFn, ok := actual.(*ast.FnType); ok && actFn.IsGeneric() {
		if expFn, ok := expected.(*ast.FnType); ok && !expFn.IsGeneric() {
			tmp := &Checker{}
			inst, fresh := tmp.InstantiateFnType(actFn)
			subst := make(map[string]ast.TypeAsserter)
			if err := tmp.unifyFnType(expFn, inst, subst, fresh, make(map[string]bool), env); err != nil {
				return false
			}
			resolveSubstTransitive(subst)
			if len(inst.Constraints) > 0 {
				if err := tmp.verifyConstraints(nil, "fn", inst.Constraints, subst, fresh, nil, env); err != nil {
					return false
				}
			}
			return true
		}
	}
	return false
}

func constraintMatchesProtocol(cs *ast.TypeConstraint, proto *ast.Protocol) bool {
	if cs == nil || proto == nil {
		return false
	}
	if cs.Protocol != nil {
		return cs.Protocol.SameIdentity(proto)
	}
	return cs.ProtocolName == proto.Name.Value
}

func resolveProtocolInEnv(cs *ast.TypeConstraint, env *TypeEnv) *ast.Protocol {
	if cs == nil {
		return nil
	}
	if env != nil {
		if cs.Protocol != nil {
			if resolved := env.ProtocolByIdentity(cs.Protocol); resolved != nil {
				return resolved
			}
			return env.CloneProtocol(cs.Protocol)
		}
		if b, ok := env.Get(cs.ProtocolName); ok && b.Kind == BindProtocol {
			if p, ok := b.Def.(*ast.Protocol); ok {
				return p
			}
		}
	}
	return cs.Protocol
}
