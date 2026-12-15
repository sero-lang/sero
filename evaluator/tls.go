package evaluator

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

func init() {
	RegisterNativeModulePreloader("core/tls", preloadCoreTLS)
}

func preloadCoreTLS(modEnv *ast.Environment) error {
	modEnv.Set("__Handle", ast.AHandleType)
	errPair := ioErrPairType()
	optBytes := ast.OptionOf(ast.ABytesType)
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

	if err := regCtx("__tls_dial", []ast.TypeAsserter{ast.AStrType, ast.AStrType, optBytes, ast.ABoolType}, ast.ResultOf(ast.AHandleType, errPair), tlsDialBuiltin); err != nil {
		return err
	}
	if err := regCtx("__tls_wrap_client", []ast.TypeAsserter{ast.AHandleType, ast.AStrType, optBytes, ast.ABoolType}, ast.ResultOf(ast.AHandleType, errPair), tlsWrapClientBuiltin); err != nil {
		return err
	}
	if err := regCtx("__tls_listen", []ast.TypeAsserter{ast.AStrType, ast.ABytesType, ast.ABytesType}, ast.ResultOf(ast.AHandleType, errPair), tlsListenBuiltin); err != nil {
		return err
	}
	if err := regCtx("__tls_listener_accept", []ast.TypeAsserter{ast.AHandleType}, ast.ResultOf(ast.AHandleType, errPair), tlsListenerAcceptBuiltin); err != nil {
		return err
	}
	if err := regCtx("__tls_listener_addr", []ast.TypeAsserter{ast.AHandleType}, ast.AStrType, netListenerAddrBuiltin); err != nil {
		return err
	}
	if err := regCtx("__tls_listener_close", []ast.TypeAsserter{ast.AHandleType}, ast.ResultOf(ast.ANilType, errPair), netListenerCloseBuiltin); err != nil {
		return err
	}
	if err := regCtx("__tls_conn_read", []ast.TypeAsserter{ast.AHandleType, ast.AIntType}, ast.ResultOf(ast.ABytesType, errPair), netConnReadBuiltin); err != nil {
		return err
	}
	if err := regCtx("__tls_conn_write", []ast.TypeAsserter{ast.AHandleType, ast.ABytesType}, ast.ResultOf(ast.AIntType, errPair), netConnWriteBuiltin); err != nil {
		return err
	}
	if err := regCtx("__tls_conn_close", []ast.TypeAsserter{ast.AHandleType}, ast.ResultOf(ast.ANilType, errPair), netConnCloseBuiltin); err != nil {
		return err
	}
	if err := regCtx("__tls_conn_remote_addr", []ast.TypeAsserter{ast.AHandleType}, ast.AStrType, netConnRemoteAddrBuiltin); err != nil {
		return err
	}
	if err := regCtx("__tls_conn_local_addr", []ast.TypeAsserter{ast.AHandleType}, ast.AStrType, netConnLocalAddrBuiltin); err != nil {
		return err
	}
	if err := regCtx("__tls_conn_set_deadline", []ast.TypeAsserter{ast.AHandleType, ast.AStrType, optPair}, ast.ResultOf(ast.ANilType, errPair), netConnSetDeadlineBuiltin); err != nil {
		return err
	}
	return nil
}

func buildTLSClientConfig(addr, serverName string, optCAPEM ast.Node, insecureSkipVerify bool) (*tls.Config, string) {
	sn := serverName
	if sn == "" && addr != "" {
		if host, _, err := net.SplitHostPort(addr); err == nil {
			sn = host
		}
	}
	cfg := &tls.Config{
		ServerName:         sn,
		InsecureSkipVerify: insecureSkipVerify,
		MinVersion:         tls.VersionTLS12,
	}
	if optCAPEM != nil {
		if ev, ok := optCAPEM.(*ast.EnumValue); ok && ev.Def == ast.OptionDef && ev.Variant == "Some" && len(ev.Args) == 1 {
			if pemBytes, ok := ev.Args[0].(*ast.Bytes); ok {
				pool := x509.NewCertPool()
				if !pool.AppendCertsFromPEM(pemBytes.Value) {
					return nil, "invalid CA certificate PEM"
				}
				cfg.RootCAs = pool
			}
		}
	}
	return cfg, ""
}

func buildTLSServerConfig(certPEM, keyPEM []byte) (*tls.Config, string) {
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, fmt.Sprintf("invalid TLS certificate/key PEM: %v", err)
	}
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	}, ""
}

func tlsDialBuiltin(ctx context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 4 {
		return nil, fmt.Errorf("tls.dial: expected 4 arguments, got %d", len(args))
	}
	addrNode, ok := args[0].(*ast.String)
	if !ok {
		return nil, &EvalError{Token: args[0].GetToken(), ErrorMsg: fmt.Sprintf("tls.dial: expected addr Str, got %s", ast.DescribeValueType(args[0]))}
	}
	snNode, ok := args[1].(*ast.String)
	if !ok {
		return nil, &EvalError{Token: args[1].GetToken(), ErrorMsg: fmt.Sprintf("tls.dial: expected server_name Str, got %s", ast.DescribeValueType(args[1]))}
	}
	insecNode, ok := args[3].(*ast.Boolean)
	if !ok {
		return nil, &EvalError{Token: args[3].GetToken(), ErrorMsg: fmt.Sprintf("tls.dial: expected Bool, got %s", ast.DescribeValueType(args[3]))}
	}
	cfg, cfgErr := buildTLSClientConfig(addrNode.Value, snNode.Value, args[2], insecNode.Value)
	if cfgErr != "" {
		return ast.ErrorValue(makeIoErrPair("invalid_input", cfgErr)), nil
	}

	activeCtx := activeCtxFrom(ctx)
	if activeCtx.Err() != nil {
		return nil, ErrTaskCancelled
	}
	dialer := tls.Dialer{Config: cfg}
	conn, err := dialer.DialContext(activeCtx, "tcp", addrNode.Value)
	if err != nil {
		if activeCtx.Err() != nil {
			return nil, ErrTaskCancelled
		}
		return ioErrorResult(err), nil
	}
	return ast.OkValue(ast.NewHandleValue("TlsConn", newNetConnHandle(conn))), nil
}

func tlsWrapClientBuiltin(ctx context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 4 {
		return nil, fmt.Errorf("tls.wrap_client: expected 4 arguments, got %d", len(args))
	}
	ch, err := extractNetConnHandle(args[0], "tls.wrap_client")
	if err != nil {
		return nil, err
	}
	snNode, ok := args[1].(*ast.String)
	if !ok {
		return nil, &EvalError{Token: args[1].GetToken(), ErrorMsg: fmt.Sprintf("tls.wrap_client: expected server_name Str, got %s", ast.DescribeValueType(args[1]))}
	}
	insecNode, ok := args[3].(*ast.Boolean)
	if !ok {
		return nil, &EvalError{Token: args[3].GetToken(), ErrorMsg: fmt.Sprintf("tls.wrap_client: expected Bool, got %s", ast.DescribeValueType(args[3]))}
	}
	cfg, cfgErr := buildTLSClientConfig(ch.RemoteAddr(), snNode.Value, args[2], insecNode.Value)
	if cfgErr != "" {
		return ast.ErrorValue(makeIoErrPair("invalid_input", cfgErr)), nil
	}

	activeCtx := activeCtxFrom(ctx)
	if activeCtx.Err() != nil {
		return nil, ErrTaskCancelled
	}
	ch.mu.Lock()
	if ch.closed || ch.conn == nil {
		ch.mu.Unlock()
		return ioErrorResult(net.ErrClosed), nil
	}
	rawConn := ch.conn
	ch.mu.Unlock()

	tlsConn := tls.Client(rawConn, cfg)
	if err := tlsConn.HandshakeContext(activeCtx); err != nil {
		if activeCtx.Err() != nil {
			return nil, ErrTaskCancelled
		}
		return ioErrorResult(err), nil
	}
	return ast.OkValue(ast.NewHandleValue("TlsConn", newNetConnHandle(tlsConn))), nil
}

func tlsListenBuiltin(_ context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 3 {
		return nil, fmt.Errorf("tls.listen: expected 3 arguments, got %d", len(args))
	}
	addrNode, ok := args[0].(*ast.String)
	if !ok {
		return nil, &EvalError{Token: args[0].GetToken(), ErrorMsg: fmt.Sprintf("tls.listen: expected addr Str, got %s", ast.DescribeValueType(args[0]))}
	}
	certNode, ok := args[1].(*ast.Bytes)
	if !ok {
		return nil, &EvalError{Token: args[1].GetToken(), ErrorMsg: fmt.Sprintf("tls.listen: expected cert_pem Bytes, got %s", ast.DescribeValueType(args[1]))}
	}
	keyNode, ok := args[2].(*ast.Bytes)
	if !ok {
		return nil, &EvalError{Token: args[2].GetToken(), ErrorMsg: fmt.Sprintf("tls.listen: expected key_pem Bytes, got %s", ast.DescribeValueType(args[2]))}
	}
	cfg, cfgErr := buildTLSServerConfig(certNode.Value, keyNode.Value)
	if cfgErr != "" {
		return ast.ErrorValue(makeIoErrPair("invalid_input", cfgErr)), nil
	}
	rawLn, err := net.Listen("tcp", addrNode.Value)
	if err != nil {
		return ioErrorResult(err), nil
	}
	var dl deadlineSetter
	if d, ok := rawLn.(deadlineSetter); ok {
		dl = d
	}
	tlsLn := tls.NewListener(rawLn, cfg)
	return ast.OkValue(ast.NewHandleValue("TlsListener", newNetListenerHandle(tlsLn, dl))), nil
}

func tlsListenerAcceptBuiltin(ctx context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("TlsListener.accept: expected 1 argument, got %d", len(args))
	}
	lh, err := extractNetListenerHandle(args[0], "TlsListener.accept")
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
	return ast.OkValue(ast.NewHandleValue("TlsConn", newNetConnHandle(conn))), nil
}
