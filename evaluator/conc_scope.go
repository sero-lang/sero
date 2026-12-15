package evaluator

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/sero-lang/sero/ast"
)

type scopeHandle struct {
	bodyTC     *TaskCtx
	childrenTC *TaskCtx

	mu       sync.Mutex
	active   int
	draining bool
	closed   bool
	allDone  chan struct{}
	firstErr *ast.EnumValue // first Result Error(e) recorded by body or child
	evalErr  error          // first non-cancellation runtime error
}

// exitSignalErr wraps core/os.ExitSignal across a child task boundary so the
// enclosing scope cancels and drains sibling tasks before re-panicking it.
type exitSignalErr struct {
	sig ExitSignal
}

func (e exitSignalErr) Error() string {
	return e.sig.Error()
}

func (s *scopeHandle) recordFailure(errVal *ast.EnumValue) {
	s.mu.Lock()
	if s.firstErr == nil {
		s.firstErr = errVal
	}
	s.mu.Unlock()
	s.bodyTC.Cancel()
}

func (s *scopeHandle) recordEvalErr(err error) {
	s.mu.Lock()
	if s.evalErr == nil {
		s.evalErr = err
	}
	s.mu.Unlock()
	s.bodyTC.Cancel()
}

func (s *scopeHandle) hasFailure() bool {
	s.mu.Lock()
	has := s.firstErr != nil || s.evalErr != nil
	s.mu.Unlock()
	return has
}

func (s *scopeHandle) waitAndClose() {
	s.mu.Lock()
	s.draining = true
	if s.active == 0 {
		s.closed = true
		s.mu.Unlock()
		return
	}
	done := s.allDone
	s.mu.Unlock()

	<-done

	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
}

type taskHandle struct {
	scope     *scopeHandle
	done      chan struct{}
	val       ast.Node
	failed    bool
	cancelled bool
	evalErr   error
}

func builtinScopeHandlers() *ast.BuiltinScopeHandlers {
	return &ast.BuiltinScopeHandlers{
		Spawn:  scopeSpawnBuiltin,
		Cancel: scopeCancelBuiltin,
	}
}

func builtinTaskHandlers() *ast.BuiltinTaskHandlers {
	return &ast.BuiltinTaskHandlers{
		Await: taskAwaitBuiltin,
	}
}

func withScopeBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("with_scope: expected 1 argument, got %d", len(args))
	}
	return runScope(ctx, false, 0, args[0], env)
}

func withScopeTimeoutBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("with_scope_timeout: expected 2 arguments, got %d", len(args))
	}
	msNode, ok := args[0].(*ast.Number)
	if !ok {
		return nil, fmt.Errorf("with_scope_timeout: timeout_ms must be Int, got %s", ast.DescribeValueType(args[0]))
	}
	if msNode.Value < 0 {
		return nil, fmt.Errorf("with_scope_timeout: timeout_ms must be >= 0, got %d", msNode.Value)
	}
	return runScope(ctx, true, msNode.Value, args[1], env)
}

func runScope(ctx context.Context, hasTimeout bool, timeoutMs int64, cb ast.Node, env *ast.Environment) (ast.Node, error) {
	parentTC := TaskCtxFromContext(ctx)
	if parentTC != nil && parentTC.IsCancelled() {
		return nil, ErrTaskCancelled
	}

	parentActiveCtx := context.Background()
	if parentTC != nil {
		parentActiveCtx = parentTC.ActiveContext()
	} else if ctx != nil {
		parentActiveCtx = ctx
	}

	var timeoutCtx context.Context
	var timeoutCancel context.CancelFunc
	var bodyTC *TaskCtx
	if hasTimeout {
		timeoutCtx, timeoutCancel = context.WithTimeout(parentActiveCtx, time.Duration(timeoutMs)*time.Millisecond)
		defer timeoutCancel()
		bodyTC = NewTaskCtx(timeoutCtx)
	} else {
		bodyTC = NewTaskCtx(parentActiveCtx)
	}
	defer bodyTC.Release()

	childrenTC := NewTaskCtx(bodyTC)
	defer childrenTC.Release()

	sh := &scopeHandle{
		bodyTC:     bodyTC,
		childrenTC: childrenTC,
		allDone:    make(chan struct{}),
	}
	scopeVal := &ast.ScopeValue{
		Token:  cb.GetToken(),
		Handle: sh,
	}

	// Structured concurrency guarantee on panic: if the scope body panics (e.g.
	// non-exhaustive match or os/exit), cancel and drain all spawned children
	// before letting the panic propagate.
	bodyPanicked := true
	defer func() {
		if bodyPanicked {
			bodyTC.Cancel()
			sh.waitAndClose()
		}
	}()

	bodyRes, bodyErr := applyCallable(cb, []ast.Node{scopeVal}, cb.GetToken(), env, bodyTC)
	bodyPanicked = false
	if bodyErr != nil {
		if !errors.Is(bodyErr, ErrTaskCancelled) {
			sh.recordEvalErr(bodyErr)
		} else {
			bodyTC.Cancel()
		}
	} else if ev, ok := bodyRes.(*ast.EnumValue); ok && ev.Def == ast.ResultDef {
		if ev.Variant == "Error" && len(ev.Args) == 1 {
			sh.recordFailure(ev)
		} else if ev.Variant != "Ok" || len(ev.Args) != 1 {
			sh.recordEvalErr(&EvalError{Token: cb.GetToken(), ErrorMsg: "with_scope: malformed Result value"})
		}
	} else {
		sh.recordEvalErr(&EvalError{
			Token:    cb.GetToken(),
			ErrorMsg: fmt.Sprintf("with_scope: body must return Result, got %s", ast.DescribeValueType(bodyRes)),
		})
	}

	// Structured concurrency guarantee: always wait for every spawned child (and its
	// shielded `ensure` cleanup) to finish before returning from with_scope.
	sh.waitAndClose()

	sh.mu.Lock()
	firstErr := sh.firstErr
	evalErr := sh.evalErr
	sh.mu.Unlock()

	if evalErr != nil {
		var esErr exitSignalErr
		if errors.As(evalErr, &esErr) {
			panic(esErr.sig)
		}
	}

	if parentActiveCtx.Err() != nil {
		return nil, ErrTaskCancelled
	}

	if evalErr != nil {
		return nil, evalErr
	}
	if firstErr != nil {
		if hasTimeout {
			return ast.ErrorValue(ast.FailedValue(firstErr.Args[0])), nil
		}
		return firstErr, nil
	}
	if hasTimeout && errors.Is(timeoutCtx.Err(), context.DeadlineExceeded) {
		return ast.ErrorValue(ast.TimedOutValue()), nil
	}
	if bodyErr != nil {
		return nil, bodyErr
	}
	return bodyRes, nil
}

func scopeSpawnBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("Scope.spawn: expected 2 arguments, got %d", len(args))
	}
	tc := TaskCtxFromContext(ctx)
	if tc != nil && tc.IsCancelled() {
		return nil, ErrTaskCancelled
	}
	sv, ok := args[0].(*ast.ScopeValue)
	if !ok {
		return nil, fmt.Errorf("Scope.spawn: expected Scope, got %s", ast.DescribeValueType(args[0]))
	}
	sh, ok := sv.Handle.(*scopeHandle)
	if !ok || sh == nil {
		return nil, fmt.Errorf("Scope.spawn: invalid scope handle")
	}

	sh.mu.Lock()
	if sh.closed {
		sh.mu.Unlock()
		return nil, &EvalError{Token: args[0].GetToken(), ErrorMsg: "Scope.spawn: cannot spawn onto a closed scope"}
	}
	sh.active++
	sh.mu.Unlock()

	thunk := args[1]
	thunkTok := thunk.GetToken()
	th := &taskHandle{
		scope: sh,
		done:  make(chan struct{}),
	}

	go func() {
		childTC := NewTaskCtx(sh.childrenTC)
		defer func() {
			if r := recover(); r != nil {
				if es, isExit := r.(ExitSignal); isExit {
					err := exitSignalErr{sig: es}
					th.evalErr = err
					sh.recordEvalErr(err)
				} else {
					err := &EvalError{
						Token:    thunkTok,
						ErrorMsg: fmt.Sprintf("task panicked: %v", r),
					}
					th.evalErr = err
					sh.recordEvalErr(err)
				}
			}
			childTC.Release()
			close(th.done)
			sh.mu.Lock()
			sh.active--
			if sh.active == 0 && sh.draining {
				close(sh.allDone)
			}
			sh.mu.Unlock()
		}()

		res, err := applyCallable(thunk, nil, thunkTok, env, childTC)
		if err != nil {
			if errors.Is(err, ErrTaskCancelled) {
				th.cancelled = true
				return
			}
			th.evalErr = err
			sh.recordEvalErr(err)
			return
		}
		if ev, isEV := res.(*ast.EnumValue); isEV && ev.Def == ast.ResultDef {
			if ev.Variant == "Ok" && len(ev.Args) == 1 {
				th.val = ev.Args[0]
				return
			}
			if ev.Variant == "Error" && len(ev.Args) == 1 {
				th.failed = true
				sh.recordFailure(ev)
				return
			}
		}
		evalErr := &EvalError{
			Token:    thunkTok,
			ErrorMsg: fmt.Sprintf("Scope.spawn: task must return Result, got %s", ast.DescribeValueType(res)),
		}
		th.evalErr = evalErr
		sh.recordEvalErr(evalErr)
	}()

	return &ast.TaskValue{
		Token:  thunkTok,
		Handle: th,
	}, nil
}

func scopeCancelBuiltin(_ context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("Scope.cancel: expected 1 argument, got %d", len(args))
	}
	sv, ok := args[0].(*ast.ScopeValue)
	if !ok {
		return nil, fmt.Errorf("Scope.cancel: expected Scope, got %s", ast.DescribeValueType(args[0]))
	}
	sh, ok := sv.Handle.(*scopeHandle)
	if !ok || sh == nil {
		return nil, fmt.Errorf("Scope.cancel: invalid scope handle")
	}
	// Cancel only spawned children so the scope body can finish and return Ok val.
	sh.childrenTC.Cancel()
	return ast.NilValue(), nil
}

func taskAwaitBuiltin(ctx context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("Task.await: expected 1 argument, got %d", len(args))
	}
	tc := TaskCtxFromContext(ctx)
	if tc != nil && tc.IsCancelled() {
		return nil, ErrTaskCancelled
	}
	tv, ok := args[0].(*ast.TaskValue)
	if !ok {
		return nil, fmt.Errorf("Task.await: expected Task, got %s", ast.DescribeValueType(args[0]))
	}
	th, ok := tv.Handle.(*taskHandle)
	if !ok || th == nil {
		return nil, fmt.Errorf("Task.await: invalid task handle")
	}

	callerCtx := context.Background()
	if tc != nil {
		callerCtx = tc.ActiveContext()
	} else if ctx != nil {
		callerCtx = ctx
	}

	select {
	case <-th.done:
	case <-callerCtx.Done():
		return nil, ErrTaskCancelled
	}

	if th.evalErr != nil {
		if tc != nil && tc.IsCancelled() {
			return nil, ErrTaskCancelled
		}
		return nil, th.evalErr
	}
	if th.failed {
		return nil, ErrTaskCancelled
	}
	if th.cancelled {
		if tc != nil && tc.IsCancelled() {
			return nil, ErrTaskCancelled
		}
		if th.scope != nil && th.scope.hasFailure() {
			return nil, ErrTaskCancelled
		}
		return nil, &EvalError{Token: args[0].GetToken(), ErrorMsg: "Task.await: awaited task was cancelled"}
	}
	return th.val, nil
}

func withFinallyBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("with_finally: expected 2 arguments, got %d", len(args))
	}
	tc := TaskCtxFromContext(ctx)
	var cleanErr error
	runCleanup := func() {
		if tc != nil {
			tc.EnterShield()
			defer tc.ExitShield()
		}
		_, cleanErr = applyCallable(args[0], nil, args[0].GetToken(), env, tc)
	}

	bodyPanicked := true
	defer func() {
		if bodyPanicked {
			runCleanup()
		}
	}()

	res, bodyErr := applyCallable(args[1], nil, args[1].GetToken(), env, tc)
	bodyPanicked = false
	runCleanup()

	if bodyErr != nil {
		return nil, bodyErr
	}
	if cleanErr != nil {
		return nil, cleanErr
	}
	return res, nil
}
