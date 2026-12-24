package typechecker

import (
	"fmt"

	"github.com/sero-lang/sero/ast"
)

// ambientUnifyFrame exposes an enclosing generic call's fresh unification variables
// and substitution map while type-checking a deferred callback whose parameter is a
// parameterized handle (e.g. `with_scope (fn [s] ...)` where `s : (Scope $e#1)`).
type ambientUnifyFrame struct {
	fresh map[string]bool
	subst map[string]ast.TypeAsserter
}

func (c *Checker) pushAmbientUnify(fresh map[string]bool, subst map[string]ast.TypeAsserter) {
	c.ambientFrames = append(c.ambientFrames, ambientUnifyFrame{fresh: fresh, subst: subst})
}

func (c *Checker) popAmbientUnify() {
	if len(c.ambientFrames) > 0 {
		c.ambientFrames = c.ambientFrames[:len(c.ambientFrames)-1]
	}
}

func (c *Checker) isAmbientFresh(name string) bool {
	for i := len(c.ambientFrames) - 1; i >= 0; i-- {
		if c.ambientFrames[i].fresh[name] {
			return true
		}
	}
	return false
}

func (c *Checker) lookupAmbient(name string) (ast.TypeAsserter, bool) {
	for i := len(c.ambientFrames) - 1; i >= 0; i-- {
		if v, ok := c.ambientFrames[i].subst[name]; ok {
			return v, true
		}
	}
	return nil, false
}

func (c *Checker) bindAmbientVar(name string, target ast.TypeAsserter) error {
	for i := len(c.ambientFrames) - 1; i >= 0; i-- {
		if !c.ambientFrames[i].fresh[name] {
			continue
		}
		if prev, exists := c.ambientFrames[i].subst[name]; exists {
			prev = c.resolveAmbientType(prev)
			return unifyBoundVar(name, prev, target, c.ambientFrames[i].subst)
		}
		for _, tv := range ast.CollectTypeVars(target) {
			if tv == name {
				return nil
			}
		}
		c.ambientFrames[i].subst[name] = target
		return nil
	}
	return fmt.Errorf("expected %s, got %s", name, ast.TypeName(target))
}

func (c *Checker) resolveAmbientType(t ast.TypeAsserter) ast.TypeAsserter {
	if t == nil || len(c.ambientFrames) == 0 {
		return t
	}
	merged := make(map[string]ast.TypeAsserter)
	for _, f := range c.ambientFrames {
		for k, v := range f.subst {
			merged[k] = v
		}
	}
	if len(merged) == 0 {
		return t
	}
	resolveSubstTransitive(merged)
	return ast.SubstituteType(t, merged)
}

func (c *Checker) hasUnboundAmbientFresh(t ast.TypeAsserter) bool {
	if t == nil || len(c.ambientFrames) == 0 {
		return false
	}
	resolved := c.resolveAmbientType(t)
	for _, name := range ast.CollectTypeVars(resolved) {
		if c.isAmbientFresh(name) {
			return true
		}
	}
	return false
}

func (c *Checker) unifyWithAmbient(expected, actual ast.TypeAsserter, env *TypeEnv) bool {
	if len(c.ambientFrames) == 0 {
		return false
	}
	err := c.unify(expected, actual, map[string]ast.TypeAsserter{}, map[string]bool{}, map[string]bool{}, env)
	return err == nil
}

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

// unify structurally matches pattern (containing freshVars introduced by
// InstantiateFnType) against actual, recording bindings in subst.
// Invariant: only variables in freshVars are assignable; rigid enclosing type
// variables must match identically. Empty container literals (`'()` / `[]`) mark
// their variable in emptyContainerVars so later concrete args can refine it.
// Called by checkGenericCall and recursive unification helpers.
func (c *Checker) unify(pattern, actual ast.TypeAsserter, subst map[string]ast.TypeAsserter, freshVars map[string]bool, emptyContainerVars map[string]bool, env *TypeEnv) error {
	if pattern == nil || actual == nil {
		return fmt.Errorf("expected %s, got %s", ast.TypeName(pattern), ast.TypeName(actual))
	}
	if ast.IsErrorType(pattern) || ast.IsErrorType(actual) {
		return nil
	}
	if len(c.ambientFrames) > 0 {
		pattern = c.resolveAmbientType(pattern)
		actual = c.resolveAmbientType(actual)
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
			if c.isAmbientFresh(tv.Name) {
				actSub := ast.SubstituteType(actual, subst)
				if !containsAnyFreshVar(actSub, freshVars) {
					return c.bindAmbientVar(tv.Name, actSub)
				}
			}
			// Rigid type variable: only matches the exact same rigid TypeVar.
			if actTV, ok := actual.(*ast.TypeVar); ok && actTV.Name == tv.Name {
				return nil
			}
			return fmt.Errorf("expected %s, got %s", tv.Name, ast.TypeName(actual))
		}
		if bound, exists := subst[tv.Name]; exists {
			bound = c.resolveAmbientType(ast.SubstituteType(bound, subst))
			if boundTV, ok := bound.(*ast.TypeVar); ok {
				if freshVars[boundTV.Name] {
					subst[boundTV.Name] = actual
					return nil
				}
				if c.isAmbientFresh(boundTV.Name) {
					actSub := ast.SubstituteType(actual, subst)
					if !containsAnyFreshVar(actSub, freshVars) {
						if err := c.bindAmbientVar(boundTV.Name, actSub); err != nil {
							return err
						}
						subst[tv.Name] = actSub
						return nil
					}
				}
			}
			if c.hasUnboundAmbientFresh(actual) || c.hasUnboundAmbientFresh(bound) {
				return c.unify(bound, actual, subst, freshVars, emptyContainerVars, env)
			}
			return unifyBoundVar(tv.Name, bound, actual, subst)
		}
		subst[tv.Name] = actual
		return nil
	}

	// If actual is an unbound ambient fresh var (and pattern is not a local fresh var),
	// unify by binding the ambient var to pattern.
	if actTV, ok := actual.(*ast.TypeVar); ok && c.isAmbientFresh(actTV.Name) {
		patSub := ast.SubstituteType(pattern, subst)
		if !containsAnyFreshVar(patSub, freshVars) {
			return c.bindAmbientVar(actTV.Name, patSub)
		}
	}

	// If neither pattern nor actual contains fresh type variables, delegate to constraint-aware assignability.
	if !containsAnyFreshVar(pattern, freshVars) && !containsAnyFreshVar(actual, freshVars) &&
		!c.hasUnboundAmbientFresh(pattern) && !c.hasUnboundAmbientFresh(actual) {
		if isAssignableInEnv(actual, pattern, env) {
			return nil
		}
		return fmt.Errorf("expected %s, got %s", ast.TypeName(pattern), ast.TypeName(actual))
	}

	// If actual is a Union containing fresh vars while pattern is not a Union, unify each variant.
	if actUnion, ok := actual.(*ast.Union); ok && actUnion != ast.ExpType {
		if _, patIsUnion := pattern.(*ast.Union); !patIsUnion && containsAnyFreshVar(actual, freshVars) {
			for _, av := range actUnion.Variants {
				if err := c.unify(pattern, av, subst, freshVars, emptyContainerVars, env); err != nil {
					return err
				}
			}
			return nil
		}
	}

	switch pat := pattern.(type) {
	case *ast.NominalType:
		actNT, ok := actual.(*ast.NominalType)
		if !ok || actNT.Def != pat.Def || len(actNT.TypeArgs) != len(pat.TypeArgs) {
			return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))
		}
		for i := range pat.TypeArgs {
			if err := c.unify(pat.TypeArgs[i], actNT.TypeArgs[i], subst, freshVars, emptyContainerVars, env); err != nil {
				return err
			}
		}
		return nil

	case *ast.EnumType:
		actET, ok := actual.(*ast.EnumType)
		if !ok || actET.Def != pat.Def || len(actET.TypeArgs) != len(pat.TypeArgs) {
			return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))
		}
		for i := range pat.TypeArgs {
			if pat.TypeArgs[i] == nil {
				if actET.TypeArgs[i] == nil {
					continue
				}
				return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))
			}
			if actET.TypeArgs[i] == nil {
				// Wildcard enum type arg (e.g. `None : (Maybe _)`) leaves type var unconstrained.
				markEmptyContainerVars(pat.TypeArgs[i], freshVars, emptyContainerVars)
				continue
			}
			if err := c.unify(pat.TypeArgs[i], actET.TypeArgs[i], subst, freshVars, emptyContainerVars, env); err != nil {
				return err
			}
		}
		return nil

	case *ast.ListType:
		actList, ok := actual.(*ast.ListType)
		if !ok {
			return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))
		}
		if pat.ElementType == nil {
			if actList.ElementType == nil {
				return nil
			}
			return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))
		}
		if actList.ElementType == nil {
			// Empty list () matches any (List a) without forcing a = Expr.
			markEmptyContainerVars(pat.ElementType, freshVars, emptyContainerVars)
			return nil
		}
		return c.unify(pat.ElementType, actList.ElementType, subst, freshVars, emptyContainerVars, env)

	case *ast.VecType:
		if actVec, ok := actual.(*ast.VecType); ok {
			if pat.ElementType == nil {
				if actVec.ElementType == nil {
					return nil
				}
				return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))
			}
			if actVec.ElementType == nil {
				markEmptyContainerVars(pat.ElementType, freshVars, emptyContainerVars)
				return nil
			}
			return c.unify(pat.ElementType, actVec.ElementType, subst, freshVars, emptyContainerVars, env)
		}
		if actLit, ok := actual.(*ast.VecLiteralType); ok {
			if pat.ElementType == nil {
				if len(actLit.ElementType) == 0 {
					return nil
				}
				return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))
			}
			if len(actLit.ElementType) == 0 {
				markEmptyContainerVars(pat.ElementType, freshVars, emptyContainerVars)
				return nil
			}
			return c.unify(pat.ElementType, ast.CombineTypes(actLit.ElementType...), subst, freshVars, emptyContainerVars, env)
		}
		if actUnion, ok := actual.(*ast.Union); ok && actUnion != ast.ExpType && len(actUnion.Variants) > 0 {
			if elemTypes, allVec, allEmpty := collectVecUnionElements(actUnion, make(map[*ast.Union]bool)); allVec {
				if pat.ElementType == nil {
					if allEmpty {
						return nil
					}
					return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))
				}
				if allEmpty || len(elemTypes) == 0 {
					markEmptyContainerVars(pat.ElementType, freshVars, emptyContainerVars)
					return nil
				}
				return c.unify(pat.ElementType, ast.CombineTypes(elemTypes...), subst, freshVars, emptyContainerVars, env)
			}
		}
		return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))

	case *ast.VecLiteralType:
		actLit, ok := actual.(*ast.VecLiteralType)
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
		actMap, ok := actual.(*ast.MapType)
		if !ok {
			return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))
		}
		if pat.KeyType != nil {
			if actMap.KeyType == nil {
				markEmptyContainerVars(pat.KeyType, freshVars, emptyContainerVars)
			} else if err := c.unify(pat.KeyType, actMap.KeyType, subst, freshVars, emptyContainerVars, env); err != nil {
				return err
			}
		}
		if pat.ValueType != nil {
			if actMap.ValueType == nil {
				markEmptyContainerVars(pat.ValueType, freshVars, emptyContainerVars)
			} else if err := c.unify(pat.ValueType, actMap.ValueType, subst, freshVars, emptyContainerVars, env); err != nil {
				return err
			}
		}
		return nil

	case *ast.ScopeType:
		actScope, ok := actual.(*ast.ScopeType)
		if !ok || pat.ErrorType == nil || actScope.ErrorType == nil {
			return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))
		}
		return c.unify(pat.ErrorType, actScope.ErrorType, subst, freshVars, emptyContainerVars, env)

	case *ast.TaskType:
		actTask, ok := actual.(*ast.TaskType)
		if !ok || pat.ElementType == nil || actTask.ElementType == nil {
			return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))
		}
		return c.unify(pat.ElementType, actTask.ElementType, subst, freshVars, emptyContainerVars, env)

	case *ast.ChanType:
		actChan, ok := actual.(*ast.ChanType)
		if !ok || pat.ElementType == nil || actChan.ElementType == nil {
			return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))
		}
		return c.unify(pat.ElementType, actChan.ElementType, subst, freshVars, emptyContainerVars, env)

	case *ast.SelectCaseType:
		actCase, ok := actual.(*ast.SelectCaseType)
		if !ok || pat.ResultType == nil || actCase.ResultType == nil {
			return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))
		}
		return c.unify(pat.ResultType, actCase.ResultType, subst, freshVars, emptyContainerVars, env)

	case *ast.AtomType:
		actAtom, ok := actual.(*ast.AtomType)
		if !ok || pat.ElementType == nil || actAtom.ElementType == nil {
			return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))
		}
		return c.unify(pat.ElementType, actAtom.ElementType, subst, freshVars, emptyContainerVars, env)

	case *ast.StructType:
		actStruct, ok := actual.(*ast.StructType)
		if !ok {
			return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))
		}
		if pat.Entries == nil {
			return nil
		}
		if actStruct.Entries == nil || len(actStruct.Entries) != len(pat.Entries) {
			return fmt.Errorf("expected %s, got %s", ast.TypeName(ast.SubstituteType(pattern, subst)), ast.TypeName(actual))
		}
		for fieldName, patField := range pat.Entries {
			actField, exists := actStruct.Entries[fieldName]
			if !exists {
				return fmt.Errorf("missing field %s for %s", fieldName, ast.TypeName(ast.SubstituteType(pattern, subst)))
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
		if isAssignableInEnv(actual, ast.SubstituteType(pattern, subst), env) {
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

	// Widen different-length VecLiteralTypes when one is empty `[]` or both share
	// the exact same uniform element type (e.g. `[1 2]` and `[1 2 3]` -> `(Vec Int)`).
	if widened, ok := widenCompatibleVecLiterals(bound, actual); ok {
		subst[varName] = widened
		return nil
	}

	// Merge compatible wildcard EnumTypes (e.g. `(Maybe _)` + `(Maybe Int)` -> `(Maybe Int)`,
	// `(Result Str _)` + `(Result _ Int)` -> `(Result Str Int)`) and FnTypes returning them.
	if bET, bOK := bound.(*ast.EnumType); bOK {
		if aET, aOK := actual.(*ast.EnumType); aOK && bET.Def == aET.Def {
			if merged, ok := ast.MergeEnumTypes(bET, aET); ok {
				subst[varName] = merged
				return nil
			}
		}
	}
	if bFn, bOK := bound.(*ast.FnType); bOK {
		if aFn, aOK := actual.(*ast.FnType); aOK {
			if merged, ok := ast.MergeFnTypes(bFn, aFn); ok {
				subst[varName] = merged
				return nil
			}
		}
	}

	// Strict nominal consistency: preserve nominal distinctions like MyInt vs Int.
	if ast.IsAssignableTo(actual, bound) {
		return nil
	}
	// Allow upgrading from a narrower variant into a wider supertype (e.g. Int -> (Union Nil Int) or (Err '()) -> (Err (List Int))).
	if ast.IsAssignableTo(bound, actual) {
		subst[varName] = actual
		return nil
	}
	return fmt.Errorf("expected %s, got %s", ast.TypeName(bound), ast.TypeName(actual))
}

func widenCompatibleVecLiterals(a, b ast.TypeAsserter) (ast.TypeAsserter, bool) {
	la, aOK := a.(*ast.VecLiteralType)
	lb, bOK := b.(*ast.VecLiteralType)
	if !aOK || !bOK || len(la.ElementType) == len(lb.ElementType) {
		return nil, false
	}
	if len(la.ElementType) == 0 {
		return &ast.VecType{Token: lb.Token, ElementType: ast.CombineTypes(lb.ElementType...)}, true
	}
	if len(lb.ElementType) == 0 {
		return &ast.VecType{Token: la.Token, ElementType: ast.CombineTypes(la.ElementType...)}, true
	}
	aElem := ast.CombineTypes(la.ElementType...)
	bElem := ast.CombineTypes(lb.ElementType...)
	if ast.IsAssignableTo(aElem, bElem) && ast.IsAssignableTo(bElem, aElem) {
		return &ast.VecType{Token: la.Token, ElementType: aElem}, true
	}
	return nil, false
}

func (c *Checker) unifyFnArg(patArg, actArg ast.TypeAsserter, subst map[string]ast.TypeAsserter, freshVars map[string]bool, emptyContainerVars map[string]bool, env *TypeEnv) error {
	patResolved := ast.SubstituteType(patArg, subst)
	actResolved := ast.SubstituteType(actArg, subst)
	// When neither parameter type contains unbound fresh variables, enforce contravariant
	// assignability (caller's patResolved flows into callee's actResolved) while keeping
	// diagnostic wording caller-oriented ("expected <pat>, got <act>").
	if !containsAnyFreshVar(patResolved, freshVars) && !containsAnyFreshVar(actResolved, freshVars) {
		if isAssignableInEnv(patResolved, actResolved, env) {
			return nil
		}
		return fmt.Errorf("expected %s, got %s", ast.TypeName(patResolved), ast.TypeName(actResolved))
	}
	return c.unify(actResolved, patResolved, subst, freshVars, emptyContainerVars, env)
}

func (c *Checker) unifyFnType(pat, act *ast.FnType, subst map[string]ast.TypeAsserter, freshVars map[string]bool, emptyContainerVars map[string]bool, env *TypeEnv) error {
	patMin, patVar := ast.FnArity(pat)
	actMin, actVar := ast.FnArity(act)

	// Function parameter types are contravariant: callers pass pat's arg types into act's parameters.
	if !patVar {
		if !actVar {
			if actMin != patMin {
				return fmt.Errorf("expected function with %d argument(s), got %d", patMin, actMin)
			}
			for i := 0; i < patMin; i++ {
				if err := c.unifyFnArg(pat.Args[i], act.Args[i], subst, freshVars, emptyContainerVars, env); err != nil {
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
				if err := c.unifyFnArg(pat.Args[i], actArg, subst, freshVars, emptyContainerVars, env); err != nil {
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
			if err := c.unifyFnArg(pat.Args[i], actArg, subst, freshVars, emptyContainerVars, env); err != nil {
				return err
			}
		}
		if err := c.unifyFnArg(patVarElem, actVarElem, subst, freshVars, emptyContainerVars, env); err != nil {
			return err
		}
	}

	// Return type is covariant.
	return c.unify(pat.ReturnType, act.ReturnType, subst, freshVars, emptyContainerVars, env)
}

type unifyUnionPair struct {
	pat *ast.Union
	act ast.TypeAsserter
}

func (c *Checker) unifyUnion(pat *ast.Union, actual ast.TypeAsserter, subst map[string]ast.TypeAsserter, freshVars map[string]bool, emptyContainerVars map[string]bool, env *TypeEnv) error {
	pair := unifyUnionPair{pat: pat, act: actual}
	if c.unifySeen != nil && c.unifySeen[pair] {
		return nil
	}
	if c.unifySeen == nil {
		c.unifySeen = make(map[unifyUnionPair]bool)
	}
	c.unifySeen[pair] = true
	defer delete(c.unifySeen, pair)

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
			if isAssignableInEnv(t, cv, env) {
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

// unifyProtocolMethodArg resolves a first-class protocol function (e.g. `Printable.show` in `xs.map Printable.show`)
// against an expected FnType whose argument types have been populated by Pass 1.
func (c *Checker) unifyProtocolMethodArg(expected ast.TypeAsserter, pm *ast.ProtocolFnType, subst map[string]ast.TypeAsserter, freshVars map[string]bool, env *TypeEnv) error {
	expFn, ok := expected.(*ast.FnType)
	if !ok {
		return fmt.Errorf("expected %s, got protocol function %s", ast.TypeName(expected), pm.Fn.Name)
	}

	pf := pm.Fn
	if pf.Protocol != nil {
		if kind := pf.Protocol.BuiltinKind(); kind != "" {
			if bp := env.BuiltinProtocol(kind); bp != nil {
				if clonedPF, ok := bp.Fns[pf.Name]; ok {
					pf = clonedPF
				}
			}
		} else if clonedProto := env.CloneProtocol(pf.Protocol); clonedProto != nil {
			if clonedPF, ok := clonedProto.Fns[pf.Name]; ok {
				pf = clonedPF
			}
		}
	}

	expMin, expVar := ast.FnArity(expFn)
	if expVar != pf.Spec.IsVariadic || expMin != pf.Spec.MinArity {
		return fmt.Errorf("protocol function %s arity does not match expected %s", pf.Name, ast.TypeName(expFn))
	}

	dispatchArgTypes := make([]ast.TypeAsserter, len(pf.Spec.DispatchIndices))
	for i, idx := range pf.Spec.DispatchIndices {
		dt := ast.SubstituteType(expFn.Args[idx], subst)
		if containsAnyFreshVar(dt, freshVars) {
			return fmt.Errorf("cannot infer type for protocol function %s from %s", pf.Name, ast.TypeName(expFn))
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

	if isBuiltinBinaryProtoFn(pf) && len(dispatchArgTypes) == 2 && needsCrossVariantEqCheck(dispatchArgTypes[0], dispatchArgTypes[1]) {
		sig, err := resolveCrossVariantEqSig(nil, pf, dispatchArgTypes, env)
		if err != nil {
			return err
		}
		return c.unifyFnType(expFn, sig, subst, freshVars, make(map[string]bool), env)
	}

	impl, err := pf.ResolveStatic(dispatchArgTypes)
	if err != nil {
		if isBuiltinBinaryProtoFn(pf) && len(dispatchArgTypes) == 2 {
			if sig, eqErr := resolveCrossVariantEqSig(nil, pf, dispatchArgTypes, env); eqErr == nil {
				return c.unifyFnType(expFn, sig, subst, freshVars, make(map[string]bool), env)
			}
		}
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
		emptyVars := make(map[string]bool)
		if err := c.unifyFnType(expFn, implInst, subst, merged, emptyVars, env); err != nil {
			return err
		}
		if len(implInst.Constraints) > 0 {
			resolveSubstTransitive(subst)
			if err := c.verifyConstraints(nil, pf.Name, implInst.Constraints, subst, merged, emptyVars, env); err != nil {
				return err
			}
		}
		return nil
	}
	return c.unifyFnType(expFn, impl.Sig, subst, freshVars, make(map[string]bool), env)
}

func collectVecUnionElements(u *ast.Union, seen map[*ast.Union]bool) (elems []ast.TypeAsserter, allVec bool, allEmpty bool) {
	if u == nil || u == ast.ExpType || len(u.Variants) == 0 || seen[u] {
		return nil, false, false
	}
	seen[u] = true
	defer delete(seen, u)
	allEmpty = true
	for _, variant := range u.Variants {
		switch v := variant.(type) {
		case *ast.VecType:
			if v.ElementType != nil {
				allEmpty = false
				elems = append(elems, v.ElementType)
			}
		case *ast.VecLiteralType:
			if len(v.ElementType) > 0 {
				allEmpty = false
				elems = append(elems, v.ElementType...)
			}
		case *ast.Union:
			subElems, subVec, subEmpty := collectVecUnionElements(v, seen)
			if !subVec {
				return nil, false, false
			}
			if !subEmpty {
				allEmpty = false
			}
			elems = append(elems, subElems...)
		default:
			return nil, false, false
		}
	}
	return elems, true, allEmpty
}
