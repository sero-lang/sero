package typechecker

import (
	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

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

	// Track deferred higher-order arguments (unannotated anonymous fn, ProtocolMethodType,
	// or generic FnType) so Pass 1 binds concrete data args (e.g. `(List Int)` in `map (fn [x] ...) xs`) first.
	var deferred []int
	for i, argType := range argTypes {
		if argType == nil {
			deferred = append(deferred, i)
			continue
		}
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

	// Pass 2: resolve deferred unannotated fn, ProtocolMethodType, and generic FnType arguments.
	for _, i := range deferred {
		resolveSubstTransitive(subst)
		expected := ast.SubstituteType(paramForArg(i), subst)
		argType := argTypes[i]

		if argType == nil {
			fnForm, ok := isAnonymousFnNode(argNodes[i])
			if !ok {
				return nil, typeErr(argToken(argNodes, i, callTok), "%s: argument %d: internal error: expected anonymous fn", fnName, i+1)
			}
			expFn := extractExpectedFnType(expected)
			if expFn == nil {
				return nil, typeErr(argToken(argNodes, i, callTok), "%s: argument %d: expected %s, got anonymous fn", fnName, i+1, ast.TypeName(expected))
			}
			inferredFn, err := c.checkFn(fnForm, ast.Car(fnForm), ast.Cdr(fnForm), expFn, freshVars, env)
			if err != nil {
				return nil, err
			}
			if err := c.unify(expected, inferredFn, subst, freshVars, emptyContainerVars, env); err != nil {
				return nil, typeErr(argToken(argNodes, i, callTok), "%s: argument %d: %v", fnName, i+1, err)
			}
			continue
		}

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
				if err := c.verifyConstraints(callTok, fnName, argInst.Constraints, subst, mergedFresh, emptyContainerVars, env); err != nil {
					return nil, err
				}
			}
		}
	}

	// Resolve remaining chained substitutions (e.g. $a#2 -> $b#1 -> Int).
	resolveSubstTransitive(subst)

	// Pass 3: verify all `where` constraints and propagate multi-param output type vars.
	if len(inst.Constraints) > 0 {
		if err := c.verifyConstraints(callTok, fnName, inst.Constraints, subst, freshVars, emptyContainerVars, env); err != nil {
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
