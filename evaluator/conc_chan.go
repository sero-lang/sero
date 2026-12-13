package evaluator

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

// chanHandle backs `(Chan a)` without ever calling Go's close() on data.
// Closing is signaled exclusively by closing closedCh once under mu, so
// concurrent sends, receives, closes, and reflect.Select never panic.
type chanHandle struct {
	data     chan ast.Node
	closedCh chan struct{}
	mu       sync.Mutex
	closed   bool
}

func newChanHandle(capacity int) *chanHandle {
	return &chanHandle{
		data:     make(chan ast.Node, capacity),
		closedCh: make(chan struct{}),
	}
}

func newChanValue(ct *ast.ChanType, capacity int, tok *tokens.Token) (*ast.ChanValue, error) {
	if capacity < 0 {
		return nil, &EvalError{Token: tok, ErrorMsg: fmt.Sprintf("chan: capacity must be >= 0, got %d", capacity)}
	}
	return &ast.ChanValue{
		Token:  tok,
		Type:   ct,
		Handle: newChanHandle(capacity),
	}, nil
}

func (c *chanHandle) IsClosed() bool {
	select {
	case <-c.closedCh:
		return true
	default:
		return false
	}
}

func (c *chanHandle) Close() {
	c.mu.Lock()
	if !c.closed {
		c.closed = true
		close(c.closedCh)
	}
	c.mu.Unlock()
}

func (c *chanHandle) Send(ctx context.Context, val ast.Node) (ast.Node, error) {
	// Fast check: never send into an already-closed channel even if buffered space exists.
	if c.IsClosed() {
		return ast.ErrorValue(ast.ChannelClosedValue()), nil
	}
	if ctx.Err() != nil {
		return nil, ErrTaskCancelled
	}
	select {
	case <-c.closedCh:
		return ast.ErrorValue(ast.ChannelClosedValue()), nil
	case <-ctx.Done():
		return nil, ErrTaskCancelled
	case c.data <- val:
		return ast.OkValue(ast.NilValue()), nil
	}
}

func (c *chanHandle) Recv(ctx context.Context) (ast.Node, error) {
	if ctx.Err() != nil {
		return nil, ErrTaskCancelled
	}
	// Drain buffered elements before reporting channel closure.
	select {
	case v := <-c.data:
		return ast.SomeValue(v), nil
	default:
	}
	select {
	case v := <-c.data:
		return ast.SomeValue(v), nil
	case <-c.closedCh:
		select {
		case v := <-c.data:
			return ast.SomeValue(v), nil
		default:
			return ast.NoneValue(), nil
		}
	case <-ctx.Done():
		return nil, ErrTaskCancelled
	}
}

func builtinChanHandlers() *ast.BuiltinChanHandlers {
	return &ast.BuiltinChanHandlers{
		Send:  chanSendBuiltin,
		Recv:  chanRecvBuiltin,
		Close: chanCloseBuiltin,
	}
}

func activeCtxFrom(ctx context.Context) context.Context {
	if tc := TaskCtxFromContext(ctx); tc != nil {
		return tc.ActiveContext()
	}
	if ctx != nil {
		return ctx
	}
	return context.Background()
}

func chanMakeBuiltin(_ context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("chan: expected 1 argument, got %d", len(args))
	}
	capNode, ok := args[0].(*ast.Number)
	if !ok {
		return nil, fmt.Errorf("chan: capacity must be Int, got %s", ast.DescribeValueType(args[0]))
	}
	return newChanValue(nil, int(capNode.Value), args[0].GetToken())
}

func chanSendBuiltin(ctx context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("Chan.send: expected 2 arguments, got %d", len(args))
	}
	cv, ok := args[0].(*ast.ChanValue)
	if !ok {
		return nil, fmt.Errorf("Chan.send: expected Chan, got %s", ast.DescribeValueType(args[0]))
	}
	ch, ok := cv.Handle.(*chanHandle)
	if !ok || ch == nil {
		return nil, fmt.Errorf("Chan.send: invalid channel handle")
	}
	return ch.Send(activeCtxFrom(ctx), args[1])
}

func chanRecvBuiltin(ctx context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("Chan.recv: expected 1 argument, got %d", len(args))
	}
	cv, ok := args[0].(*ast.ChanValue)
	if !ok {
		return nil, fmt.Errorf("Chan.recv: expected Chan, got %s", ast.DescribeValueType(args[0]))
	}
	ch, ok := cv.Handle.(*chanHandle)
	if !ok || ch == nil {
		return nil, fmt.Errorf("Chan.recv: invalid channel handle")
	}
	return ch.Recv(activeCtxFrom(ctx))
}

func chanCloseBuiltin(_ context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("Chan.close: expected 1 argument, got %d", len(args))
	}
	cv, ok := args[0].(*ast.ChanValue)
	if !ok {
		return nil, fmt.Errorf("Chan.close: expected Chan, got %s", ast.DescribeValueType(args[0]))
	}
	ch, ok := cv.Handle.(*chanHandle)
	if !ok || ch == nil {
		return nil, fmt.Errorf("Chan.close: invalid channel handle")
	}
	ch.Close()
	return ast.NilValue(), nil
}

func sleepBuiltin(ctx context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("sleep: expected 1 argument, got %d", len(args))
	}
	msNode, ok := args[0].(*ast.Number)
	if !ok {
		return nil, fmt.Errorf("sleep: duration must be Int, got %s", ast.DescribeValueType(args[0]))
	}
	if msNode.Value < 0 {
		return nil, fmt.Errorf("sleep: duration must be >= 0, got %d", msNode.Value)
	}
	activeCtx := activeCtxFrom(ctx)
	if activeCtx.Err() != nil {
		return nil, ErrTaskCancelled
	}
	if msNode.Value == 0 {
		return ast.NilValue(), nil
	}
	timer := time.NewTimer(time.Duration(msNode.Value) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-timer.C:
		return ast.NilValue(), nil
	case <-activeCtx.Done():
		return nil, ErrTaskCancelled
	}
}
