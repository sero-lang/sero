package evaluator

import (
	"context"
	"fmt"
	"sync/atomic"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

type atomCell struct {
	val ast.Node
}

// atomHandle backs `(Atom a)` with a lock-free atomic.Pointer holding immutable
// ast.Node snapshots. Deref and Reset are O(1) lock-free; Swap uses an
// optimistic compare-and-swap loop (Clojure swap! semantics) that invokes its
// update function outside any lock and retries on concurrent updates.
type atomHandle struct {
	ptr atomic.Pointer[atomCell]
}

func newAtomHandle(initial ast.Node) *atomHandle {
	h := &atomHandle{}
	h.ptr.Store(&atomCell{val: initial})
	return h
}

func (a *atomHandle) Deref() ast.Node {
	return a.ptr.Load().val
}

func (a *atomHandle) Reset(val ast.Node) {
	a.ptr.Store(&atomCell{val: val})
}

func (a *atomHandle) Swap(ctx context.Context, fn ast.Node, tok *tokens.Token, env *ast.Environment) (ast.Node, error) {
	tc := TaskCtxFromContext(ctx)
	activeCtx := activeCtxFrom(ctx)
	for {
		if activeCtx.Err() != nil {
			return nil, ErrTaskCancelled
		}
		cur := a.ptr.Load()
		nextVal, err := applyCallable(fn, []ast.Node{cur.val}, tok, env, tc)
		if err != nil {
			return nil, err
		}
		next := &atomCell{val: nextVal}
		if a.ptr.CompareAndSwap(cur, next) {
			return nextVal, nil
		}
	}
}

func builtinAtomHandlers() *ast.BuiltinAtomHandlers {
	return &ast.BuiltinAtomHandlers{
		Deref: atomDerefBuiltin,
		Reset: atomResetBuiltin,
		Swap:  atomSwapBuiltin,
	}
}

func atomMakeBuiltin(_ context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("atom: expected 1 argument, got %d", len(args))
	}
	return &ast.AtomValue{
		Token:  args[0].GetToken(),
		Handle: newAtomHandle(args[0]),
	}, nil
}

func atomDerefBuiltin(_ context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("Atom.deref: expected 1 argument, got %d", len(args))
	}
	av, ok := args[0].(*ast.AtomValue)
	if !ok {
		return nil, fmt.Errorf("Atom.deref: expected Atom, got %s", ast.DescribeValueType(args[0]))
	}
	ah, ok := av.Handle.(*atomHandle)
	if !ok || ah == nil {
		return nil, fmt.Errorf("Atom.deref: invalid atom handle")
	}
	return ah.Deref(), nil
}

func atomResetBuiltin(_ context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("Atom.reset: expected 2 arguments, got %d", len(args))
	}
	av, ok := args[0].(*ast.AtomValue)
	if !ok {
		return nil, fmt.Errorf("Atom.reset: expected Atom, got %s", ast.DescribeValueType(args[0]))
	}
	ah, ok := av.Handle.(*atomHandle)
	if !ok || ah == nil {
		return nil, fmt.Errorf("Atom.reset: invalid atom handle")
	}
	ah.Reset(args[1])
	return ast.NilValue(), nil
}

func atomSwapBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("Atom.swap: expected 2 arguments, got %d", len(args))
	}
	av, ok := args[0].(*ast.AtomValue)
	if !ok {
		return nil, fmt.Errorf("Atom.swap: expected Atom, got %s", ast.DescribeValueType(args[0]))
	}
	ah, ok := av.Handle.(*atomHandle)
	if !ok || ah == nil {
		return nil, fmt.Errorf("Atom.swap: invalid atom handle")
	}
	return ah.Swap(ctx, args[1], args[1].GetToken(), env)
}
