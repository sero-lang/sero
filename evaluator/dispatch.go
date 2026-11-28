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

	argsToBind := evaledArgs
	if fnType, ok := fn.Type.(*ast.FnType); ok {
		argsToBind = coerceStructArgsIfNeeded(fnType, evaledArgs)
	}

	callEnv := ast.ExtendEnvironment(env)
	bindEvaluatedArgs(callEnv, normArgs, hasSpread, argsToBind)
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

	coerced := coerceStructArgsIfNeeded(fnType, evaledArgs)
	if !isVariadic {
		return b.EvalFn(&ast.List{Value: coerced, Type: ast.AListType})
	}

	packed := make([]ast.Node, minArity+1)
	copy(packed[:minArity], coerced[:minArity])
	packed[minArity] = &ast.List{Value: coerced[minArity:], Type: ast.AListType}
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

func coerceStructArgsIfNeeded(fnType *ast.FnType, args []ast.Node) []ast.Node {
	minArity, isVariadic := ast.FnArity(fnType)
	var varElem ast.TypeAsserter
	if isVariadic {
		varElem = fnType.Args[minArity].(*ast.VariadicType).ElementType
	}
	var out []ast.Node
	for i, arg := range args {
		expected := varElem
		if i < minArity {
			expected = fnType.Args[i]
		}
		if !ast.NeedsStructCoercion(expected) {
			continue
		}
		coerced, err := ast.CoerceStructArg(expected, arg)
		if err == nil && coerced != arg {
			if out == nil {
				out = make([]ast.Node, len(args))
				copy(out, args)
			}
			out[i] = coerced
		}
	}
	if out != nil {
		return out
	}
	return args
}
