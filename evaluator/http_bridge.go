package evaluator

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"sync"
	"time"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

type httpBodyHandle struct {
	mu     sync.Mutex
	rc     io.ReadCloser
	closed bool
}

func (h *httpBodyHandle) Read(ctx context.Context, maxBytes int) ([]byte, error) {
	activeCtx := activeCtxFrom(ctx)
	if activeCtx.Err() != nil {
		return nil, ErrTaskCancelled
	}
	h.mu.Lock()
	if h.closed || h.rc == nil {
		h.mu.Unlock()
		return nil, io.EOF
	}
	rc := h.rc
	h.mu.Unlock()

	if maxBytes == 0 {
		return nil, nil
	}
	buf := make([]byte, maxBytes)
	n, err := rc.Read(buf)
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

func (h *httpBodyHandle) Close() error {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil
	}
	h.closed = true
	rc := h.rc
	h.mu.Unlock()
	if rc == nil {
		return nil
	}
	return rc.Close()
}

type httpClientHandle struct {
	client *http.Client
}

// seroReadFnAdapter adapts a Sero `(Fn [Int] (Result Bytes Str))` closure into
// an io.Reader for streaming HTTP client request bodies.
type seroReadFnAdapter struct {
	readFn ast.Node
	env    *ast.Environment
	tc     *TaskCtx
	buf    []byte
	eof    bool
}

func (a *seroReadFnAdapter) Read(p []byte) (int, error) {
	if len(a.buf) > 0 {
		n := copy(p, a.buf)
		a.buf = a.buf[n:]
		return n, nil
	}
	if a.eof {
		return 0, io.EOF
	}
	want := len(p)
	if want <= 0 {
		return 0, nil
	}
	if want > 32768 {
		want = 32768
	}
	res, err := applyCallable(a.readFn, []ast.Node{intNode(int64(want))}, a.readFn.GetToken(), a.env, a.tc)
	if err != nil {
		return 0, err
	}
	ev, ok := res.(*ast.EnumValue)
	if !ok || ev.Def != ast.ResultDef || len(ev.Args) != 1 {
		return 0, fmt.Errorf("stream reader returned malformed Result")
	}
	if ev.Variant == "Error" {
		if s, isStr := ev.Args[0].(*ast.String); isStr {
			return 0, errors.New(s.Value)
		}
		return 0, errors.New(ev.Args[0].String())
	}
	chunk, ok := ev.Args[0].(*ast.Bytes)
	if !ok {
		return 0, fmt.Errorf("stream reader returned non-Bytes payload")
	}
	if len(chunk.Value) == 0 {
		a.eof = true
		return 0, io.EOF
	}
	n := copy(p, chunk.Value)
	if n < len(chunk.Value) {
		a.buf = append([]byte(nil), chunk.Value[n:]...)
	}
	return n, nil
}

func strPairVecType() *ast.VecType {
	tok := &tokens.Token{Type: "builtin", Literal: "HeaderPairs"}
	return &ast.VecType{
		Token: tok,
		ElementType: &ast.VecLiteralType{
			Token:       tok,
			ElementType: []ast.TypeAsserter{ast.AStrType, ast.AStrType},
		},
	}
}

func httpHeaderToPairsNode(h http.Header) *ast.Vector {
	keys := make([]string, 0, len(h))
	for k := range h {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	tok := &tokens.Token{Type: tokens.LBRACKET, Literal: tokens.LBRACKET}
	pairType := &ast.VecLiteralType{
		Token:       tok,
		ElementType: []ast.TypeAsserter{ast.AStrType, ast.AStrType},
	}
	var pairs []ast.Node
	for _, k := range keys {
		for _, v := range h[k] {
			pairs = append(pairs, &ast.Vector{
				Token: tok,
				Value: []ast.Node{strNode(k), strNode(v)},
				Type:  pairType,
			})
		}
	}
	return &ast.Vector{
		Token: tok,
		Value: pairs,
		Type:  strPairVecType(),
	}
}

func applyPairsToHTTPHeader(dst http.Header, pairsNode ast.Node) error {
	vec, ok := pairsNode.(*ast.Vector)
	if !ok {
		return fmt.Errorf("expected header pairs Vec, got %s", ast.DescribeValueType(pairsNode))
	}
	for _, item := range vec.Value {
		pair, ok := item.(*ast.Vector)
		if !ok || len(pair.Value) != 2 {
			return fmt.Errorf("malformed header pair")
		}
		k, ok1 := pair.Value[0].(*ast.String)
		v, ok2 := pair.Value[1].(*ast.String)
		if !ok1 || !ok2 {
			return fmt.Errorf("header pair elements must be Str")
		}
		dst.Add(k.Value, v.Value)
	}
	return nil
}

func extractOptDuration(optNode ast.Node) (time.Duration, bool, error) {
	ev, ok := optNode.(*ast.EnumValue)
	if !ok || ev.Def != ast.OptionDef {
		return 0, false, fmt.Errorf("expected Option Int duration, got %s", ast.DescribeValueType(optNode))
	}
	if ev.Variant == "None" {
		return 0, false, nil
	}
	if ev.Variant == "Some" && len(ev.Args) == 1 {
		n, ok := ev.Args[0].(*ast.Number)
		if ok {
			return time.Duration(n.Value), true, nil
		}
	}
	return 0, false, fmt.Errorf("malformed Option Int duration")
}

func extractHTTPBodyHandle(node ast.Node, fnName string) (*httpBodyHandle, error) {
	hv, ok := node.(*ast.HandleValue)
	if !ok {
		return nil, &EvalError{Token: node.GetToken(), ErrorMsg: fmt.Sprintf("%s: expected HttpBody handle, got %s", fnName, ast.DescribeValueType(node))}
	}
	bh, ok := hv.Handle.(*httpBodyHandle)
	if !ok || bh == nil {
		return nil, &EvalError{Token: node.GetToken(), ErrorMsg: fmt.Sprintf("%s: invalid HttpBody handle", fnName)}
	}
	return bh, nil
}

func extractHTTPClientHandle(node ast.Node, fnName string) (*httpClientHandle, error) {
	hv, ok := node.(*ast.HandleValue)
	if !ok {
		return nil, &EvalError{Token: node.GetToken(), ErrorMsg: fmt.Sprintf("%s: expected Client handle, got %s", fnName, ast.DescribeValueType(node))}
	}
	ch, ok := hv.Handle.(*httpClientHandle)
	if !ok || ch == nil {
		return nil, &EvalError{Token: node.GetToken(), ErrorMsg: fmt.Sprintf("%s: invalid Client handle", fnName)}
	}
	return ch, nil
}

func httpBodyReadBuiltin(ctx context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("HttpBody.read: expected 2 arguments, got %d", len(args))
	}
	bh, err := extractHTTPBodyHandle(args[0], "HttpBody.read")
	if err != nil {
		return nil, err
	}
	maxNode, ok := args[1].(*ast.Number)
	if !ok {
		return nil, &EvalError{Token: args[1].GetToken(), ErrorMsg: fmt.Sprintf("HttpBody.read: expected Int, got %s", ast.DescribeValueType(args[1]))}
	}
	if maxNode.Value < 0 {
		return ast.ErrorValue(makeIoErrPair("invalid_input", "max_bytes must be >= 0")), nil
	}
	data, err := bh.Read(ctx, int(maxNode.Value))
	if err != nil {
		if errors.Is(err, ErrTaskCancelled) {
			return nil, ErrTaskCancelled
		}
		return ioErrorResult(err), nil
	}
	return ast.OkValue(ast.NewBytesOwned(data)), nil
}

func httpBodyCloseBuiltin(_ context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("HttpBody.close: expected 1 argument, got %d", len(args))
	}
	bh, err := extractHTTPBodyHandle(args[0], "HttpBody.close")
	if err != nil {
		return nil, err
	}
	if err := bh.Close(); err != nil {
		return ioErrorResult(err), nil
	}
	return ast.OkValue(ast.NilValue()), nil
}

func httpClientDefaultBuiltin(_ context.Context, _ []ast.Node, _ *ast.Environment) (ast.Node, error) {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	return ast.NewHandleValue("HttpClient", &httpClientHandle{client: &http.Client{Transport: tr}}), nil
}

// __http_client_new [opt_timeout_ns follow_redirects has_tls server_name opt_ca_pem insecure]
func httpClientNewBuiltin(_ context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 6 {
		return nil, fmt.Errorf("http.Client.new: expected 6 arguments, got %d", len(args))
	}
	timeout, hasTimeout, err := extractOptDuration(args[0])
	if err != nil {
		return nil, &EvalError{Token: args[0].GetToken(), ErrorMsg: err.Error()}
	}
	followNode, ok := args[1].(*ast.Boolean)
	if !ok {
		return nil, &EvalError{Token: args[1].GetToken(), ErrorMsg: "http.Client.new: expected Bool"}
	}
	hasTLSNode, ok := args[2].(*ast.Boolean)
	if !ok {
		return nil, &EvalError{Token: args[2].GetToken(), ErrorMsg: "http.Client.new: expected Bool"}
	}
	snNode, ok := args[3].(*ast.String)
	if !ok {
		return nil, &EvalError{Token: args[3].GetToken(), ErrorMsg: "http.Client.new: expected Str"}
	}
	insecNode, ok := args[5].(*ast.Boolean)
	if !ok {
		return nil, &EvalError{Token: args[5].GetToken(), ErrorMsg: "http.Client.new: expected Bool"}
	}

	tr := http.DefaultTransport.(*http.Transport).Clone()
	if hasTLSNode.Value {
		tlsCfg, cfgErr := buildTLSClientConfig("", snNode.Value, args[4], insecNode.Value)
		if cfgErr != "" {
			return ast.ErrorValue(makeIoErrPair("invalid_tls", cfgErr)), nil
		}
		tr.TLSClientConfig = tlsCfg
	}

	client := &http.Client{Transport: tr}
	if hasTimeout {
		client.Timeout = timeout
	}
	if !followNode.Value {
		client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}
	return ast.OkValue(ast.NewHandleValue("HttpClient", &httpClientHandle{client: client})), nil
}

// __http_client_send [client_handle method url header_pairs body_kind body_bytes read_fn]
// Returns (Result [status header_pairs body_handle] [err_tag err_msg]).
func httpClientSendBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	if len(args) != 7 {
		return nil, fmt.Errorf("http.Client.send: expected 7 arguments, got %d", len(args))
	}
	ch, err := extractHTTPClientHandle(args[0], "http.Client.send")
	if err != nil {
		return nil, err
	}
	methodNode, ok := args[1].(*ast.String)
	if !ok {
		return nil, &EvalError{Token: args[1].GetToken(), ErrorMsg: "http.Client.send: expected method Str"}
	}
	urlNode, ok := args[2].(*ast.String)
	if !ok {
		return nil, &EvalError{Token: args[2].GetToken(), ErrorMsg: "http.Client.send: expected url Str"}
	}
	bodyKindNode, ok := args[4].(*ast.String)
	if !ok {
		return nil, &EvalError{Token: args[4].GetToken(), ErrorMsg: "http.Client.send: expected body kind Str"}
	}
	bodyBytesNode, ok := args[5].(*ast.Bytes)
	if !ok {
		return nil, &EvalError{Token: args[5].GetToken(), ErrorMsg: "http.Client.send: expected body Bytes"}
	}

	if _, parseErr := url.ParseRequestURI(urlNode.Value); parseErr != nil {
		return ast.ErrorValue(makeIoErrPair("invalid_url", parseErr.Error())), nil
	}

	tc := TaskCtxFromContext(ctx)
	activeCtx := activeCtxFrom(ctx)
	if activeCtx.Err() != nil {
		return nil, ErrTaskCancelled
	}

	var bodyReader io.Reader
	switch bodyKindNode.Value {
	case "empty":
		bodyReader = nil
	case "bytes":
		bodyReader = bytes.NewReader(bodyBytesNode.Value)
	case "stream":
		bodyReader = &seroReadFnAdapter{readFn: args[6], env: env, tc: tc}
	default:
		return ast.ErrorValue(makeIoErrPair("request_failed", "unknown body kind: "+bodyKindNode.Value)), nil
	}

	req, err := http.NewRequestWithContext(activeCtx, methodNode.Value, urlNode.Value, bodyReader)
	if err != nil {
		return ast.ErrorValue(makeIoErrPair("invalid_url", err.Error())), nil
	}
	if err := applyPairsToHTTPHeader(req.Header, args[3]); err != nil {
		return ast.ErrorValue(makeIoErrPair("invalid_header", err.Error())), nil
	}

	resp, err := ch.client.Do(req)
	if err != nil {
		if activeCtx.Err() != nil {
			return nil, ErrTaskCancelled
		}
		return ast.ErrorValue(makeIoErrPair("request_failed", err.Error())), nil
	}

	tok := &tokens.Token{Type: tokens.LBRACKET, Literal: tokens.LBRACKET}
	hdrPairs := httpHeaderToPairsNode(resp.Header)
	bodyHandle := ast.NewHandleValue("HttpBody", &httpBodyHandle{rc: resp.Body})
	resTuple := &ast.Vector{
		Token: tok,
		Value: []ast.Node{intNode(int64(resp.StatusCode)), hdrPairs, bodyHandle},
		Type: &ast.VecLiteralType{
			Token:       tok,
			ElementType: []ast.TypeAsserter{ast.AIntType, strPairVecType(), ast.AHandleType},
		},
	}
	return ast.OkValue(resTuple), nil
}
