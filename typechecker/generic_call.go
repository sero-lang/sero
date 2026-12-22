package typechecker

import (
	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

// checkGenericCall performs two-pass call-site unification, constraint checking,
// and return-type instantiation for a generic FnType.
func (c *Checker) checkGenericCall(callTok *tokens.Token, fnName string, fnType *ast.FnType, argNodes []ast.Node, argTypes []ast.TypeAsserter, env *TypeEnv) (ast.TypeAsserter, error) {
	return c.checkGenericCallWithExpected(callTok, fnName, fnType, argNodes, argTypes, nil, env)
}

func (c *Checker) checkGenericCallWithExpected(callTok *tokens.Token, fnName string, fnType *ast.FnType, argNodes []ast.Node, argTypes []ast.TypeAsserter, expectedRet ast.TypeAsserter, env *TypeEnv) (ast.TypeAsserter, error) {
	retType, _, err := c.checkGenericCallWithExpectedDicts(callTok, fnName, fnType, argNodes, argTypes, expectedRet, env)
	return retType, err
}

func (c *Checker) checkGenericCallWithExpectedDicts(callTok *tokens.Token, fnName string, fnType *ast.FnType, argNodes []ast.Node, argTypes []ast.TypeAsserter, expectedRet ast.TypeAsserter, env *TypeEnv) (ast.TypeAsserter, []ast.Node, error) {
	minArity, isVariadic := ast.FnArity(fnType)
	if isVariadic {
		if len(argTypes) < minArity {
			return nil, nil, typeErr(callTok, "%s: expected at least %d arguments, got %d", fnName, minArity, len(argTypes))
		}
	} else {
		if len(argTypes) != minArity {
			return nil, nil, typeErr(callTok, "%s: expected %d arguments, got %d", fnName, minArity, len(argTypes))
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

	// Track deferred higher-order arguments (unannotated anonymous fn, ProtocolFnType,
	// or generic FnType) so Pass 1 binds concrete data args (e.g. `(List Int)` in `map (fn [x] ...) xs`) first.
	var deferred []int
	for i, argType := range argTypes {
		if argType == nil {
			deferred = append(deferred, i)
			continue
		}
		if _, isPM := argType.(*ast.ProtocolFnType); isPM {
			deferred = append(deferred, i)
			continue
		}
		if argFn, isFn := argType.(*ast.FnType); isFn && argFn.IsGeneric() {
			deferred = append(deferred, i)
			continue
		}
		expected := paramForArg(i)
		if err := c.unify(expected, argType, subst, freshVars, emptyContainerVars, env); err != nil {
			return nil, nil, typeErr(argToken(argNodes, i, callTok), "%s: argument %d: %v", fnName, i+1, err)
		}
	}

	// Pass 1.5: if an enclosing expected return type is known and inst.ReturnType still
	// contains unbound fresh vars (e.g. `chan 100` expecting `(Chan Job)` or `with_scope`
	// inside an annotated `defn`), tentatively unify against expectedRet to fill ONLY the
	// still-unbound fresh vars without overriding Pass 1 bindings or altering mismatch errors.
	if expectedRet != nil {
		resolveSubstTransitive(subst)
		curRet := ast.SubstituteType(inst.ReturnType, subst)
		if containsAnyFreshVar(curRet, freshVars) {
			trialSubst := copySubst(subst)
			trialEmpty := make(map[string]bool, len(emptyContainerVars))
			for k, v := range emptyContainerVars {
				trialEmpty[k] = v
			}
			if err := c.unify(curRet, expectedRet, trialSubst, freshVars, trialEmpty, env); err == nil {
				resolveSubstTransitive(trialSubst)
				for k, v := range trialSubst {
					if _, already := subst[k]; !already && freshVars[k] {
						subst[k] = v
					}
				}
			}
		}
	}

	// Pass 2: resolve deferred unannotated fn, ProtocolFnType, and generic FnType arguments.
	for _, i := range deferred {
		resolveSubstTransitive(subst)
		expected := ast.SubstituteType(paramForArg(i), subst)
		argType := argTypes[i]

		if argType == nil {
			fnForm, ok := isAnonymousFnNode(argNodes[i])
			if !ok {
				return nil, nil, typeErr(argToken(argNodes, i, callTok), "%s: argument %d: internal error: expected anonymous fn", fnName, i+1)
			}
			expFn := extractExpectedFnType(expected)
			if expFn == nil {
				return nil, nil, typeErr(argToken(argNodes, i, callTok), "%s: argument %d: expected %s, got anonymous fn", fnName, i+1, ast.TypeName(expected))
			}
			pushedAmbient := false
			if hasWrappedFreshFnParam(expFn, freshVars) {
				c.pushAmbientUnify(freshVars, subst)
				pushedAmbient = true
			}
			loweredFn, inferredFn, err := c.checkFn(fnForm, ast.Car(fnForm), ast.Cdr(fnForm), expFn, freshVars, env)
			if pushedAmbient {
				c.popAmbientUnify()
			}
			if err != nil {
				return nil, nil, err
			}
			argNodes[i] = loweredFn
			resolveSubstTransitive(subst)
			if err := c.unify(paramForArg(i), inferredFn, subst, freshVars, emptyContainerVars, env); err != nil {
				return nil, nil, typeErr(argToken(argNodes, i, callTok), "%s: argument %d: %v", fnName, i+1, err)
			}
			continue
		}

		switch at := argType.(type) {
		case *ast.ProtocolFnType:
			if err := c.unifyProtocolMethodArg(expected, at, subst, freshVars, env); err != nil {
				return nil, nil, typeErr(argToken(argNodes, i, callTok), "%s: argument %d: %v", fnName, i+1, err)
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
				return nil, nil, typeErr(argToken(argNodes, i, callTok), "%s: argument %d: %v", fnName, i+1, err)
			}
			// Verify any constraints carried by the passed generic function argument.
			if len(argInst.Constraints) > 0 {
				if err := c.verifyConstraints(callTok, fnName, argInst.Constraints, subst, mergedFresh, emptyContainerVars, env); err != nil {
					return nil, nil, err
				}
				resolveSubstTransitive(subst)
				argDicts, err := synthesizeDictArgsForConstraints(argToken(argNodes, i, callTok), argInst.Constraints, subst, env)
				if err != nil {
					return nil, nil, err
				}
				if len(argDicts) > 0 {
					argNodes[i] = &ast.BoundArgsExpr{
						Token:      argToken(argNodes, i, callTok),
						Callee:     argNodes[i],
						PrefixArgs: argDicts,
						Type:       ast.SubstituteType(argInst, subst),
					}
				}
			}
		}
	}

	// Resolve remaining chained substitutions (e.g. $a#2 -> $b#1 -> Int).
	resolveSubstTransitive(subst)

	// Pass 3: verify all `where` constraints and propagate multi-param output type vars.
	var dictArgs []ast.Node
	if len(inst.Constraints) > 0 {
		if err := c.verifyConstraints(callTok, fnName, inst.Constraints, subst, freshVars, emptyContainerVars, env); err != nil {
			return nil, nil, err
		}
		resolveSubstTransitive(subst)
		var dErr error
		dictArgs, dErr = synthesizeDictArgsForConstraints(callTok, inst.Constraints, subst, env)
		if dErr != nil {
			return nil, nil, dErr
		}
	}

	// Instantiate return type.
	retType := ast.SubstituteType(inst.ReturnType, subst)

	// Handle any remaining unbound fresh vars (e.g. `car '()`, `cdr '()`, `(append)`).
	if containsAnyFreshVar(retType, freshVars) {
		retType = resolveUnboundEmptyReturn(retType, freshVars, emptyContainerVars, isVariadic && len(argTypes) == minArity)
		if containsAnyFreshVar(retType, freshVars) {
			return nil, nil, typeErr(callTok, "%s: cannot infer return type %s from arguments", fnName, ast.TypeName(retType))
		}
	}

	return retType, dictArgs, nil
}

// hasWrappedFreshFnParam reports whether any parameter of expFn is a structured
// (non-bare-TypeVar) parameterized type containing an unbound fresh var from freshVars
// (such as `(Scope $e#1)` in `with_scope (fn [s] ...)`).
func hasWrappedFreshFnParam(expFn *ast.FnType, freshVars map[string]bool) bool {
	if expFn == nil || len(freshVars) == 0 {
		return false
	}
	for _, arg := range expFn.Args {
		if _, isBareTV := arg.(*ast.TypeVar); isBareTV {
			continue
		}
		if containsAnyFreshVar(arg, freshVars) {
			return true
		}
	}
	return false
}
