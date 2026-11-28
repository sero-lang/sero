package typechecker

import (
	"fmt"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

// InstantiateFnType alpha-renames all quantified TypeParams of fnType to fresh,
// globally unique TypeVar names so nested and recursive generic calls never capture
// rigid enclosing type variables.
func (c *Checker) InstantiateFnType(fnType *ast.FnType) (*ast.FnType, map[string]bool) {
	if !fnType.IsGeneric() {
		return fnType, nil
	}
	subst := make(map[string]ast.TypeAsserter, len(fnType.TypeParams))
	freshVars := make(map[string]bool, len(fnType.TypeParams))
	newParams := make([]string, len(fnType.TypeParams))
	for i, name := range fnType.TypeParams {
		freshName := fmt.Sprintf("$%s#%d", name, c.freshVarID())
		freshVars[freshName] = true
		newParams[i] = freshName
		subst[name] = &ast.TypeVar{Name: freshName}
	}

	args := make([]ast.TypeAsserter, len(fnType.Args))
	for i, a := range fnType.Args {
		args[i] = ast.SubstituteType(a, subst)
	}
	ret := ast.SubstituteType(fnType.ReturnType, subst)
	var constraints []*ast.TypeConstraint
	if len(fnType.Constraints) > 0 {
		constraints = make([]*ast.TypeConstraint, len(fnType.Constraints))
		for i, cs := range fnType.Constraints {
			constraints[i] = ast.SubstituteConstraint(cs, subst)
		}
	}
	return &ast.FnType{
		Token:       fnType.Token,
		TypeParams:  newParams,
		Constraints: constraints,
		Args:        args,
		ReturnType:  ret,
	}, freshVars
}

// checkGenericCall performs two-pass call-site unification, constraint checking,
// and return-type instantiation for a generic FnType.
func (c *Checker) checkGenericCall(callTok *tokens.Token, fnName string, fnType *ast.FnType, argNodes []ast.Node, argTypes []ast.TypeAsserter, env *TypeEnv) (ast.TypeAsserter, error) {
	minArity, isVariadic := ast.FnArity(fnType)
	if isVariadic {
		if len(argTypes) < minArity {
			return nil, typeErr(callTok, "%s: expected at least %d arguments, got %d", fnName, minArity, len(argTypes))
		}
	} else {
		if len(argTypes) != minArity {
			return nil, typeErr(callTok, "%s: expected %d arguments, got %d", fnName, minArity, len(argTypes))
		}
	}

	inst, freshVars := c.InstantiateFnType(fnType)
	subst := make(map[string]ast.TypeAsserter, len(freshVars))
	emptyContainerVars := make(map[string]bool)

	var varElem ast.TypeAsserter
	if isVariadic {
		varElem = inst.Args[minArity].(*ast.VariadicType).ElementType
	}
	paramForArg := func(i int) ast.TypeAsserter {
		if i < minArity {
			return inst.Args[i]
		}
		return varElem
	}

	// Track deferred higher-order arguments (ProtocolMethodType or generic FnType)
	// so Pass 1 binds concrete data args (e.g. `(List Int)` in `map show xs`) first.
	var deferred []int
	for i, argType := range argTypes {
		if _, isPM := argType.(*ast.ProtocolMethodType); isPM {
			deferred = append(deferred, i)
			continue
		}
		if argFn, isFn := argType.(*ast.FnType); isFn && argFn.IsGeneric() {
			deferred = append(deferred, i)
			continue
		}
		expected := paramForArg(i)
		if err := c.unify(expected, argType, subst, freshVars, emptyContainerVars, env); err != nil {
			return nil, typeErr(argToken(argNodes, i, callTok), "%s: argument %d: %v", fnName, i+1, err)
		}
	}

	// Pass 2: resolve deferred ProtocolMethodType and generic FnType arguments.
	for _, i := range deferred {
		expected := ast.SubstituteType(paramForArg(i), subst)
		argType := argTypes[i]

		switch at := argType.(type) {
		case *ast.ProtocolMethodType:
			if err := c.unifyProtocolMethodArg(expected, at, subst, freshVars, env); err != nil {
				return nil, typeErr(argToken(argNodes, i, callTok), "%s: argument %d: %v", fnName, i+1, err)
			}
		case *ast.FnType:
			// Alpha-rename the generic function argument so its own type vars unify cleanly.
			argInst, argFresh := c.InstantiateFnType(at)
			mergedFresh := make(map[string]bool, len(freshVars)+len(argFresh))
			for k := range freshVars {
				mergedFresh[k] = true
			}
			for k := range argFresh {
				mergedFresh[k] = true
			}
			if err := c.unify(expected, argInst, subst, mergedFresh, emptyContainerVars, env); err != nil {
				return nil, typeErr(argToken(argNodes, i, callTok), "%s: argument %d: %v", fnName, i+1, err)
			}
			// Verify any constraints carried by the passed generic function argument.
			if len(argInst.Constraints) > 0 {
				if err := c.verifyConstraints(callTok, fnName, argInst.Constraints, subst, mergedFresh, env); err != nil {
					return nil, err
				}
			}
		}
	}

	// Resolve remaining chained substitutions (e.g. $a#2 -> $b#1 -> Int).
	resolveSubstTransitive(subst)

	// Pass 3: verify all `where` constraints and propagate multi-param output type vars.
	if len(inst.Constraints) > 0 {
		if err := c.verifyConstraints(callTok, fnName, inst.Constraints, subst, freshVars, env); err != nil {
			return nil, err
		}
		resolveSubstTransitive(subst)
	}

	// Instantiate return type.
	retType := ast.SubstituteType(inst.ReturnType, subst)

	// Handle any remaining unbound fresh vars (e.g. `car '()`, `cdr '()`, `(append)`).
	if containsAnyFreshVar(retType, freshVars) {
		retType = resolveUnboundEmptyReturn(retType, freshVars, emptyContainerVars, isVariadic && len(argTypes) == minArity)
		if containsAnyFreshVar(retType, freshVars) {
			return nil, typeErr(callTok, "%s: cannot infer return type %s from arguments", fnName, ast.TypeName(retType))
		}
	}

	return retType, nil
}

// unify structurally matches pattern (possibly containing freshVars) against actual,
// recording variable bindings into subst.
func (c *Checker) unify(pattern, actual ast.TypeAsserter, subst map[string]ast.TypeAsserter, freshVars map[string]bool, emptyContainerVars map[string]bool, env *TypeEnv) error {
	if pattern == nil || actual == nil {
		return fmt.Errorf("expected %s, got %s", ast.TypeName(pattern), ast.TypeName(actual))
	}
	if pattern == ast.ExpType {
		return nil
	}

	// If actual is itself a fresh var (e.g., unifying a generic FnType arg), bind in reverse.
	if actTV, ok := actual.(*ast.TypeVar); ok && freshVars[actTV.Name] {
		if bound, exists := subst[actTV.Name]; exists {
			return c.unify(pattern, bound, subst, freshVars, emptyContainerVars, env)
		}
		if patTV, patIsTV := pattern.(*ast.TypeVar); patIsTV && patTV.Name == actTV.Name {
			return nil
		}
		subst[actTV.Name] = ast.SubstituteType(pattern, subst)
		return nil
	}

	// Pattern is a TypeVar.
	if tv, ok := pattern.(*ast.TypeVar); ok {
		if !freshVars[tv.Name] {
			// Rigid type variable: only matches the exact same rigid TypeVar.
			if actTV, ok := actual.(*ast.TypeVar); ok && actTV.Name == tv.Name {
				return nil
			}
			return fmt.Errorf("expected %s, got %s", tv.Name, ast.TypeName(actual))
		}
		if bound, exists := subst[tv.Name]; exists {
			bound = ast.SubstituteType(bound, subst)
			if boundTV, ok := bound.(*ast.TypeVar); ok && freshVars[boundTV.Name] {
				subst[boundTV.Name] = actual
				return nil
			}
			return unifyBoundVar(tv.Name, bound, actual, subst)
		}
		subst[tv.Name] = actual
		return nil
	}

	// If pattern contains no fresh type variables, delegate to constraint-aware assignability.
	if !containsAnyFreshVar(pattern, freshVars) {
		if isAssignableInEnv(actual, pattern, false, env) {
			return nil
		}
		return fmt.Errorf("expected %s, got %s", ast.TypeName(pattern), ast.TypeName(actual))
	}

	switch pat := pattern.(type) {
	case *ast.ListType:
		actList := unwrapListType(actual)
		if actList == nil {
			return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))
		}
		if actList.ElementType == nil {
			// Empty list () matches any (List a) without forcing a = Expr.
			markEmptyContainerVars(pat.ElementType, freshVars, emptyContainerVars)
			return nil
		}
		return c.unify(pat.ElementType, actList.ElementType, subst, freshVars, emptyContainerVars, env)

	case *ast.VecType:
		if actVec, ok := unwrapVecType(actual); ok {
			if actVec.ElementType == nil {
				markEmptyContainerVars(pat.ElementType, freshVars, emptyContainerVars)
				return nil
			}
			return c.unify(pat.ElementType, actVec.ElementType, subst, freshVars, emptyContainerVars, env)
		}
		if actLit, ok := unwrapVecLiteralType(actual); ok {
			if len(actLit.ElementType) == 0 {
				markEmptyContainerVars(pat.ElementType, freshVars, emptyContainerVars)
				return nil
			}
			return c.unify(pat.ElementType, ast.CombineTypes(actLit.ElementType...), subst, freshVars, emptyContainerVars, env)
		}
		return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))

	case *ast.VecLiteralType:
		actLit, ok := unwrapVecLiteralType(actual)
		if !ok || len(actLit.ElementType) != len(pat.ElementType) {
			return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))
		}
		for i := range pat.ElementType {
			if err := c.unify(pat.ElementType[i], actLit.ElementType[i], subst, freshVars, emptyContainerVars, env); err != nil {
				return err
			}
		}
		return nil

	case *ast.MapType:
		actMap := unwrapMapType(actual)
		if actMap == nil {
			return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))
		}
		if err := c.unify(pat.KeyType, actMap.KeyType, subst, freshVars, emptyContainerVars, env); err != nil {
			return err
		}
		return c.unify(pat.ValueType, actMap.ValueType, subst, freshVars, emptyContainerVars, env)

	case *ast.StructType:
		actStruct := unwrapStructType(actual)
		if actStruct == nil || actStruct.Entries == nil {
			return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))
		}
		for fieldName, actField := range actStruct.Entries {
			patField, exists := pat.Entries[fieldName]
			if !exists {
				return fmt.Errorf("unknown field %s for %s", fieldName, ast.TypeName(ast.SubstituteType(pattern, subst)))
			}
			if err := c.unify(patField.Type, actField.Type, subst, freshVars, emptyContainerVars, env); err != nil {
				return fmt.Errorf("field %s: %v", fieldName, err)
			}
		}
		return nil

	case *ast.FnType:
		actFn, ok := actual.(*ast.FnType)
		if !ok {
			return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))
		}
		return c.unifyFnType(pat, actFn, subst, freshVars, emptyContainerVars, env)

	case *ast.Union:
		return c.unifyUnion(pat, actual, subst, freshVars, emptyContainerVars, env)

	default:
		if isAssignableInEnv(actual, ast.SubstituteType(pattern, subst), false, env) {
			return nil
		}
		return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))
	}
}

func unifyBoundVar(varName string, bound, actual ast.TypeAsserter, subst map[string]ast.TypeAsserter) error {
	// Upgrade empty container bindings to concrete element types.
	if bList, ok := bound.(*ast.ListType); ok && bList.ElementType == nil {
		if _, isList := actual.(*ast.ListType); isList {
			subst[varName] = actual
			return nil
		}
	}
	if aList, ok := actual.(*ast.ListType); ok && aList.ElementType == nil {
		if _, isList := bound.(*ast.ListType); isList {
			return nil
		}
	}
	if bLit, ok := bound.(*ast.VecLiteralType); ok && len(bLit.ElementType) == 0 {
		if _, isVec := actual.(*ast.VecType); isVec {
			subst[varName] = actual
			return nil
		}
	}
	if aLit, ok := actual.(*ast.VecLiteralType); ok && len(aLit.ElementType) == 0 {
		if _, isVec := bound.(*ast.VecType); isVec {
			return nil
		}
	}

	// Strict nominal consistency: preserve nominal distinctions like MyInt vs Int.
	if ast.IsAssignableTo(actual, bound, true) {
		return nil
	}
	// Allow upgrading from a narrower variant into a Union (e.g. Int -> (Union Nil Int)).
	if _, isUnion := actual.(*ast.Union); isUnion && ast.IsAssignableTo(bound, actual, true) {
		subst[varName] = actual
		return nil
	}
	// Allow anonymous struct literal to satisfy struct-backed CustomType (e.g. {} -> ExecConfig).
	if ast.NeedsStructCoercion(bound) && ast.IsAssignableTo(actual, bound, false) {
		return nil
	}
	return fmt.Errorf("expected %s, got %s", ast.TypeName(bound), ast.TypeName(actual))
}

func (c *Checker) unifyFnType(pat, act *ast.FnType, subst map[string]ast.TypeAsserter, freshVars map[string]bool, emptyContainerVars map[string]bool, env *TypeEnv) error {
	patMin, patVar := ast.FnArity(pat)
	actMin, actVar := ast.FnArity(act)

	if !patVar {
		if !actVar {
			if actMin != patMin {
				return fmt.Errorf("expected function with %d argument(s), got %d", patMin, actMin)
			}
			for i := 0; i < patMin; i++ {
				if err := c.unify(pat.Args[i], act.Args[i], subst, freshVars, emptyContainerVars, env); err != nil {
					return err
				}
			}
		} else {
			// Variadic actual function (e.g. + : [..Int] Int) satisfies fixed pattern (e.g. [b a] b).
			if patMin < actMin {
				return fmt.Errorf("expected function accepting %d argument(s), got minimum %d", patMin, actMin)
			}
			actVarElem := act.Args[actMin].(*ast.VariadicType).ElementType
			for i := 0; i < patMin; i++ {
				actArg := actVarElem
				if i < actMin {
					actArg = act.Args[i]
				}
				if err := c.unify(pat.Args[i], actArg, subst, freshVars, emptyContainerVars, env); err != nil {
					return err
				}
			}
		}
	} else {
		if !actVar || actMin > patMin {
			return fmt.Errorf("expected variadic function compatible with %s, got %s", ast.TypeName(pat), ast.TypeName(act))
		}
		patVarElem := pat.Args[patMin].(*ast.VariadicType).ElementType
		actVarElem := act.Args[actMin].(*ast.VariadicType).ElementType
		for i := 0; i < patMin; i++ {
			actArg := actVarElem
			if i < actMin {
				actArg = act.Args[i]
			}
			if err := c.unify(pat.Args[i], actArg, subst, freshVars, emptyContainerVars, env); err != nil {
				return err
			}
		}
		if err := c.unify(patVarElem, actVarElem, subst, freshVars, emptyContainerVars, env); err != nil {
			return err
		}
	}

	return c.unify(pat.ReturnType, act.ReturnType, subst, freshVars, emptyContainerVars, env)
}

func (c *Checker) unifyUnion(pat *ast.Union, actual ast.TypeAsserter, subst map[string]ast.TypeAsserter, freshVars map[string]bool, emptyContainerVars map[string]bool, env *TypeEnv) error {
	var concreteVariants []ast.TypeAsserter
	var varVariants []ast.TypeAsserter
	for _, v := range pat.Variants {
		if containsAnyFreshVar(v, freshVars) {
			varVariants = append(varVariants, v)
		} else {
			concreteVariants = append(concreteVariants, v)
		}
	}

	matchesAnyConcrete := func(t ast.TypeAsserter) bool {
		for _, cv := range concreteVariants {
			if isAssignableInEnv(t, cv, false, env) {
				return true
			}
		}
		return false
	}

	if actVariants := unwrapUnionVariants(actual); len(actVariants) > 0 {
		var uncovered []ast.TypeAsserter
		for _, av := range actVariants {
			if !matchesAnyConcrete(av) {
				uncovered = append(uncovered, av)
			}
		}
		if len(uncovered) == 0 {
			return nil
		}
		if len(varVariants) == 1 {
			return c.unify(varVariants[0], ast.CombineTypes(uncovered...), subst, freshVars, emptyContainerVars, env)
		}
		for _, uv := range uncovered {
			matched := false
			for _, vv := range varVariants {
				trial := copySubst(subst)
				if c.unify(vv, uv, trial, freshVars, emptyContainerVars, env) == nil {
					for k, val := range trial {
						subst[k] = val
					}
					matched = true
					break
				}
			}
			if !matched {
				return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pat, subst)), ast.TypeName(actual))
			}
		}
		return nil
	}

	// Single non-union actual value.
	if matchesAnyConcrete(actual) {
		return nil
	}
	if len(varVariants) == 1 {
		return c.unify(varVariants[0], actual, subst, freshVars, emptyContainerVars, env)
	}
	for _, vv := range varVariants {
		trial := copySubst(subst)
		if c.unify(vv, actual, trial, freshVars, emptyContainerVars, env) == nil {
			for k, val := range trial {
				subst[k] = val
			}
			return nil
		}
	}
	return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pat, subst)), ast.TypeName(actual))
}

// unifyProtocolMethodArg resolves a first-class protocol method (e.g. `show` in `map show (list 1 2 3)`)
// against an expected FnType whose argument types have been populated by Pass 1.
func (c *Checker) unifyProtocolMethodArg(expected ast.TypeAsserter, pm *ast.ProtocolMethodType, subst map[string]ast.TypeAsserter, freshVars map[string]bool, env *TypeEnv) error {
	if expected == ast.ExpType {
		return nil
	}
	expFn, ok := expected.(*ast.FnType)
	if !ok {
		return fmt.Errorf("expected %s, got protocol method %s", ast.TypeName(expected), pm.Fn.Name)
	}

	pf := pm.Fn
	if b, found := env.Get(pf.Protocol.Name.Value); found && b.Kind == BindProtocol {
		if clonedProto, ok := b.Def.(*ast.Protocol); ok {
			if clonedPF, ok := clonedProto.Fns[pf.Name]; ok {
				pf = clonedPF
			}
		}
	}

	expMin, expVar := ast.FnArity(expFn)
	if expVar != pf.Spec.IsVariadic || expMin != pf.Spec.MinArity {
		return fmt.Errorf("protocol method %s arity does not match expected %s", pf.Name, ast.TypeName(expFn))
	}

	dispatchArgTypes := make([]ast.TypeAsserter, len(pf.Spec.DispatchIndices))
	for i, idx := range pf.Spec.DispatchIndices {
		dt := ast.SubstituteType(expFn.Args[idx], subst)
		if containsAnyFreshVar(dt, freshVars) {
			return fmt.Errorf("cannot infer type for protocol method %s from %s", pf.Name, ast.TypeName(expFn))
		}
		dispatchArgTypes[i] = dt
	}

	// Resolve either against active constraints in env (when inside a generic defn)
	// or against concrete impls on pf.
	if sig, ok, err := c.resolveProtocolSigFromConstraints(pf, dispatchArgTypes, env); err != nil {
		return err
	} else if ok {
		return c.unifyFnType(expFn, sig, subst, freshVars, make(map[string]bool), env)
	}

	impl, err := pf.ResolveStatic(dispatchArgTypes)
	if err != nil {
		return err
	}
	if impl.Sig.IsGeneric() {
		implInst, implFresh := c.InstantiateFnType(impl.Sig)
		merged := make(map[string]bool, len(freshVars)+len(implFresh))
		for k := range freshVars {
			merged[k] = true
		}
		for k := range implFresh {
			merged[k] = true
		}
		return c.unifyFnType(expFn, implInst, subst, merged, make(map[string]bool), env)
	}
	return c.unifyFnType(expFn, impl.Sig, subst, freshVars, make(map[string]bool), env)
}

// verifyConstraints checks every constraint in constraints after substitution,
// propagating any output type variables from multi-parameter protocols (e.g. Merge a b out).
func (c *Checker) verifyConstraints(callTok *tokens.Token, fnName string, constraints []*ast.TypeConstraint, subst map[string]ast.TypeAsserter, freshVars map[string]bool, env *TypeEnv) error {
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
			first := ast.SubstituteConstraint(next[0], subst)
			return typeErr(callTok, "%s: cannot satisfy constraint %s (unbound type variable)", fnName, first.String())
		}
		pending = next
	}
	return nil
}

// checkConcreteConstraint verifies that proto is satisfied for args (which may be concrete types
// or rigid enclosing TypeVars covered by active TypeEnv constraints).
func checkConcreteConstraint(proto *ast.Protocol, args []ast.TypeAsserter, env *TypeEnv) error {
	// 1. Check active constraints in env (including transitive super-constraints).
	if envSatisfiesConstraint(proto.Name.Value, args, env) {
		return nil
	}

	// 2. If any arg still contains a rigid TypeVar and wasn't in env constraints, it cannot match concrete impls.
	for _, a := range args {
		if ast.ContainsTypeVar(a) {
			return fmt.Errorf("type %s does not satisfy constraint (%s %s)",
				formatTypeNames(args), proto.Name.Value, formatTypeNames(args))
		}
	}

	// 3. Single-parameter protocol: delegate to HasImplForType (handles exact, fallback, unions).
	if len(proto.TypeParams) == 1 && len(args) == 1 {
		if proto.HasImplForType(args[0]) {
			return nil
		}
		return fmt.Errorf("type %s does not satisfy constraint (%s %s)",
			ast.TypeName(args[0]), proto.Name.Value, ast.TypeName(args[0]))
	}

	// 4. Multi-parameter protocol: check concrete ImplTuples under strict nominal matching.
	if proto.ImplTypeKeys[ast.TupleTypeKey(args)] {
		return nil
	}
	for _, tuple := range proto.ImplTuples {
		if len(tuple) != len(args) {
			continue
		}
		matched := true
		for i := range args {
			if !ast.IsAssignableTo(args[i], tuple[i], true) {
				matched = false
				break
			}
		}
		if matched {
			return nil
		}
	}
	return fmt.Errorf("types [%s] do not satisfy constraint (%s %s)",
		formatTypeNames(args), proto.Name.Value, formatTypeNames(args))
}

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
		if active.ProtocolName != proto.Name.Value || len(active.Args) != len(instArgs) {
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

	// If any bound position still contains a rigid TypeVar, it can't match concrete ImplTuples.
	for i, a := range instArgs {
		if boundPositions[i] && ast.ContainsTypeVar(a) {
			return false, fmt.Errorf("no matching constraint (%s %s) in scope", proto.Name.Value, formatTypeNames(instArgs))
		}
	}

	// Match concrete ImplTuples on bound positions and bind remaining fresh output vars.
	var matches [][]ast.TypeAsserter
	for _, tuple := range proto.ImplTuples {
		if len(tuple) != len(instArgs) {
			continue
		}
		matched := true
		for i := range instArgs {
			if boundPositions[i] && !ast.IsAssignableTo(instArgs[i], tuple[i], true) {
				matched = false
				break
			}
		}
		if matched {
			matches = append(matches, tuple)
		}
	}
	if len(matches) == 0 {
		return false, fmt.Errorf("no implementation of protocol %s matching (%s %s)",
			proto.Name.Value, proto.Name.Value, formatTypeNames(instArgs))
	}
	if len(matches) > 1 {
		// Wait if more positions may get bound in a later pass.
		return false, nil
	}
	for i, a := range instArgs {
		if tv, ok := a.(*ast.TypeVar); ok && freshVars[tv.Name] {
			subst[tv.Name] = matches[0][i]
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

func envSatisfiesConstraint(protoName string, args []ast.TypeAsserter, env *TypeEnv) bool {
	if env == nil {
		return false
	}
	targetKey := protoName + ":" + ast.TupleTypeKey(args)
	for _, active := range expandAllActiveConstraints(env) {
		if active.Key() == targetKey {
			return true
		}
	}
	return false
}

// isAssignableInEnv extends ast.IsAssignableTo with constraint awareness so a rigid
// TypeVar `a` with `where (Printable a)` can flow to existential parameter `Printable`,
// and a generic FnType (e.g. `id`) can flow where a compatible concrete FnType is expected.
func isAssignableInEnv(actual, expected ast.TypeAsserter, strictNominal bool, env *TypeEnv) bool {
	if ast.IsAssignableTo(actual, expected, strictNominal) {
		return true
	}
	if expProto, ok := expected.(*ast.Protocol); ok && len(expProto.TypeParams) == 1 {
		if _, isTV := actual.(*ast.TypeVar); isTV {
			return envSatisfiesConstraint(expProto.Name.Value, []ast.TypeAsserter{actual}, env)
		}
	}
	// Allow passing a generic FnType (e.g. `id`) where a compatible concrete FnType is expected.
	if actFn, ok := actual.(*ast.FnType); ok && actFn.IsGeneric() {
		if expFn, ok := expected.(*ast.FnType); ok && !expFn.IsGeneric() {
			tmp := &Checker{}
			inst, fresh := tmp.InstantiateFnType(actFn)
			subst := make(map[string]ast.TypeAsserter)
			if err := tmp.unifyFnType(inst, expFn, subst, fresh, make(map[string]bool), env); err != nil {
				return false
			}
			resolveSubstTransitive(subst)
			if len(inst.Constraints) > 0 {
				if err := tmp.verifyConstraints(nil, "fn", inst.Constraints, subst, fresh, env); err != nil {
					return false
				}
			}
			return true
		}
	}
	return false
}

func resolveProtocolInEnv(cs *ast.TypeConstraint, env *TypeEnv) *ast.Protocol {
	if env != nil {
		if b, ok := env.Get(cs.ProtocolName); ok && b.Kind == BindProtocol {
			if p, ok := b.Def.(*ast.Protocol); ok {
				return p
			}
		}
	}
	return cs.Protocol
}

func resolveSubstTransitive(subst map[string]ast.TypeAsserter) {
	for pass := 0; pass < len(subst)+1; pass++ {
		changed := false
		for k, v := range subst {
			nv := ast.SubstituteType(v, subst)
			if nv != v {
				subst[k] = nv
				changed = true
			}
		}
		if !changed {
			break
		}
	}
}

func containsAnyFreshVar(t ast.TypeAsserter, freshVars map[string]bool) bool {
	if len(freshVars) == 0 || t == nil {
		return false
	}
	for _, name := range ast.CollectTypeVars(t) {
		if freshVars[name] {
			return true
		}
	}
	return false
}

func markEmptyContainerVars(t ast.TypeAsserter, freshVars map[string]bool, emptyVars map[string]bool) {
	for _, name := range ast.CollectTypeVars(t) {
		if freshVars[name] {
			emptyVars[name] = true
		}
	}
}

func resolveUnboundEmptyReturn(ret ast.TypeAsserter, freshVars map[string]bool, emptyVars map[string]bool, zeroVariadic bool) ast.TypeAsserter {
	// If return is `(List $a)` and `$a` came from empty list or 0-arg variadic, return AEmptyListType.
	if lt, ok := ret.(*ast.ListType); ok {
		if tv, isTV := lt.ElementType.(*ast.TypeVar); isTV && freshVars[tv.Name] && (emptyVars[tv.Name] || zeroVariadic) {
			return ast.AEmptyListType
		}
	}
	// If return is `(Union Nil $a)` (e.g. `car '()`) and `$a` came from empty container, result is Nil.
	if u, ok := ret.(*ast.Union); ok {
		fallback := make(map[string]ast.TypeAsserter)
		for _, v := range u.Variants {
			if tv, isTV := v.(*ast.TypeVar); isTV && freshVars[tv.Name] && (emptyVars[tv.Name] || zeroVariadic) {
				fallback[tv.Name] = ast.ANilType
			}
		}
		if len(fallback) > 0 {
			return ast.SubstituteType(ret, fallback)
		}
	}
	return ret
}

func copySubst(src map[string]ast.TypeAsserter) map[string]ast.TypeAsserter {
	dst := make(map[string]ast.TypeAsserter, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func unwrapListType(t ast.TypeAsserter) *ast.ListType {
	if lt, ok := t.(*ast.ListType); ok {
		return lt
	}
	if ct, ok := t.(*ast.CustomType); ok {
		if lt, ok := ct.Def.(*ast.ListType); ok {
			return lt
		}
	}
	return nil
}

func unwrapVecType(t ast.TypeAsserter) (*ast.VecType, bool) {
	if vt, ok := t.(*ast.VecType); ok {
		return vt, true
	}
	if ct, ok := t.(*ast.CustomType); ok {
		if vt, ok := ct.Def.(*ast.VecType); ok {
			return vt, true
		}
	}
	return nil, false
}

func unwrapVecLiteralType(t ast.TypeAsserter) (*ast.VecLiteralType, bool) {
	if vl, ok := t.(*ast.VecLiteralType); ok {
		return vl, true
	}
	if ct, ok := t.(*ast.CustomType); ok {
		if vl, ok := ct.Def.(*ast.VecLiteralType); ok {
			return vl, true
		}
	}
	return nil, false
}

func unwrapMapType(t ast.TypeAsserter) *ast.MapType {
	if mt, ok := t.(*ast.MapType); ok {
		return mt
	}
	if ct, ok := t.(*ast.CustomType); ok {
		if mt, ok := ct.Def.(*ast.MapType); ok {
			return mt
		}
	}
	return nil
}

func unwrapStructType(t ast.TypeAsserter) *ast.StructType {
	if st, ok := t.(*ast.StructType); ok {
		return st
	}
	if ct, ok := t.(*ast.CustomType); ok {
		if st, ok := ct.Def.(*ast.StructType); ok {
			return st
		}
	}
	return nil
}
