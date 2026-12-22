package evaluator

import (
	"errors"
	"fmt"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

// tailCall is an internal sentinel ast.Node returned in tail position to unwind
// back to applyFn's trampoline loop, giving O(1) stack depth for tail recursion
// and mutual tail recursion. Only created when tail == true; never escapes applyFn.
type tailCall struct {
	fn      *ast.Fn
	args    []ast.Node
	callTok *tokens.Token
	callEnv *ast.Environment
}

func (t *tailCall) TokenLiteral() string      { return "tailCall" }
func (t *tailCall) String() string            { return "<tailCall>" }
func (t *tailCall) GetToken() *tokens.Token   { return t.callTok }
func (t *tailCall) SetType(ast.TypeAsserter)  {}
func (t *tailCall) GetType() ast.TypeAsserter { return nil }

func callFnOrBounce(fn *ast.Fn, evaledArgs []ast.Node, callTok *tokens.Token, env *ast.Environment, tc *TaskCtx, tail bool) (ast.Node, error) {
	if tail {
		return &tailCall{
			fn:      fn,
			args:    evaledArgs,
			callTok: callTok,
			callEnv: env,
		}, nil
	}
	return applyFn(fn, evaledArgs, callTok, env, tc)
}

// applyFn executes a statically checked *ast.Fn with already-evaluated arguments
// inside a trampoline loop for proper tail-call optimization and cooperative
// cancellation checks. No per-call AssertType validation is performed (Phase 2
// already verified types).
func applyFn(fn *ast.Fn, evaledArgs []ast.Node, callTok *tokens.Token, env *ast.Environment, tc *TaskCtx) (ast.Node, error) {
	for {
		if tc != nil && tc.IsCancelled() {
			return nil, ErrTaskCancelled
		}
		paramPats, normArgs, hasSpread, err := fn.ResolveParams()
		if err != nil {
			return nil, &EvalError{Token: callTok, ErrorMsg: err.Error()}
		}

		paramCount := len(paramPats)
		if paramCount == 0 {
			paramCount = len(normArgs)
		}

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
		var callEnv *ast.Environment
		if paramCount == 0 && fn.BodyImmutableEnv {
			// Zero parameters and no frame-mutating forms in body: reuse parentEnv directly.
			callEnv = parentEnv
		} else {
			callEnv = ast.ExtendEnvironmentWithCap(parentEnv, paramCount)
			if len(normArgs) > 0 || paramCount == 0 {
				bindEvaluatedArgs(callEnv, normArgs, hasSpread, evaledArgs)
			} else {
				if err := bindEvaluatedParamPatterns(callEnv, paramPats, hasSpread, evaledArgs); err != nil {
					return nil, err
				}
			}
			if fn.BodyImmutableEnv {
				callEnv.FreezeUnshared()
			}
		}

		res, err := evalRuntime(fn.Body, callEnv, nil, tc, true)
		if err != nil {
			return nil, err
		}
		bounce, isTail := res.(*tailCall)
		if !isTail {
			return res, nil
		}
		fn = bounce.fn
		evaledArgs = bounce.args
		callTok = bounce.callTok
		env = bounce.callEnv
	}
}

func wrapRuntimeErr(err error, callTok *tokens.Token) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrTaskCancelled) {
		return err
	}
	if _, isEval := err.(*EvalError); isEval {
		return err
	}
	return &EvalError{Token: callTok, ErrorMsg: err.Error()}
}

// applyBuiltIn executes a *ast.BuiltIn with already-evaluated arguments.
func applyBuiltIn(b *ast.BuiltIn, evaledArgs []ast.Node, callTok *tokens.Token, env *ast.Environment, tc *TaskCtx) (ast.Node, error) {
	if tc != nil && tc.IsCancelled() {
		return nil, ErrTaskCancelled
	}
	fnType, ok := b.Type.(*ast.FnType)
	if !ok {
		if b.CtxEvalFn != nil {
			res, err := b.CtxEvalFn(taskCtxOrBackground(tc), evaledArgs, env)
			return res, wrapRuntimeErr(err, callTok)
		}
		if b.EnvEvalFn != nil {
			res, err := b.EnvEvalFn(evaledArgs, env)
			return res, wrapRuntimeErr(err, callTok)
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

	if b.CtxEvalFn != nil {
		res, err := b.CtxEvalFn(taskCtxOrBackground(tc), evaledArgs, env)
		return res, wrapRuntimeErr(err, callTok)
	}
	if b.EnvEvalFn != nil {
		res, err := b.EnvEvalFn(evaledArgs, env)
		return res, wrapRuntimeErr(err, callTok)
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
func applyProtocolFn(pf *ast.ProtocolFn, evaledArgs []ast.Node, callTok *tokens.Token, env *ast.Environment, tc *TaskCtx, tail bool) (ast.Node, error) {
	if tc != nil && tc.IsCancelled() {
		return nil, ErrTaskCancelled
	}
	impl, err := pf.Dispatch(evaledArgs)
	if err != nil {
		if pf.Protocol != nil && len(evaledArgs) >= 1 {
			// Cross-module fallback: if a generic helper defined in another module calls a
			// protocol method on a caller-defined nominal or enum value, check its own
			// attached ProtocolFn for the same canonical protocol identity.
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
				if altPF != nil && altPF != pf && altPF.Protocol != nil && altPF.Protocol.SameIdentity(pf.Protocol) {
					if altImpl, altErr := altPF.Dispatch(evaledArgs); altErr == nil {
						return invokeProtocolImpl(altPF, altImpl, evaledArgs, callTok, env, tc, tail)
					}
				}
			}
			if pf.Protocol.IsBuiltin() {
				// Built-in Eq on untagged Unions / Expr / macros: two values of different runtime
				// variants are never equal. Same-type values without an Eq impl still error.
				if pf.Spec.CrossVariantFalse && len(evaledArgs) == 2 && !runtimeSameDispatchKind(evaledArgs[0], evaledArgs[1]) {
					return boolNode(false), nil
				}
				// Built-in Ord on untagged Unions: order values of different runtime variants
				// deterministically by their canonical runtime dispatch tag.
				if pf.Protocol.IsBuiltinOrd && len(evaledArgs) == 2 && !runtimeSameDispatchKind(evaledArgs[0], evaledArgs[1]) {
					if res, ok := crossVariantOrdResult(pf.Name, evaledArgs[0], evaledArgs[1]); ok {
						return res, nil
					}
				}
			}
		}
		return nil, &EvalError{Token: callTok, ErrorMsg: err.Error()}
	}
	return invokeProtocolImpl(pf, impl, evaledArgs, callTok, env, tc, tail)
}

func invokeProtocolImpl(pf *ast.ProtocolFn, impl *ast.ProtocolImpl, evaledArgs []ast.Node, callTok *tokens.Token, env *ast.Environment, tc *TaskCtx, tail bool) (ast.Node, error) {
	if impl.NativeFn != nil {
		res, err := impl.NativeFn(pf, evaledArgs, env)
		return res, wrapRuntimeErr(err, callTok)
	}
	return callFnOrBounce(impl.Fn, evaledArgs, callTok, env, tc, tail)
}

// applyCallable invokes any first-class callable runtime value with already-evaluated arguments.
func applyCallable(callee ast.Node, evaledArgs []ast.Node, callTok *tokens.Token, env *ast.Environment, tc *TaskCtx) (ast.Node, error) {
	switch c := callee.(type) {
	case *ast.Fn:
		return applyFn(c, evaledArgs, callTok, env, tc)
	case *ast.BuiltIn:
		return applyBuiltIn(c, evaledArgs, callTok, env, tc)
	case *ast.ProtocolFn:
		return applyProtocolFn(c, evaledArgs, callTok, env, tc, false)
	case *ast.PartialFn:
		return applyPartialFn(c, evaledArgs, callTok, env, tc, false)
	case *ast.BoundArgsFn:
		return applyBoundArgsFn(c, evaledArgs, callTok, env, tc, false)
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
			callEnv.SetUnshared(name, evaledArgs[i])
		}
		return
	}
	fixed := len(normArgs) - 1
	for i := 0; i < fixed; i++ {
		callEnv.SetUnshared(normArgs[i], evaledArgs[i])
	}
	restSlice := make([]ast.Node, len(evaledArgs)-fixed)
	copy(restSlice, evaledArgs[fixed:])
	callEnv.SetUnshared(normArgs[fixed], &ast.List{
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
