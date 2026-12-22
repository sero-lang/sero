package evaluator

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/typechecker"
)

// ErrTaskCancelled is returned internally when a running task is cooperatively
// cancelled (sibling failure, scope timeout, or explicit scope cancellation).
// It unwinds cleanly through evalRuntime without being wrapped in *EvalError
// and is intercepted by shielded cleanup (`with_finally`) and `with_scope`.
var ErrTaskCancelled = errors.New("task cancelled")

// TaskCtx carries per-task cancellation and shielded-cleanup state down the
// dynamic Go call stack of a running task goroutine.
//
// TaskCtx implements context.Context so it can be passed directly into
// BuiltInCtxFn hooks; inside evaluator/, TaskCtxFromContext extracts it in O(1).
type TaskCtx struct {
	ctx       context.Context
	cancel    context.CancelFunc
	stopAfter func() bool
	cancelled atomic.Bool
	shield    atomic.Int32
}

// NewTaskCtx derives a cancellable TaskCtx from parent (defaulting to context.Background).
// Cancelling parent automatically flips the child's fast-path cancelled flag.
func NewTaskCtx(parent context.Context) *TaskCtx {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	return initTaskCtx(ctx, cancel)
}

// NewTaskCtxWithTimeout derives a TaskCtx that automatically cancels after d.
func NewTaskCtxWithTimeout(parent context.Context, d time.Duration) *TaskCtx {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, d)
	return initTaskCtx(ctx, cancel)
}

func initTaskCtx(ctx context.Context, cancel context.CancelFunc) *TaskCtx {
	tc := &TaskCtx{
		ctx:    ctx,
		cancel: cancel,
	}
	if ctx.Err() != nil {
		tc.cancelled.Store(true)
	} else {
		tc.stopAfter = context.AfterFunc(ctx, func() {
			tc.cancelled.Store(true)
		})
	}
	return tc
}

// Cancel marks this task context as cancelled and cancels its underlying context
// (propagating to all derived child contexts and blocking Go operations).
func (tc *TaskCtx) Cancel() {
	if tc == nil {
		return
	}
	tc.cancelled.Store(true)
	if tc.cancel != nil {
		tc.cancel()
	}
}

// Release frees context resources (timers / AfterFunc links) when the owner exits.
func (tc *TaskCtx) Release() {
	if tc == nil {
		return
	}
	if tc.stopAfter != nil {
		tc.stopAfter()
	}
	if tc.cancel != nil {
		tc.cancel()
	}
}

// IsCancelled reports whether cooperative cancellation should currently trigger.
// Always returns false when nil or while shielded inside a cleanup thunk.
func (tc *TaskCtx) IsCancelled() bool {
	if tc == nil || tc.shield.Load() > 0 {
		return false
	}
	return tc.cancelled.Load()
}

// IsShielded reports whether cancellation is currently masked for cleanup.
func (tc *TaskCtx) IsShielded() bool {
	return tc != nil && tc.shield.Load() > 0
}

// EnterShield masks cancellation while executing a cleanup thunk (`with_finally`).
// Supports nesting; pair every call with ExitShield.
func (tc *TaskCtx) EnterShield() {
	if tc != nil {
		tc.shield.Add(1)
	}
}

// ExitShield unmasks one level of shielded cleanup.
func (tc *TaskCtx) ExitShield() {
	if tc != nil {
		tc.shield.Add(-1)
	}
}

// ActiveContext returns a context suitable for blocking I/O and subprocesses:
// returns context.Background() while shielded so cleanup operations finish,
// otherwise returns the underlying cancellable context.
func (tc *TaskCtx) ActiveContext() context.Context {
	if tc == nil || tc.shield.Load() > 0 {
		return context.Background()
	}
	return tc.ctx
}

// Deadline implements context.Context.
func (tc *TaskCtx) Deadline() (time.Time, bool) {
	if tc == nil || tc.ctx == nil {
		return time.Time{}, false
	}
	return tc.ctx.Deadline()
}

// Done implements context.Context.
func (tc *TaskCtx) Done() <-chan struct{} {
	if tc == nil || tc.ctx == nil {
		return nil
	}
	return tc.ctx.Done()
}

// Err implements context.Context.
func (tc *TaskCtx) Err() error {
	if tc == nil || tc.ctx == nil {
		return nil
	}
	return tc.ctx.Err()
}

// Value implements context.Context.
func (tc *TaskCtx) Value(key any) any {
	if tc == nil || tc.ctx == nil {
		return nil
	}
	return tc.ctx.Value(key)
}

// TaskCtxFromContext extracts *TaskCtx from ctx when ctx is a *TaskCtx.
func TaskCtxFromContext(ctx context.Context) *TaskCtx {
	if ctx == nil {
		return nil
	}
	tc, _ := ctx.(*TaskCtx)
	return tc
}

func taskCtxOrBackground(tc *TaskCtx) context.Context {
	if tc == nil {
		return context.Background()
	}
	return tc
}

// EvalWithTaskCtx runs the full 3-phase pipeline (MacroExpand, typechecker.Check,
// evalRuntime) executing Phase 3 under tc on Phase 2's lowered AST.
func EvalWithTaskCtx(node ast.Node, env *ast.Environment, module *ast.Module, tc *TaskCtx) (ast.Node, error) {
	caller := DefaultModuleContext()
	if module != nil {
		caller = ModuleContextForModule(module)
	}
	return evalWithModuleCtx(node, env, module, tc, caller)
}

func evalWithModuleCtx(node ast.Node, env *ast.Environment, module *ast.Module, tc *TaskCtx, caller ModuleContext) (ast.Node, error) {
	expanded, err := MacroExpandWithContext(node, env, module, caller)
	if err != nil {
		return nil, err
	}
	typeEnv := typechecker.FromEnv(env)
	checker := typechecker.New(MakeModuleLoader(caller))
	if module != nil {
		checker.CurrentPackageID = module.PackageID
		checker.CurrentModuleKey = module.ModuleKey
	} else {
		checker.CurrentPackageID = caller.CurrentPkg
	}
	lowered, _, err := checker.Check(expanded, typeEnv)
	if err != nil {
		return nil, err
	}
	return evalRuntime(lowered, env, module, tc, false)
}

// EvalExpandedWithTaskCtx evaluates an already-expanded, type-checked, lowered AST node under tc.
func EvalExpandedWithTaskCtx(node ast.Node, env *ast.Environment, module *ast.Module, tc *TaskCtx) (ast.Node, error) {
	return evalRuntime(node, env, module, tc, false)
}

// ApplyWithTaskCtx invokes fn with unevaluated params under tc.
func ApplyWithTaskCtx(fn ast.Node, params *ast.List, env *ast.Environment, module *ast.Module, tc *TaskCtx) (ast.Node, error) {
	var args []ast.Node
	if params != nil {
		args = params.Value
	}
	return applyForm(fn, args, env, module, false, tc, false)
}
