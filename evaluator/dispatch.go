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
	normArgs := fn.NormArgs
	hasSpread := fn.HasSpread
	if len(normArgs) == 0 && !hasSpread {
		if vec, ok := fn.Args.(*ast.Vector); ok && len(vec.Value) > 0 {
			var err error
			fnType, _ := fn.Type.(*ast.FnType)
			normArgs, hasSpread, err = ast.ParseDefnParams(vec, fnType)
			if err != nil {
				return nil, &EvalError{Token: callTok, ErrorMsg: err.Error()}
			}
			fn.NormArgs = normArgs
			fn.HasSpread = hasSpread
		}
	}

	minArgs := len(normArgs)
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
	bindEvaluatedArgs(callEnv, normArgs, hasSpread, evaledArgs)
	return evalRuntime(fn.Body, callEnv, nil)
}

// applyBuiltIn executes a *ast.BuiltIn with already-evaluated arguments.
func applyBuiltIn(b *ast.BuiltIn, evaledArgs []ast.Node, callTok *tokens.Token) (ast.Node, error) {
	fnType, ok := b.Type.(*ast.FnType)
	if !ok {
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

	if !isVariadic {
		return b.EvalFn(&ast.List{Value: evaledArgs, Type: ast.AListType})
	}

	packed := make([]ast.Node, minArity+1)
	copy(packed[:minArity], evaledArgs[:minArity])
	packed[minArity] = &ast.List{Value: evaledArgs[minArity:], Type: ast.AListType}
	return b.EvalFn(&ast.List{Value: packed, Type: ast.AListType})
}

// applyProtocolFn dispatches a *ast.ProtocolFn in O(1) on exact runtime type tags
// (or deterministic strict-nominal Option P1 fallback) and invokes the matched *ast.Fn.
func applyProtocolFn(pf *ast.ProtocolFn, evaledArgs []ast.Node, callTok *tokens.Token, env *ast.Environment) (ast.Node, error) {
	impl, err := pf.Dispatch(evaledArgs)
	if err != nil {
		return nil, &EvalError{Token: callTok, ErrorMsg: err.Error()}
	}
	return applyFn(impl.Fn, evaledArgs, callTok, env)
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
