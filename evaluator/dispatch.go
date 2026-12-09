package evaluator

import (
	"fmt"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

// applyFn executes a statically checked *ast.Fn with already-evaluated arguments.
// No per-call AssertType validation is performed (Phase 2 already verified types);
// only O(1) anonymous-struct zero-value filling is applied where required.
func applyFn(fn *ast.Fn, evaledArgs []ast.Node, callTok *tokens.Token, env *ast.Environment) (ast.Node, error) {
	if len(fn.ParamPats) == 0 && len(fn.NormArgs) == 0 && !fn.HasSpread {
		if vec, ok := fn.Args.(*ast.Vector); ok && len(vec.Value) > 0 {
			fnType, _ := fn.Type.(*ast.FnType)
			pats, normArgs, hasSpread, err := ast.ParseParamPatterns(vec, fnType)
			if err != nil {
				return nil, &EvalError{Token: callTok, ErrorMsg: err.Error()}
			}
			fn.ParamPats = pats
			fn.NormArgs = normArgs
			fn.HasSpread = hasSpread
		}
	}

	paramCount := len(fn.ParamPats)
	if paramCount == 0 {
		paramCount = len(fn.NormArgs)
	}
	hasSpread := fn.HasSpread

	minArgs := paramCount
	if hasSpread {
		minArgs--
	}
	if hasSpread {
		if len(evaledArgs) < minArgs {
			return nil, &EvalError{
				Token:    callTok,
				ErrorMsg: fmt.Sprintf("%s: expected at least %d arguments, got %d", fn.Name, minArgs, len(evaledArgs)),
			}
		}
	} else if len(evaledArgs) != minArgs {
		return nil, &EvalError{
			Token:    callTok,
			ErrorMsg: fmt.Sprintf("%s: expected %d arguments, got %d", fn.Name, minArgs, len(evaledArgs)),
		}
	}

	parentEnv := fn.Env
	if parentEnv == nil {
		parentEnv = env
	}
	callEnv := ast.ExtendEnvironment(parentEnv)
	if len(fn.NormArgs) > 0 || paramCount == 0 {
		bindEvaluatedArgs(callEnv, fn.NormArgs, hasSpread, evaledArgs)
	} else {
		if err := bindEvaluatedParamPatterns(callEnv, fn.ParamPats, hasSpread, evaledArgs); err != nil {
			return nil, err
		}
	}
	return evalRuntime(fn.Body, callEnv, nil)
}

// applyBuiltIn executes a *ast.BuiltIn with already-evaluated arguments.
func applyBuiltIn(b *ast.BuiltIn, evaledArgs []ast.Node, callTok *tokens.Token, env *ast.Environment) (ast.Node, error) {
	fnType, ok := b.Type.(*ast.FnType)
	if !ok {
		if b.EnvEvalFn != nil {
			res, err := b.EnvEvalFn(evaledArgs, env)
			if err != nil {
				if _, isEval := err.(*EvalError); isEval {
					return nil, err
				}
				return nil, &EvalError{Token: callTok, ErrorMsg: err.Error()}
			}
			return res, nil
		}
		return b.EvalFn(&ast.List{Value: evaledArgs, Type: ast.AListType})
	}

	minArity, isVariadic := ast.FnArity(fnType)
	if isVariadic {
		if len(evaledArgs) < minArity {
			return nil, &EvalError{
				Token:    callTok,
				ErrorMsg: fmt.Sprintf("%s: expected at least %d arguments, got %d", b.Token.Literal, minArity, len(evaledArgs)),
			}
		}
	} else if len(evaledArgs) != minArity {
		return nil, &EvalError{
			Token:    callTok,
			ErrorMsg: fmt.Sprintf("%s: expected %d arguments, got %d", b.Token.Literal, minArity, len(evaledArgs)),
		}
	}

	if b.EnvEvalFn != nil {
		res, err := b.EnvEvalFn(evaledArgs, env)
		if err != nil {
			if _, isEval := err.(*EvalError); isEval {
				return nil, err
			}
			return nil, &EvalError{Token: callTok, ErrorMsg: err.Error()}
		}
		return res, nil
	}

	if !isVariadic {
		return b.EvalFn(&ast.List{Value: evaledArgs, Type: ast.AListType})
	}

	packed := make([]ast.Node, minArity+1)
	copy(packed[:minArity], evaledArgs[:minArity])
	packed[minArity] = &ast.List{Value: evaledArgs[minArity:], Type: ast.AListType}
	return b.EvalFn(&ast.List{Value: packed, Type: ast.AListType})
}

// applyProtocolFn dispatches a *ast.ProtocolFn in O(1) on exact runtime type tags
// (or deterministic strict-nominal Option P1 fallback) and invokes the matched impl.
func applyProtocolFn(pf *ast.ProtocolFn, evaledArgs []ast.Node, callTok *tokens.Token, env *ast.Environment) (ast.Node, error) {
	impl, err := pf.Dispatch(evaledArgs)
	if err != nil {
		if pf.Protocol != nil && pf.Protocol.IsBuiltinEq && len(evaledArgs) == 2 {
			// Cross-module fallback: if a generic helper defined in another module calls `=` on
			// a caller-defined nominal or enum value, check its own attached Eq ProtocolFn.
			var hostProtoMethods map[string][]*ast.ProtocolFn
			switch v := evaledArgs[0].(type) {
			case *ast.NominalValue:
				if v.Def != nil {
					hostProtoMethods = v.Def.ProtocolMethods
				}
			case *ast.EnumValue:
				if v.Def != nil {
					hostProtoMethods = v.Def.ProtocolMethods
				}
			}
			for _, altPF := range hostProtoMethods[pf.Name] {
				if altPF != nil && altPF != pf && altPF.Protocol != nil && altPF.Protocol.IsBuiltinEq {
					if altImpl, altErr := altPF.Dispatch(evaledArgs); altErr == nil {
						return invokeProtocolImpl(altPF, altImpl, evaledArgs, callTok, env)
					}
				}
			}
			// Built-in Eq on untagged Unions / Expr / macros: two values of different runtime
			// variants are never equal. Same-type values without an Eq impl still error.
			if pf.Spec.CrossVariantFalse && !runtimeSameDispatchKind(evaledArgs[0], evaledArgs[1]) {
				return boolNode(false), nil
			}
		}
		return nil, &EvalError{Token: callTok, ErrorMsg: err.Error()}
	}
	return invokeProtocolImpl(pf, impl, evaledArgs, callTok, env)
}

func invokeProtocolImpl(pf *ast.ProtocolFn, impl *ast.ProtocolImpl, evaledArgs []ast.Node, callTok *tokens.Token, env *ast.Environment) (ast.Node, error) {
	if impl.NativeFn != nil {
		res, err := impl.NativeFn(pf, evaledArgs, env)
		if err != nil {
			if _, isEval := err.(*EvalError); isEval {
				return nil, err
			}
			return nil, &EvalError{Token: callTok, ErrorMsg: err.Error()}
		}
		return res, nil
	}
	return applyFn(impl.Fn, evaledArgs, callTok, env)
}

// applyCallable invokes any first-class callable runtime value with already-evaluated arguments.
func applyCallable(callee ast.Node, evaledArgs []ast.Node, callTok *tokens.Token, env *ast.Environment) (ast.Node, error) {
	switch c := callee.(type) {
	case *ast.Fn:
		return applyFn(c, evaledArgs, callTok, env)
	case *ast.BuiltIn:
		return applyBuiltIn(c, evaledArgs, callTok, env)
	case *ast.ProtocolFn:
		return applyProtocolFn(c, evaledArgs, callTok, env)
	case *ast.BoundMethod:
		return applyBoundMethod(c, evaledArgs, callTok, env)
	case *ast.EnumConstructor:
		if len(evaledArgs) != len(c.Variant.Payloads) {
			return nil, &EvalError{
				Token:    callTok,
				ErrorMsg: fmt.Sprintf("%s.%s: expected %d argument(s), got %d", c.Def.Name.Value, c.Variant.Name, len(c.Variant.Payloads), len(evaledArgs)),
			}
		}
		return &ast.EnumValue{
			Token:   callTok,
			Def:     c.Def,
			Variant: c.Variant.Name,
			Args:    evaledArgs,
		}, nil
	case *ast.NominalDef:
		if len(evaledArgs) != 1 {
			return nil, &EvalError{
				Token:    callTok,
				ErrorMsg: fmt.Sprintf("%s: expected 1 argument, got %d", c.Name.Value, len(evaledArgs)),
			}
		}
		nv, err := c.ConstructInferred(evaledArgs[0], callTok)
		if err != nil {
			return nil, &EvalError{Token: callTok, ErrorMsg: err.Error()}
		}
		return nv, nil
	default:
		return nil, &EvalError{
			Token:    callTok,
			ErrorMsg: fmt.Sprintf("%s is not callable", callee.String()),
		}
	}
}

func bindEvaluatedArgs(callEnv *ast.Environment, normArgs []string, hasSpread bool, evaledArgs []ast.Node) {
	if !hasSpread {
		for i, name := range normArgs {
			callEnv.Set(name, evaledArgs[i])
		}
		return
	}
	fixed := len(normArgs) - 1
	for i := 0; i < fixed; i++ {
		callEnv.Set(normArgs[i], evaledArgs[i])
	}
	restSlice := make([]ast.Node, len(evaledArgs)-fixed)
	copy(restSlice, evaledArgs[fixed:])
	callEnv.Set(normArgs[fixed], &ast.List{
		Token: tokens.Token{Type: tokens.LPAREN, Literal: tokens.LPAREN},
		Value: restSlice,
		Type:  ast.AListType,
	})
}

func bindEvaluatedParamPatterns(callEnv *ast.Environment, pats []ast.Node, hasSpread bool, evaledArgs []ast.Node) error {
	if !hasSpread {
		for i, pat := range pats {
			if err := bindIrrefutablePattern(pat, evaledArgs[i], callEnv, nil); err != nil {
				return err
			}
		}
		return nil
	}
	fixed := len(pats) - 1
	for i := 0; i < fixed; i++ {
		if err := bindIrrefutablePattern(pats[i], evaledArgs[i], callEnv, nil); err != nil {
			return err
		}
	}
	restSlice := make([]ast.Node, len(evaledArgs)-fixed)
	copy(restSlice, evaledArgs[fixed:])
	restList := &ast.List{
		Token: tokens.Token{Type: tokens.LPAREN, Literal: tokens.LPAREN},
		Value: restSlice,
		Type:  ast.AListType,
	}
	return bindIrrefutablePattern(pats[fixed], restList, callEnv, nil)
}
