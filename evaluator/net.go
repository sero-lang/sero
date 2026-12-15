package evaluator

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

type deadlineSetter interface {
	SetDeadline(time.Time) error
}

type netListenerHandle struct {
	mu        sync.Mutex
	ln        net.Listener
	deadliner deadlineSetter
	closed    bool
}

func newNetListenerHandle(ln net.Listener, dl deadlineSetter) *netListenerHandle {
	if dl == nil {
		if d, ok := ln.(deadlineSetter); ok {
			dl = d
		}
	}
	return &netListenerHandle{ln: ln, deadliner: dl}
}

func (h *netListenerHandle) Addr() string {
	if h.ln == nil {
		return ""
	}
	return h.ln.Addr().String()
}

func (h *netListenerHandle) Close() error {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil
	}
	h.closed = true
	ln := h.ln
	h.mu.Unlock()
	if ln == nil {
		return nil
	}
	return ln.Close()
}

func (h *netListenerHandle) Accept(ctx context.Context) (net.Conn, error) {
	activeCtx := activeCtxFrom(ctx)
	if activeCtx.Err() != nil {
		return nil, ErrTaskCancelled
	}
	h.mu.Lock()
	if h.closed || h.ln == nil {
		h.mu.Unlock()
		return nil, net.ErrClosed
	}
	ln := h.ln
	dl := h.deadliner
	h.mu.Unlock()

	var stop func() bool
	if dl != nil && activeCtx.Done() != nil {
		stop = context.AfterFunc(activeCtx, func() {
			_ = dl.SetDeadline(time.Unix(1, 0))
		})
	}
	conn, err := ln.Accept()
	if stop != nil {
		if !stop() {
			// Cancellation fired; clear deadline for any future caller if listener stays open.
			if dl != nil {
				_ = dl.SetDeadline(time.Time{})
			}
			if err != nil {
				if activeCtx.Err() != nil {
					return nil, ErrTaskCancelled
				}
			}
		}
	}
	if err != nil {
		if activeCtx.Err() != nil {
			return nil, ErrTaskCancelled
		}
		return nil, err
	}
	return conn, nil
}

type netConnHandle struct {
	mu            sync.Mutex
	conn          net.Conn
	readDeadline  time.Time
	writeDeadline time.Time
	closed        bool
}

func newNetConnHandle(c net.Conn) *netConnHandle {
	return &netConnHandle{conn: c}
}

func (h *netConnHandle) Read(ctx context.Context, maxBytes int) ([]byte, error) {
	activeCtx := activeCtxFrom(ctx)
	if activeCtx.Err() != nil {
		return nil, ErrTaskCancelled
	}
	h.mu.Lock()
	if h.closed || h.conn == nil {
		h.mu.Unlock()
		return nil, net.ErrClosed
	}
	c := h.conn
	h.mu.Unlock()

	if maxBytes == 0 {
		return nil, nil
	}

	var stop func() bool
	if activeCtx.Done() != nil {
		stop = context.AfterFunc(activeCtx, func() {
			_ = c.SetReadDeadline(time.Unix(1, 0))
		})
	}
	buf := make([]byte, maxBytes)
	n, err := c.Read(buf)
	if stop != nil && !stop() {
		h.mu.Lock()
		if !h.closed {
			_ = c.SetReadDeadline(h.readDeadline)
		}
		h.mu.Unlock()
		if activeCtx.Err() != nil {
			return nil, ErrTaskCancelled
		}
	}
	if n > 0 {
		if err == nil || errors.Is(err, io.EOF) {
			return buf[:n], nil
		}
		return nil, err
	}
	if errors.Is(err, io.EOF) {
		return nil, nil
	}
	if err != nil && activeCtx.Err() != nil {
		return nil, ErrTaskCancelled
	}
	return nil, err
}

func (h *netConnHandle) Write(ctx context.Context, data []byte) (int, error) {
	activeCtx := activeCtxFrom(ctx)
	if activeCtx.Err() != nil {
		return 0, ErrTaskCancelled
	}
	h.mu.Lock()
	if h.closed || h.conn == nil {
		h.mu.Unlock()
		return 0, net.ErrClosed
	}
	c := h.conn
	h.mu.Unlock()

	var stop func() bool
	if activeCtx.Done() != nil {
		stop = context.AfterFunc(activeCtx, func() {
			_ = c.SetWriteDeadline(time.Unix(1, 0))
		})
	}
	n, err := c.Write(data)
	if stop != nil && !stop() {
		h.mu.Lock()
		if !h.closed {
			_ = c.SetWriteDeadline(h.writeDeadline)
		}
		h.mu.Unlock()
		if activeCtx.Err() != nil {
			return 0, ErrTaskCancelled
		}
	}
	if err != nil && activeCtx.Err() != nil {
		return 0, ErrTaskCancelled
	}
	return n, err
}

func (h *netConnHandle) Close() error {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil
	}
	h.closed = true
	c := h.conn
	h.mu.Unlock()
	if c == nil {
		return nil
	}
	return c.Close()
}

func (h *netConnHandle) SetDeadline(mode string, t time.Time) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.conn == nil {
		return net.ErrClosed
	}
	switch mode {
	case "both":
		h.readDeadline = t
		h.writeDeadline = t
		return h.conn.SetDeadline(t)
	case "read":
		h.readDeadline = t
		return h.conn.SetReadDeadline(t)
	case "write":
		h.writeDeadline = t
		return h.conn.SetWriteDeadline(t)
	default:
		return fmt.Errorf("unknown deadline mode %q", mode)
	}
}

func (h *netConnHandle) RemoteAddr() string {
	if h.conn == nil || h.conn.RemoteAddr() == nil {
		return ""
	}
	return h.conn.RemoteAddr().String()
}

func (h *netConnHandle) LocalAddr() string {
	if h.conn == nil || h.conn.LocalAddr() == nil {
		return ""
	}
	return h.conn.LocalAddr().String()
}

func init() {
	RegisterNativeModulePreloader("core/net", preloadCoreNet)
}

func preloadCoreNet(modEnv *ast.Environment) error {
	modEnv.Set("__Handle", ast.AHandleType)
	errPair := ioErrPairType()
	optPair := ast.OptionOf(&ast.VecLiteralType{
		Token:       &tokens.Token{Type: "builtin", Literal: "InstantPair"},
		ElementType: []ast.TypeAsserter{ast.AIntType, ast.AIntType},
	})

	regCtx := func(name string, args []ast.TypeAsserter, ret ast.TypeAsserter, fn ast.BuiltInCtxFn) error {
		t := &tokens.Token{Type: "builtin", Literal: name}
		_, err := modEnv.Set(name, &ast.BuiltIn{
			Token:     t,
			CtxEvalFn: fn,
			Type: &ast.FnType{
				Token:      t,
				Args:       args,
				ReturnType: ret,
			},
		})
		return err
	}

	if err := regCtx("__net_listen", []ast.TypeAsserter{ast.AStrType}, ast.ResultOf(ast.AHandleType, errPair), netListenBuiltin); err != nil {
		return err
	}
	if err := regCtx("__net_dial", []ast.TypeAsserter{ast.AStrType}, ast.ResultOf(ast.AHandleType, errPair), netDialBuiltin); err != nil {
		return err
	}
	if err := regCtx("__net_listener_accept", []ast.TypeAsserter{ast.AHandleType}, ast.ResultOf(ast.AHandleType, errPair), netListenerAcceptBuiltin); err != nil {
		return err
	}
	if err := regCtx("__net_listener_addr", []ast.TypeAsserter{ast.AHandleType}, ast.AStrType, netListenerAddrBuiltin); err != nil {
		return err
	}
	if err := regCtx("__net_listener_close", []ast.TypeAsserter{ast.AHandleType}, ast.ResultOf(ast.ANilType, errPair), netListenerCloseBuiltin); err != nil {
		return err
	}
	if err := regCtx("__net_conn_read", []ast.TypeAsserter{ast.AHandleType, ast.AIntType}, ast.ResultOf(ast.ABytesType, errPair), netConnReadBuiltin); err != nil {
		return err
	}
	if err := regCtx("__net_conn_write", []ast.TypeAsserter{ast.AHandleType, ast.ABytesType}, ast.ResultOf(ast.AIntType, errPair), netConnWriteBuiltin); err != nil {
		return err
	}
	if err := regCtx("__net_conn_close", []ast.TypeAsserter{ast.AHandleType}, ast.ResultOf(ast.ANilType, errPair), netConnCloseBuiltin); err != nil {
		return err
	}
	if err := regCtx("__net_conn_remote_addr", []ast.TypeAsserter{ast.AHandleType}, ast.AStrType, netConnRemoteAddrBuiltin); err != nil {
		return err
	}
	if err := regCtx("__net_conn_local_addr", []ast.TypeAsserter{ast.AHandleType}, ast.AStrType, netConnLocalAddrBuiltin); err != nil {
		return err
	}
	if err := regCtx("__net_conn_set_deadline", []ast.TypeAsserter{ast.AHandleType, ast.AStrType, optPair}, ast.ResultOf(ast.ANilType, errPair), netConnSetDeadlineBuiltin); err != nil {
		return err
	}
	return nil
}

func extractNetListenerHandle(node ast.Node, fnName string) (*netListenerHandle, error) {
	hv, ok := node.(*ast.HandleValue)
	if !ok {
		return nil, &EvalError{Token: node.GetToken(), ErrorMsg: fmt.Sprintf("%s: expected listener handle, got %s", fnName, ast.DescribeValueType(node))}
	}
	lh, ok := hv.Handle.(*netListenerHandle)
	if !ok || lh == nil {
		return nil, &EvalError{Token: node.GetToken(), ErrorMsg: fmt.Sprintf("%s: invalid listener handle", fnName)}
	}
	return lh, nil
}

func extractNetConnHandle(node ast.Node, fnName string) (*netConnHandle, error) {
	hv, ok := node.(*ast.HandleValue)
	if !ok {
		return nil, &EvalError{Token: node.GetToken(), ErrorMsg: fmt.Sprintf("%s: expected connection handle, got %s", fnName, ast.DescribeValueType(node))}
	}
	ch, ok := hv.Handle.(*netConnHandle)
	if !ok || ch == nil {
		return nil, &EvalError{Token: node.GetToken(), ErrorMsg: fmt.Sprintf("%s: invalid connection handle", fnName)}
	}
	return ch, nil
}

func netListenBuiltin(_ context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("net.listen: expected 1 argument, got %d", len(args))
	}
	addrNode, ok := args[0].(*ast.String)
	if !ok {
		return nil, &EvalError{Token: args[0].GetToken(), ErrorMsg: fmt.Sprintf("net.listen: expected Str, got %s", ast.DescribeValueType(args[0]))}
	}
	ln, err := net.Listen("tcp", addrNode.Value)
	if err != nil {
		return ioErrorResult(err), nil
	}
	return ast.OkValue(ast.NewHandleValue("TcpListener", newNetListenerHandle(ln, nil))), nil
}

func netDialBuiltin(ctx context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("net.dial: expected 1 argument, got %d", len(args))
	}
	addrNode, ok := args[0].(*ast.String)
	if !ok {
		return nil, &EvalError{Token: args[0].GetToken(), ErrorMsg: fmt.Sprintf("net.dial: expected Str, got %s", ast.DescribeValueType(args[0]))}
	}
	activeCtx := activeCtxFrom(ctx)
	if activeCtx.Err() != nil {
		return nil, ErrTaskCancelled
	}
	var d net.Dialer
	conn, err := d.DialContext(activeCtx, "tcp", addrNode.Value)
	if err != nil {
		if activeCtx.Err() != nil {
			return nil, ErrTaskCancelled
		}
		return ioErrorResult(err), nil
	}
	return ast.OkValue(ast.NewHandleValue("TcpConn", newNetConnHandle(conn))), nil
}

func netListenerAcceptBuiltin(ctx context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("TcpListener.accept: expected 1 argument, got %d", len(args))
	}
	lh, err := extractNetListenerHandle(args[0], "TcpListener.accept")
	if err != nil {
		return nil, err
	}
	conn, err := lh.Accept(ctx)
	if err != nil {
		if errors.Is(err, ErrTaskCancelled) {
			return nil, ErrTaskCancelled
		}
		return ioErrorResult(err), nil
	}
	return ast.OkValue(ast.NewHandleValue("TcpConn", newNetConnHandle(conn))), nil
}

func netListenerAddrBuiltin(_ context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("TcpListener.addr: expected 1 argument, got %d", len(args))
	}
	lh, err := extractNetListenerHandle(args[0], "TcpListener.addr")
	if err != nil {
		return nil, err
	}
	return strNode(lh.Addr()), nil
}

func netListenerCloseBuiltin(_ context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("TcpListener.close: expected 1 argument, got %d", len(args))
	}
	lh, err := extractNetListenerHandle(args[0], "TcpListener.close")
	if err != nil {
		return nil, err
	}
	if err := lh.Close(); err != nil {
		return ioErrorResult(err), nil
	}
	return ast.OkValue(ast.NilValue()), nil
}

func netConnReadBuiltin(ctx context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("Conn.read: expected 2 arguments, got %d", len(args))
	}
	ch, err := extractNetConnHandle(args[0], "Conn.read")
	if err != nil {
		return nil, err
	}
	maxNode, ok := args[1].(*ast.Number)
	if !ok {
		return nil, &EvalError{Token: args[1].GetToken(), ErrorMsg: fmt.Sprintf("Conn.read: expected Int, got %s", ast.DescribeValueType(args[1]))}
	}
	if maxNode.Value < 0 {
		return ast.ErrorValue(makeIoErrPair("invalid_input", "max_bytes must be >= 0")), nil
	}
	data, err := ch.Read(ctx, int(maxNode.Value))
	if err != nil {
		if errors.Is(err, ErrTaskCancelled) {
			return nil, ErrTaskCancelled
		}
		return ioErrorResult(err), nil
	}
	return ast.OkValue(ast.NewBytesOwned(data)), nil
}

func netConnWriteBuiltin(ctx context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("Conn.write: expected 2 arguments, got %d", len(args))
	}
	ch, err := extractNetConnHandle(args[0], "Conn.write")
	if err != nil {
		return nil, err
	}
	dataNode, ok := args[1].(*ast.Bytes)
	if !ok {
		return nil, &EvalError{Token: args[1].GetToken(), ErrorMsg: fmt.Sprintf("Conn.write: expected Bytes, got %s", ast.DescribeValueType(args[1]))}
	}
	n, err := ch.Write(ctx, dataNode.Value)
	if err != nil {
		if errors.Is(err, ErrTaskCancelled) {
			return nil, ErrTaskCancelled
		}
		return ioErrorResult(err), nil
	}
	return ast.OkValue(intNode(int64(n))), nil
}

func netConnCloseBuiltin(_ context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("Conn.close: expected 1 argument, got %d", len(args))
	}
	ch, err := extractNetConnHandle(args[0], "Conn.close")
	if err != nil {
		return nil, err
	}
	if err := ch.Close(); err != nil {
		return ioErrorResult(err), nil
	}
	return ast.OkValue(ast.NilValue()), nil
}

func netConnRemoteAddrBuiltin(_ context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("Conn.remote_addr: expected 1 argument, got %d", len(args))
	}
	ch, err := extractNetConnHandle(args[0], "Conn.remote_addr")
	if err != nil {
		return nil, err
	}
	return strNode(ch.RemoteAddr()), nil
}

func netConnLocalAddrBuiltin(_ context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("Conn.local_addr: expected 1 argument, got %d", len(args))
	}
	ch, err := extractNetConnHandle(args[0], "Conn.local_addr")
	if err != nil {
		return nil, err
	}
	return strNode(ch.LocalAddr()), nil
}

func parseOptionalDeadlinePair(optNode ast.Node) (time.Time, error) {
	ev, ok := optNode.(*ast.EnumValue)
	if !ok || ev.Def != ast.OptionDef {
		return time.Time{}, fmt.Errorf("expected Option deadline, got %s", ast.DescribeValueType(optNode))
	}
	if ev.Variant == "None" {
		return time.Time{}, nil
	}
	if ev.Variant == "Some" && len(ev.Args) == 1 {
		vec, ok := ev.Args[0].(*ast.Vector)
		if ok && len(vec.Value) == 2 {
			sec, ok1 := vec.Value[0].(*ast.Number)
			nsec, ok2 := vec.Value[1].(*ast.Number)
			if ok1 && ok2 {
				return time.Unix(sec.Value, nsec.Value).UTC(), nil
			}
		}
	}
	return time.Time{}, fmt.Errorf("malformed Option deadline value")
}

func netConnSetDeadlineBuiltin(_ context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 3 {
		return nil, fmt.Errorf("Conn.set_deadline: expected 3 arguments, got %d", len(args))
	}
	ch, err := extractNetConnHandle(args[0], "Conn.set_deadline")
	if err != nil {
		return nil, err
	}
	modeNode, ok := args[1].(*ast.String)
	if !ok {
		return nil, &EvalError{Token: args[1].GetToken(), ErrorMsg: fmt.Sprintf("Conn.set_deadline: expected mode Str, got %s", ast.DescribeValueType(args[1]))}
	}
	deadline, err := parseOptionalDeadlinePair(args[2])
	if err != nil {
		return nil, &EvalError{Token: args[2].GetToken(), ErrorMsg: err.Error()}
	}
	if err := ch.SetDeadline(modeNode.Value, deadline); err != nil {
		return ioErrorResult(err), nil
	}
	return ast.OkValue(ast.NilValue()), nil
}
