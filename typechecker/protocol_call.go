package typechecker

import (
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

// checkProtocolCall resolves and type-checks a call to a ProtocolFn against concrete
// impls, blanket impl rules, active `where` constraints, or union dispatch expansion.
// Defers checking unannotated `fn` arguments until the target function signature is known
// so parameter types can be inferred bidirectionally.
func (c *Checker) checkProtocolCall(callTok *tokens.Token, pf *ast.ProtocolFn, argNodes []ast.Node, argTypes []ast.TypeAsserter, env *TypeEnv) (ast.TypeAsserter, error) {
	retType, _, err := c.checkProtocolCallWithImpl(callTok, pf, argNodes, argTypes, env)
	return retType, err
}

// checkProtocolCallWithImpl is like checkProtocolCall but also returns the resolved
// concrete *ast.ProtocolImpl when all dispatch arguments are statically concrete
// (non-TypeVar, non-Union, non-Protocol, non-Expr) so Phase 2 can cache ExactKey/DispatchKey.
func (c *Checker) checkProtocolCallWithImpl(callTok *tokens.Token, pf *ast.ProtocolFn, argNodes []ast.Node, argTypes []ast.TypeAsserter, env *TypeEnv) (ast.TypeAsserter, *ast.ProtocolImpl, error) {
	if err := pf.CheckArity(len(argTypes)); err != nil {
		return nil, nil, typeErr(callTok, "%v", err)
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
		if err := c.checkCallArgs(callTok, pf.Name, sig, argNodes, resolvedArgs, env); err != nil {
			return nil, err
		}
		return sig.ReturnType, nil
	}

	// If some dispatch arg is a deferred unannotated fn (e.g. `fold (fn [acc x] ...) 0 xs`
	// where `xs : IntList` uniquely determines `Foldable IntList Int`), resolve via non-nil positions.
	if hasNilDispatch {
		if !hasConcreteDispatch {
			return nil, nil, typeErr(callTok, "%s: cannot dispatch protocol %s on anonymous fn without expected types; define a typed function with 'anno' and 'defn'", pf.Name, pf.Protocol.Name.Value)
		}
		if hasTypeVarDispatch {
			sig, ok, err := c.resolveProtocolSigFromConstraintsPartial(pf, dispatchArgTypes, env)
			if err != nil {
				return nil, nil, typeErr(callTok, "%v", err)
			}
			if ok {
				rt, rErr := resolveAndCheckSig(sig)
				return rt, nil, rErr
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
			rt, rErr := resolveAndCheckSig(matches[0].Sig)
			return rt, nil, rErr
		}
		if len(matches) == 0 {
			return nil, nil, typeErr(callTok, "%s: no implementation of protocol %s matching known arguments", pf.Name, pf.Protocol.Name.Value)
		}
		return nil, nil, typeErr(callTok, "%s: ambiguous dispatch for protocol %s with anonymous fn; define a typed function with 'anno' and 'defn'", pf.Name, pf.Protocol.Name.Value)
	}

	// Case A0: Generic constraint dispatch (dispatch args contain rigid TypeVars from an enclosing generic fn).
	// If no active constraint matches, fall through to Case B (e.g. recursive call inside a concrete impl
	// whose function introduces a local TypeVar like `fold [(Fn [b Int] b) b IntList] b`).
	if hasTypeVarDispatch {
		sig, ok, err := c.resolveProtocolSigFromConstraints(pf, dispatchArgTypes, env)
		if err != nil {
			return nil, nil, typeErr(callTok, "%v", err)
		}
		if ok {
			rt, rErr := resolveAndCheckSig(sig)
			return rt, nil, rErr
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
				return nil, nil, typeErr(callTok,
					"%s: cannot call multi-position protocol function %s.%s on existential protocol type %s; use a constrained generic with (where (%s a)) instead",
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
				return nil, nil, err
			}
			rt, rErr := resolveAndCheckSig(abstractSig)
			return rt, nil, rErr
		}
	}

	// Case B0: Built-in binary protocols (Eq, Ord) on Unions (including Maybe, Result, Expr),
	// concrete unnamed Structs (`{:a Int}`), or VecLiteralType tuples: enforce common assignable
	// type + full recursive protocol constraint.
	if isBuiltinBinaryProtoFn(pf) && len(dispatchArgTypes) == 2 && needsCrossVariantEqCheck(dispatchArgTypes[0], dispatchArgTypes[1]) {
		sig, err := resolveCrossVariantEqSig(callTok, pf, dispatchArgTypes, env)
		if err != nil {
			return nil, nil, err
		}
		rt, rErr := resolveAndCheckSig(sig)
		return rt, nil, rErr
	}

	// Case B0b: Built-in unary protocols (ToStr, Hash) on Unions (Expr, Tree, ...) or concrete unnamed Structs:
	// verify every variant / field satisfies the protocol recursively.
	if isBuiltinUnaryProtoFn(pf) && len(dispatchArgTypes) == 1 && isUnionOrConcreteStruct(dispatchArgTypes[0]) {
		if err := checkConcreteConstraint(pf.Protocol, []ast.TypeAsserter{dispatchArgTypes[0]}, env); err != nil {
			return nil, nil, typeErr(argToken(argNodes, pf.Spec.DispatchIndices[0], callTok), "%s: %v", pf.Name, err)
		}
		rt, rErr := resolveAndCheckSig(&ast.FnType{
			Token:      callTok,
			Args:       []ast.TypeAsserter{dispatchArgTypes[0]},
			ReturnType: builtinUnaryReturnType(pf),
		})
		return rt, nil, rErr
	}

	// Case B: Try direct static resolution first (covers concrete types AND explicit Union/Expr impls).
	if impl, err := pf.ResolveStatic(dispatchArgTypes); err == nil {
		rt, rErr := resolveAndCheckSig(impl.Sig)
		if rErr != nil {
			return nil, nil, rErr
		}
		if allConcreteForStaticImplKey(dispatchArgTypes) {
			return rt, impl, nil
		}
		return rt, nil, nil
	} else {
		if isBuiltinBinaryProtoFn(pf) && len(dispatchArgTypes) == 2 {
			sig, eqErr := resolveCrossVariantEqSig(callTok, pf, dispatchArgTypes, env)
			if eqErr != nil {
				return nil, nil, eqErr
			}
			rt, rErr := resolveAndCheckSig(sig)
			return rt, nil, rErr
		}
		dispatchErrTok := callTok
		if len(pf.Spec.DispatchIndices) == 1 {
			dispatchErrTok = argToken(argNodes, pf.Spec.DispatchIndices[0], callTok)
		}
		// Case C: If any dispatch arg is a Union, check every
		// variant combination against registered impls and combine their return types.
		expanded := expandUnionDispatchTuples(dispatchArgTypes)
		if expanded == nil {
			return nil, nil, typeErr(dispatchErrTok, "%v", err)
		}
		var retTypes []ast.TypeAsserter
		for _, tuple := range expanded {
			impl, uErr := pf.ResolveStatic(tuple)
			if uErr != nil {
				return nil, nil, typeErr(dispatchErrTok, "%v", uErr)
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
					return nil, nil, gErr
				}
				retTypes = append(retTypes, rt)
				continue
			}
			resolvedArgs, fErr := c.fillDeferredFnArgs(impl.Sig, argNodes, argTypes, env)
			if fErr != nil {
				return nil, nil, fErr
			}
			// Check non-dispatch arguments against this impl's signature.
			if err := checkNonDispatchArgs(callTok, pf, impl.Sig, argNodes, resolvedArgs, env); err != nil {
				return nil, nil, err
			}
			retTypes = append(retTypes, impl.Sig.ReturnType)
		}
		return ast.CombineTypes(retTypes...), nil, nil
	}
}

// isConcreteForStaticImplKey reports whether t is a statically concrete type whose
// runtime value is guaranteed to dispatch to the single ProtocolImpl chosen by ResolveStatic.
func isConcreteForStaticImplKey(t ast.TypeAsserter) bool {
	if t == nil || t == ast.ExpType || ast.ContainsTypeVar(t) {
		return false
	}
	if t == ast.AListType || t == ast.AVecType || t == ast.AAnyStructType {
		return false
	}
	switch v := t.(type) {
	case *ast.Union, *ast.Protocol:
		return false
	case *ast.EnumType:
		if ast.HasWildcardTypeArgs(v) {
			return false
		}
	}
	return true
}

func allConcreteForStaticImplKey(types []ast.TypeAsserter) bool {
	for _, t := range types {
		if !isConcreteForStaticImplKey(t) {
			return false
		}
	}
	return len(types) > 0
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

func isBuiltinUnaryProtoFn(pf *ast.ProtocolFn) bool {
	return pf != nil && pf.Protocol != nil && (pf.Protocol.IsBuiltinToStr || pf.Protocol.IsBuiltinHash)
}

func builtinUnaryReturnType(pf *ast.ProtocolFn) ast.TypeAsserter {
	if pf != nil && pf.Protocol != nil && pf.Protocol.IsBuiltinHash {
		return ast.AIntType
	}
	return ast.AStrType
}

func isBuiltinBinaryProtoFn(pf *ast.ProtocolFn) bool {
	return pf != nil && (pf.Spec.CrossVariantFalse || (pf.Protocol != nil && pf.Protocol.IsBuiltinOrd))
}

func builtinBinaryReturnType(pf *ast.ProtocolFn, common ast.TypeAsserter) ast.TypeAsserter {
	if pf != nil && pf.Protocol != nil && pf.Protocol.IsBuiltinOrd {
		switch pf.Name {
		case "cmp":
			return ast.OrderingType()
		case "min", "max":
			return common
		default:
			return ast.ABoolType
		}
	}
	return ast.ABoolType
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
		ReturnType: builtinBinaryReturnType(pf, common),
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
		loweredArg, checked, err := c.checkExprWithExpected(argNodes[i], expected, env)
		if err != nil {
			return nil, err
		}
		argNodes[i] = loweredArg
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
		if !constraintMatchesProtocol(cs, pf.Protocol) || len(cs.Args) != len(pf.Protocol.TypeParams) {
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
		var sig *ast.FnType
		if pf.Spec.TemplateSig != nil {
			sig = instantiateMethodTemplateSig(pf.Spec, pf.Protocol.TypeParams, cs.Args, outerSet)
		} else {
			var err error
			sig, err = EvalGenericFnType(pf.GetToken(), &ast.Symbol{Value: pf.Name}, pf.Spec.RawArgs, pf.Spec.RawReturn, pf.Spec.RawWhere, typeEnv, outerSet)
			if err != nil {
				return nil, false, err
			}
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
			if _, isPM := dt.(*ast.ProtocolFnType); isPM {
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
	if t == nil || t == ast.ExpType {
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
