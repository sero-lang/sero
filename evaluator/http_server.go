package evaluator

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

func init() {
	RegisterNativeModulePreloader("core/http", preloadCoreHTTP)
}

func preloadCoreHTTP(modEnv *ast.Environment) error {
	modEnv.Set("__Handle", ast.AHandleType)
	tok := &tokens.Token{Type: "builtin", Literal: "http"}
	errPair := ioErrPairType()
	strPairVec := &ast.VecType{
		Token: tok,
		ElementType: &ast.VecLiteralType{
			Token:       tok,
			ElementType: []ast.TypeAsserter{ast.AStrType, ast.AStrType},
		},
	}
	strVec := &ast.VecType{Token: tok, ElementType: ast.AStrType}
	headerEntriesVec := &ast.VecType{
		Token: tok,
		ElementType: &ast.VecLiteralType{
			Token:       tok,
			ElementType: []ast.TypeAsserter{ast.AStrType, strVec},
		},
	}
	optInt := ast.OptionOf(ast.AIntType)
	optStr := ast.OptionOf(ast.AStrType)
	optBytes := ast.OptionOf(ast.ABytesType)

	streamReadFn := &ast.FnType{
		Token:      tok,
		Args:       []ast.TypeAsserter{ast.AIntType},
		ReturnType: ast.ResultOf(ast.ABytesType, ast.AStrType),
	}
	onErrFn := &ast.FnType{
		Token:      tok,
		Args:       []ast.TypeAsserter{ast.AStrType},
		ReturnType: ast.ANilType,
	}
	optOnErr := ast.OptionOf(onErrFn)

	respTuple := &ast.VecLiteralType{
		Token:       tok,
		ElementType: []ast.TypeAsserter{ast.AIntType, ast.AHandleType, ast.AStrType, ast.ABytesType, streamReadFn},
	}
	handlerBridgeFn := &ast.FnType{
		Token: tok,
		Args: []ast.TypeAsserter{
			ast.AStrType,    // method
			ast.AStrType,    // url
			ast.AStrType,    // path
			ast.AStrType,    // raw_query
			ast.AHandleType, // headers handle
			ast.AHandleType, // body handle
			ast.AStrType,    // remote_addr
		},
		ReturnType: respTuple,
	}
	clientRespTuple := &ast.VecLiteralType{
		Token:       tok,
		ElementType: []ast.TypeAsserter{ast.AIntType, ast.AHandleType, ast.AHandleType},
	}

	regEnv := func(name string, args []ast.TypeAsserter, ret ast.TypeAsserter, fn ast.BuiltInEnvFn) error {
		t := &tokens.Token{Type: "builtin", Literal: name}
		_, err := modEnv.Set(name, &ast.BuiltIn{
			Token:     t,
			EnvEvalFn: fn,
			Type: &ast.FnType{
				Token:      t,
				Args:       args,
				ReturnType: ret,
			},
		})
		return err
	}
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

	if err := regEnv("__http_headers_empty", nil, ast.AHandleType, httpHeadersEmptyBuiltin); err != nil {
		return err
	}
	if err := regEnv("__http_headers_from", []ast.TypeAsserter{strPairVec}, ast.AHandleType, httpHeadersFromBuiltin); err != nil {
		return err
	}
	if err := regEnv("__http_headers_empty?", []ast.TypeAsserter{ast.AHandleType}, ast.ABoolType, httpHeadersIsEmptyBuiltin); err != nil {
		return err
	}
	if err := regEnv("__http_headers_get", []ast.TypeAsserter{ast.AHandleType, ast.AStrType}, optStr, httpHeadersGetBuiltin); err != nil {
		return err
	}
	if err := regEnv("__http_headers_get_all", []ast.TypeAsserter{ast.AHandleType, ast.AStrType}, strVec, httpHeadersGetAllBuiltin); err != nil {
		return err
	}
	if err := regEnv("__http_headers_has?", []ast.TypeAsserter{ast.AHandleType, ast.AStrType}, ast.ABoolType, httpHeadersHasBuiltin); err != nil {
		return err
	}
	if err := regEnv("__http_headers_set", []ast.TypeAsserter{ast.AHandleType, ast.AStrType, ast.AStrType}, ast.AHandleType, httpHeadersSetBuiltin); err != nil {
		return err
	}
	if err := regEnv("__http_headers_add", []ast.TypeAsserter{ast.AHandleType, ast.AStrType, ast.AStrType}, ast.AHandleType, httpHeadersAddBuiltin); err != nil {
		return err
	}
	if err := regEnv("__http_headers_remove", []ast.TypeAsserter{ast.AHandleType, ast.AStrType}, ast.AHandleType, httpHeadersRemoveBuiltin); err != nil {
		return err
	}
	if err := regEnv("__http_headers_entries", []ast.TypeAsserter{ast.AHandleType}, headerEntriesVec, httpHeadersEntriesBuiltin); err != nil {
		return err
	}
	if err := regEnv("__http_headers_eq", []ast.TypeAsserter{ast.AHandleType, ast.AHandleType}, ast.ABoolType, httpHeadersEqBuiltin); err != nil {
		return err
	}
	if err := regEnv("__http_headers_to_str", []ast.TypeAsserter{ast.AHandleType}, ast.AStrType, httpHeadersToStrBuiltin); err != nil {
		return err
	}

	if err := regCtx("__http_body_read", []ast.TypeAsserter{ast.AHandleType, ast.AIntType}, ast.ResultOf(ast.ABytesType, errPair), httpBodyReadBuiltin); err != nil {
		return err
	}
	if err := regCtx("__http_body_close", []ast.TypeAsserter{ast.AHandleType}, ast.ResultOf(ast.ANilType, errPair), httpBodyCloseBuiltin); err != nil {
		return err
	}
	if err := regCtx("__http_client_default", nil, ast.AHandleType, httpClientDefaultBuiltin); err != nil {
		return err
	}
	if err := regCtx("__http_client_new", []ast.TypeAsserter{optInt, ast.ABoolType, ast.ABoolType, ast.AStrType, optBytes, ast.ABoolType}, ast.ResultOf(ast.AHandleType, errPair), httpClientNewBuiltin); err != nil {
		return err
	}
	if err := regCtx("__http_client_send", []ast.TypeAsserter{ast.AHandleType, ast.AStrType, ast.AStrType, ast.AHandleType, ast.AStrType, ast.ABytesType, streamReadFn}, ast.ResultOf(clientRespTuple, errPair), httpClientSendBuiltin); err != nil {
		return err
	}
	serveArgs := []ast.TypeAsserter{
		ast.AStrType,  // addr
		optInt,        // read_header_timeout_ns
		optInt,        // read_timeout_ns
		optInt,        // write_timeout_ns
		optInt,        // idle_timeout_ns
		optInt,        // shutdown_timeout_ns
		ast.ABoolType, // has_tls
		ast.ABytesType,
		ast.ABytesType,
		optOnErr,
		handlerBridgeFn,
	}
	if err := regCtx("__http_serve", serveArgs, ast.ResultOf(ast.ANilType, errPair), httpServeBuiltin); err != nil {
		return err
	}
	serveListenerArgs := append([]ast.TypeAsserter{ast.AHandleType}, serveArgs[1:]...)
	if err := regCtx("__http_serve_listener", serveListenerArgs, ast.ResultOf(ast.ANilType, errPair), httpServeListenerBuiltin); err != nil {
		return err
	}
	return nil
}

type httpServerOptions struct {
	readHeaderTimeout time.Duration
	readTimeout       time.Duration
	writeTimeout      time.Duration
	idleTimeout       time.Duration
	shutdownTimeout   time.Duration
	tlsConfig         *tls.Config
	onError           ast.Node // nil if None
	handler           ast.Node
}

func parseHTTPServerOptions(args []ast.Node) (*httpServerOptions, string, error) {
	// args: [read_hdr_ns, read_ns, write_ns, idle_ns, shutdown_ns, has_tls, cert_pem, key_pem, opt_on_error, handler]
	opts := &httpServerOptions{
		readHeaderTimeout: 10 * time.Second,
		shutdownTimeout:   5 * time.Second,
		handler:           args[9],
	}
	if d, ok, err := extractOptDuration(args[0]); err != nil {
		return nil, "", err
	} else if ok {
		opts.readHeaderTimeout = d
	}
	if d, ok, err := extractOptDuration(args[1]); err != nil {
		return nil, "", err
	} else if ok {
		opts.readTimeout = d
	}
	if d, ok, err := extractOptDuration(args[2]); err != nil {
		return nil, "", err
	} else if ok {
		opts.writeTimeout = d
	}
	if d, ok, err := extractOptDuration(args[3]); err != nil {
		return nil, "", err
	} else if ok {
		opts.idleTimeout = d
	}
	if d, ok, err := extractOptDuration(args[4]); err != nil {
		return nil, "", err
	} else if ok {
		opts.shutdownTimeout = d
	}
	hasTLS, ok := args[5].(*ast.Boolean)
	if !ok {
		return nil, "", fmt.Errorf("http.serve: expected has_tls Bool")
	}
	if hasTLS.Value {
		certB, ok1 := args[6].(*ast.Bytes)
		keyB, ok2 := args[7].(*ast.Bytes)
		if !ok1 || !ok2 {
			return nil, "", fmt.Errorf("http.serve: expected cert/key Bytes")
		}
		cfg, cfgErr := buildTLSServerConfig(certB.Value, keyB.Value)
		if cfgErr != "" {
			return nil, cfgErr, nil
		}
		opts.tlsConfig = cfg
	}
	if ev, ok := args[8].(*ast.EnumValue); ok && ev.Def == ast.OptionDef && ev.Variant == "Some" && len(ev.Args) == 1 {
		opts.onError = ev.Args[0]
	}
	return opts, "", nil
}

func reportHTTPHandlerError(opts *httpServerOptions, env *ast.Environment, msg string) {
	if opts.onError != nil {
		func() {
			defer func() { _ = recover() }()
			_, _ = applyCallable(opts.onError, []ast.Node{strNode(msg)}, opts.onError.GetToken(), env, nil)
		}()
		return
	}
	fmt.Fprintf(currentStderr(), "core/http handler error: %s\n", msg)
}

func runHTTPServer(ctx context.Context, ln net.Listener, opts *httpServerOptions, env *ast.Environment) (ast.Node, error) {
	activeCtx := activeCtxFrom(ctx)
	if activeCtx.Err() != nil {
		_ = ln.Close()
		return nil, ErrTaskCancelled
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqTC := NewTaskCtx(r.Context())
		defer reqTC.Release()

		headersWritten := false
		defer func() {
			if rec := recover(); rec != nil {
				msg := fmt.Sprintf("handler panicked: %v", rec)
				reportHTTPHandlerError(opts, env, msg)
				if !headersWritten {
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
				}
			}
		}()

		bodyHandle := ast.NewHandleValue("HttpBody", &httpBodyHandle{rc: r.Body})
		rawURL := r.URL.Path
		if r.URL.RawQuery != "" || r.URL.Scheme != "" || r.URL.Host != "" || r.URL.Fragment != "" || r.URL.RawPath != "" {
			rawURL = r.URL.String()
		}
		pathNode := strNode(r.URL.Path)
		urlNode := pathNode
		if rawURL != r.URL.Path {
			urlNode = strNode(rawURL)
		}
		callArgs := []ast.Node{
			strNode(r.Method),
			urlNode,
			pathNode,
			strNode(r.URL.RawQuery),
			newHTTPHeadersHandle(r.Header),
			bodyHandle,
			strNode(r.RemoteAddr),
		}

		res, err := applyCallable(opts.handler, callArgs, opts.handler.GetToken(), env, reqTC)
		if err != nil {
			if errors.Is(err, ErrTaskCancelled) && r.Context().Err() != nil {
				return
			}
			reportHTTPHandlerError(opts, env, err.Error())
			if !headersWritten {
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			}
			return
		}

		vec, ok := res.(*ast.Vector)
		if !ok || len(vec.Value) != 5 {
			reportHTTPHandlerError(opts, env, "handler returned malformed response tuple")
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}
		statusNode, ok := vec.Value[0].(*ast.Number)
		if !ok {
			reportHTTPHandlerError(opts, env, "handler response status must be Int")
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}
		if err := applyHeadersHandleToHTTPHeader(w.Header(), vec.Value[1]); err != nil {
			reportHTTPHandlerError(opts, env, err.Error())
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}
		bodyKind, _ := vec.Value[2].(*ast.String)
		bodyBytes, _ := vec.Value[3].(*ast.Bytes)
		readFn := vec.Value[4]

		status := int(statusNode.Value)
		if status < 100 || status > 999 {
			status = http.StatusOK
		}
		w.WriteHeader(status)
		headersWritten = true

		switch bodyKind.Value {
		case "empty":
			return
		case "bytes":
			if bodyBytes != nil && len(bodyBytes.Value) > 0 {
				_, _ = w.Write(bodyBytes.Value)
			}
		case "stream":
			for {
				if reqTC.IsCancelled() {
					return
				}
				chunkRes, readErr := applyCallable(readFn, []ast.Node{intNode(32768)}, readFn.GetToken(), env, reqTC)
				if readErr != nil {
					if !errors.Is(readErr, ErrTaskCancelled) {
						reportHTTPHandlerError(opts, env, fmt.Sprintf("stream body error: %v", readErr))
					}
					return
				}
				ev, isEV := chunkRes.(*ast.EnumValue)
				if !isEV || ev.Def != ast.ResultDef || len(ev.Args) != 1 {
					return
				}
				if ev.Variant == "Error" {
					reportHTTPHandlerError(opts, env, fmt.Sprintf("stream body error: %s", ev.Args[0].String()))
					return
				}
				chunk, isB := ev.Args[0].(*ast.Bytes)
				if !isB || len(chunk.Value) == 0 {
					return
				}
				if _, wErr := w.Write(chunk.Value); wErr != nil {
					return
				}
			}
		}
	})

	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: opts.readHeaderTimeout,
		ReadTimeout:       opts.readTimeout,
		WriteTimeout:      opts.writeTimeout,
		IdleTimeout:       opts.idleTimeout,
		TLSConfig:         opts.tlsConfig,
		BaseContext: func(_ net.Listener) context.Context {
			return activeCtx
		},
	}

	serveLn := ln
	if opts.tlsConfig != nil {
		serveLn = tls.NewListener(ln, opts.tlsConfig)
	}

	serveErrCh := make(chan error, 1)
	go func() {
		serveErrCh <- srv.Serve(serveLn)
	}()

	var serveErr error
	if activeCtx.Done() != nil {
		select {
		case serveErr = <-serveErrCh:
		case <-activeCtx.Done():
			shutCtx, cancel := context.WithTimeout(context.Background(), opts.shutdownTimeout)
			_ = srv.Shutdown(shutCtx)
			cancel()
			<-serveErrCh
			return nil, ErrTaskCancelled
		}
	} else {
		serveErr = <-serveErrCh
	}

	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		return ast.ErrorValue(makeIoErrPair("server_failed", serveErr.Error())), nil
	}
	return ast.OkValue(ast.NilValue()), nil
}

func httpServeBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	if len(args) != 11 {
		return nil, fmt.Errorf("http.serve: expected 11 arguments, got %d", len(args))
	}
	addrNode, ok := args[0].(*ast.String)
	if !ok {
		return nil, &EvalError{Token: args[0].GetToken(), ErrorMsg: "http.serve: expected addr Str"}
	}
	opts, cfgErr, err := parseHTTPServerOptions(args[1:])
	if err != nil {
		return nil, err
	}
	if cfgErr != "" {
		return ast.ErrorValue(makeIoErrPair("invalid_tls", cfgErr)), nil
	}
	ln, listenErr := net.Listen("tcp", addrNode.Value)
	if listenErr != nil {
		return ast.ErrorValue(makeIoErrPair("server_failed", listenErr.Error())), nil
	}
	return runHTTPServer(ctx, ln, opts, env)
}

func httpServeListenerBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	if len(args) != 11 {
		return nil, fmt.Errorf("http.serve_listener: expected 11 arguments, got %d", len(args))
	}
	lh, err := extractNetListenerHandle(args[0], "http.serve_listener")
	if err != nil {
		return nil, err
	}
	opts, cfgErr, err := parseHTTPServerOptions(args[1:])
	if err != nil {
		return nil, err
	}
	if cfgErr != "" {
		return ast.ErrorValue(makeIoErrPair("invalid_tls", cfgErr)), nil
	}
	lh.mu.Lock()
	if lh.closed || lh.ln == nil {
		lh.mu.Unlock()
		return ast.ErrorValue(makeIoErrPair("server_failed", "listener is closed")), nil
	}
	ln := lh.ln
	lh.mu.Unlock()
	return runHTTPServer(ctx, ln, opts, env)
}
