package evaluator

import (
	"context"
	"fmt"
	"reflect"
	"time"

	"github.com/sero-lang/sero/ast"
)

type selectBranchKind int

const (
	selectBranchRecv selectBranchKind = iota
	selectBranchSend
	selectBranchAfter
)

type selectBranch struct {
	kind selectBranchKind
	ch   *chanHandle
	val  ast.Node
	ms   int64
	cb   ast.Node
}

type selectActionKind int

const (
	selectActionCancel selectActionKind = iota
	selectActionRecvData
	selectActionRecvClosed
	selectActionSendOK
	selectActionSendClosed
	selectActionAfter
)

type selectAction struct {
	kind   selectActionKind
	branch *selectBranch
}

func onRecvBuiltin(_ context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("on_recv: expected 2 arguments, got %d", len(args))
	}
	cv, ok := args[0].(*ast.ChanValue)
	if !ok {
		return nil, fmt.Errorf("on_recv: expected Chan, got %s", ast.DescribeValueType(args[0]))
	}
	ch, ok := cv.Handle.(*chanHandle)
	if !ok || ch == nil {
		return nil, fmt.Errorf("on_recv: invalid channel handle")
	}
	return &ast.SelectCaseValue{
		Token: args[0].GetToken(),
		Handle: &selectBranch{
			kind: selectBranchRecv,
			ch:   ch,
			cb:   args[1],
		},
	}, nil
}

func onSendBuiltin(_ context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 3 {
		return nil, fmt.Errorf("on_send: expected 3 arguments, got %d", len(args))
	}
	cv, ok := args[0].(*ast.ChanValue)
	if !ok {
		return nil, fmt.Errorf("on_send: expected Chan, got %s", ast.DescribeValueType(args[0]))
	}
	ch, ok := cv.Handle.(*chanHandle)
	if !ok || ch == nil {
		return nil, fmt.Errorf("on_send: invalid channel handle")
	}
	return &ast.SelectCaseValue{
		Token: args[0].GetToken(),
		Handle: &selectBranch{
			kind: selectBranchSend,
			ch:   ch,
			val:  args[1],
			cb:   args[2],
		},
	}, nil
}

func onAfterBuiltin(_ context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("on_after: expected 2 arguments, got %d", len(args))
	}
	msNode, ok := args[0].(*ast.Number)
	if !ok {
		return nil, fmt.Errorf("on_after: duration must be Int, got %s", ast.DescribeValueType(args[0]))
	}
	if msNode.Value < 0 {
		return nil, fmt.Errorf("on_after: duration must be >= 0, got %d", msNode.Value)
	}
	return &ast.SelectCaseValue{
		Token: args[0].GetToken(),
		Handle: &selectBranch{
			kind: selectBranchAfter,
			ms:   msNode.Value,
			cb:   args[1],
		},
	}, nil
}

func selectRunBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	if len(args) < 1 {
		return nil, fmt.Errorf("select_run: expected at least 1 SelectCase")
	}
	tc := TaskCtxFromContext(ctx)
	activeCtx := activeCtxFrom(ctx)
	if activeCtx.Err() != nil {
		return nil, ErrTaskCancelled
	}

	branches := make([]*selectBranch, len(args))
	for i, arg := range args {
		sc, ok := arg.(*ast.SelectCaseValue)
		if !ok {
			return nil, fmt.Errorf("select_run: argument %d: expected SelectCase, got %s", i+1, ast.DescribeValueType(arg))
		}
		br, ok := sc.Handle.(*selectBranch)
		if !ok || br == nil {
			return nil, fmt.Errorf("select_run: argument %d: invalid select case handle", i+1)
		}
		branches[i] = br
	}

	var rCases []reflect.SelectCase
	var actions []selectAction
	var timers []*time.Timer

	stopTimers := func() {
		for _, t := range timers {
			t.Stop()
		}
		timers = nil
	}
	defer stopTimers()

	if doneCh := activeCtx.Done(); doneCh != nil {
		rCases = append(rCases, reflect.SelectCase{
			Dir:  reflect.SelectRecv,
			Chan: reflect.ValueOf(doneCh),
		})
		actions = append(actions, selectAction{kind: selectActionCancel})
	}

	for _, br := range branches {
		switch br.kind {
		case selectBranchRecv:
			rCases = append(rCases, reflect.SelectCase{
				Dir:  reflect.SelectRecv,
				Chan: reflect.ValueOf(br.ch.data),
			})
			actions = append(actions, selectAction{kind: selectActionRecvData, branch: br})

			rCases = append(rCases, reflect.SelectCase{
				Dir:  reflect.SelectRecv,
				Chan: reflect.ValueOf(br.ch.closedCh),
			})
			actions = append(actions, selectAction{kind: selectActionRecvClosed, branch: br})

		case selectBranchSend:
			if !br.ch.IsClosed() {
				rCases = append(rCases, reflect.SelectCase{
					Dir:  reflect.SelectSend,
					Chan: reflect.ValueOf(br.ch.data),
					Send: reflect.ValueOf(br.val),
				})
				actions = append(actions, selectAction{kind: selectActionSendOK, branch: br})
			}
			rCases = append(rCases, reflect.SelectCase{
				Dir:  reflect.SelectRecv,
				Chan: reflect.ValueOf(br.ch.closedCh),
			})
			actions = append(actions, selectAction{kind: selectActionSendClosed, branch: br})

		case selectBranchAfter:
			timer := time.NewTimer(time.Duration(br.ms) * time.Millisecond)
			timers = append(timers, timer)
			rCases = append(rCases, reflect.SelectCase{
				Dir:  reflect.SelectRecv,
				Chan: reflect.ValueOf(timer.C),
			})
			actions = append(actions, selectAction{kind: selectActionAfter, branch: br})
		}
	}

	chosen, recvVal, _ := reflect.Select(rCases)
	stopTimers()

	act := actions[chosen]
	switch act.kind {
	case selectActionCancel:
		return nil, ErrTaskCancelled
	case selectActionRecvData:
		val, _ := recvVal.Interface().(ast.Node)
		return applyCallable(act.branch.cb, []ast.Node{ast.SomeValue(val)}, act.branch.cb.GetToken(), env, tc)
	case selectActionRecvClosed:
		// Drain any buffered item that arrived before close before delivering None.
		select {
		case v := <-act.branch.ch.data:
			return applyCallable(act.branch.cb, []ast.Node{ast.SomeValue(v)}, act.branch.cb.GetToken(), env, tc)
		default:
			return applyCallable(act.branch.cb, []ast.Node{ast.NoneValue()}, act.branch.cb.GetToken(), env, tc)
		}
	case selectActionSendOK:
		return applyCallable(act.branch.cb, []ast.Node{ast.OkValue(ast.NilValue())}, act.branch.cb.GetToken(), env, tc)
	case selectActionSendClosed:
		return applyCallable(act.branch.cb, []ast.Node{ast.ErrorValue(ast.ChannelClosedValue())}, act.branch.cb.GetToken(), env, tc)
	case selectActionAfter:
		return applyCallable(act.branch.cb, nil, act.branch.cb.GetToken(), env, tc)
	default:
		return nil, fmt.Errorf("select_run: unexpected select outcome")
	}
}
