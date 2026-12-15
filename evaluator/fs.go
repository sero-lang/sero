package evaluator

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

type fsFileHandle struct {
	mu     sync.Mutex
	f      *os.File
	closed bool
}

func (h *fsFileHandle) Read(maxBytes int) ([]byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.f == nil {
		return nil, os.ErrClosed
	}
	if maxBytes == 0 {
		return nil, nil
	}
	buf := make([]byte, maxBytes)
	n, err := h.f.Read(buf)
	if n > 0 {
		// Honor Reader contract: return available bytes before surfacing EOF on next call.
		if err == nil || errors.Is(err, io.EOF) {
			return buf[:n], nil
		}
		return nil, err
	}
	if errors.Is(err, io.EOF) {
		return nil, nil
	}
	return nil, err
}

func (h *fsFileHandle) Write(data []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.f == nil {
		return 0, os.ErrClosed
	}
	return h.f.Write(data)
}

func (h *fsFileHandle) Close() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil
	}
	h.closed = true
	if h.f == nil {
		return nil
	}
	return h.f.Close()
}

func init() {
	RegisterNativeModulePreloader("core/fs", preloadCoreFS)
}

func preloadCoreFS(modEnv *ast.Environment) error {
	modEnv.Set("__Handle", ast.AHandleType)
	errPair := ioErrPairType()
	statTuple := &ast.VecLiteralType{
		Token:       &tokens.Token{Type: "builtin", Literal: "StatTuple"},
		ElementType: []ast.TypeAsserter{ast.AIntType, ast.AIntType, ast.AIntType, ast.ABoolType},
	}

	reg := func(name string, args []ast.TypeAsserter, ret ast.TypeAsserter, fn ast.BuiltInFn) error {
		t := &tokens.Token{Type: "builtin", Literal: name}
		_, err := modEnv.Set(name, &ast.BuiltIn{
			Token:  t,
			EvalFn: fn,
			Type: &ast.FnType{
				Token:      t,
				Args:       args,
				ReturnType: ret,
			},
		})
		return err
	}

	if err := reg("__fs_read_bytes", []ast.TypeAsserter{ast.AStrType}, ast.ResultOf(ast.ABytesType, errPair), fsReadBytesBuiltin); err != nil {
		return err
	}
	if err := reg("__fs_write_bytes", []ast.TypeAsserter{ast.AStrType, ast.ABytesType}, ast.ResultOf(ast.ANilType, errPair), fsWriteBytesBuiltin); err != nil {
		return err
	}
	if err := reg("__fs_exists", []ast.TypeAsserter{ast.AStrType}, ast.ABoolType, fsExistsBuiltin); err != nil {
		return err
	}
	if err := reg("__fs_stat", []ast.TypeAsserter{ast.AStrType}, ast.ResultOf(statTuple, errPair), fsStatBuiltin); err != nil {
		return err
	}
	if err := reg("__fs_open", []ast.TypeAsserter{ast.AStrType}, ast.ResultOf(ast.AHandleType, errPair), fsOpenBuiltin); err != nil {
		return err
	}
	if err := reg("__fs_create", []ast.TypeAsserter{ast.AStrType}, ast.ResultOf(ast.AHandleType, errPair), fsCreateBuiltin); err != nil {
		return err
	}
	if err := reg("__fs_file_read", []ast.TypeAsserter{ast.AHandleType, ast.AIntType}, ast.ResultOf(ast.ABytesType, errPair), fsFileReadBuiltin); err != nil {
		return err
	}
	if err := reg("__fs_file_write", []ast.TypeAsserter{ast.AHandleType, ast.ABytesType}, ast.ResultOf(ast.AIntType, errPair), fsFileWriteBuiltin); err != nil {
		return err
	}
	if err := reg("__fs_file_close", []ast.TypeAsserter{ast.AHandleType}, ast.ResultOf(ast.ANilType, errPair), fsFileCloseBuiltin); err != nil {
		return err
	}
	return nil
}

func extractFileHandle(node ast.Node, fnName string) (*fsFileHandle, error) {
	hv, ok := node.(*ast.HandleValue)
	if !ok {
		return nil, &EvalError{Token: node.GetToken(), ErrorMsg: fmt.Sprintf("%s: expected File handle, got %s", fnName, ast.DescribeValueType(node))}
	}
	fh, ok := hv.Handle.(*fsFileHandle)
	if !ok || fh == nil {
		return nil, &EvalError{Token: node.GetToken(), ErrorMsg: fmt.Sprintf("%s: invalid File handle", fnName)}
	}
	return fh, nil
}

func fsReadBytesBuiltin(l *ast.List) (ast.Node, error) {
	arg := ast.Car(l)
	pathNode, ok := arg.(*ast.String)
	if !ok {
		return nil, &EvalError{Token: arg.GetToken(), ErrorMsg: fmt.Sprintf("fs.read_bytes: expected Str, got %s", ast.DescribeValueType(arg))}
	}
	data, err := os.ReadFile(pathNode.Value)
	if err != nil {
		return ioErrorResult(err), nil
	}
	return ast.OkValue(ast.NewBytesOwned(data)), nil
}

func fsWriteBytesBuiltin(l *ast.List) (ast.Node, error) {
	if len(l.Value) != 2 {
		return nil, fmt.Errorf("fs.write_bytes: expected 2 arguments, got %d", len(l.Value))
	}
	pathNode, ok := l.Value[0].(*ast.String)
	if !ok {
		return nil, &EvalError{Token: l.Value[0].GetToken(), ErrorMsg: fmt.Sprintf("fs.write_bytes: expected Str, got %s", ast.DescribeValueType(l.Value[0]))}
	}
	dataNode, ok := l.Value[1].(*ast.Bytes)
	if !ok {
		return nil, &EvalError{Token: l.Value[1].GetToken(), ErrorMsg: fmt.Sprintf("fs.write_bytes: expected Bytes, got %s", ast.DescribeValueType(l.Value[1]))}
	}
	if err := os.WriteFile(pathNode.Value, dataNode.Value, 0o644); err != nil {
		return ioErrorResult(err), nil
	}
	return ast.OkValue(ast.NilValue()), nil
}

func fsExistsBuiltin(l *ast.List) (ast.Node, error) {
	arg := ast.Car(l)
	pathNode, ok := arg.(*ast.String)
	if !ok {
		return nil, &EvalError{Token: arg.GetToken(), ErrorMsg: fmt.Sprintf("fs.exists?: expected Str, got %s", ast.DescribeValueType(arg))}
	}
	_, err := os.Stat(pathNode.Value)
	return boolNode(err == nil), nil
}

func fsStatBuiltin(l *ast.List) (ast.Node, error) {
	arg := ast.Car(l)
	pathNode, ok := arg.(*ast.String)
	if !ok {
		return nil, &EvalError{Token: arg.GetToken(), ErrorMsg: fmt.Sprintf("fs.stat: expected Str, got %s", ast.DescribeValueType(arg))}
	}
	info, err := os.Stat(pathNode.Value)
	if err != nil {
		return ioErrorResult(err), nil
	}
	mt := info.ModTime().UTC()
	tok := &tokens.Token{Type: tokens.LBRACKET, Literal: tokens.LBRACKET}
	vec := &ast.Vector{
		Token: tok,
		Value: []ast.Node{
			intNode(info.Size()),
			intNode(mt.Unix()),
			intNode(int64(mt.Nanosecond())),
			boolNode(info.IsDir()),
		},
		Type: &ast.VecLiteralType{
			Token:       tok,
			ElementType: []ast.TypeAsserter{ast.AIntType, ast.AIntType, ast.AIntType, ast.ABoolType},
		},
	}
	return ast.OkValue(vec), nil
}

func fsOpenBuiltin(l *ast.List) (ast.Node, error) {
	arg := ast.Car(l)
	pathNode, ok := arg.(*ast.String)
	if !ok {
		return nil, &EvalError{Token: arg.GetToken(), ErrorMsg: fmt.Sprintf("fs.open: expected Str, got %s", ast.DescribeValueType(arg))}
	}
	f, err := os.Open(pathNode.Value)
	if err != nil {
		return ioErrorResult(err), nil
	}
	return ast.OkValue(ast.NewHandleValue("File", &fsFileHandle{f: f})), nil
}

func fsCreateBuiltin(l *ast.List) (ast.Node, error) {
	arg := ast.Car(l)
	pathNode, ok := arg.(*ast.String)
	if !ok {
		return nil, &EvalError{Token: arg.GetToken(), ErrorMsg: fmt.Sprintf("fs.create: expected Str, got %s", ast.DescribeValueType(arg))}
	}
	f, err := os.Create(pathNode.Value)
	if err != nil {
		return ioErrorResult(err), nil
	}
	return ast.OkValue(ast.NewHandleValue("File", &fsFileHandle{f: f})), nil
}

func fsFileReadBuiltin(l *ast.List) (ast.Node, error) {
	if len(l.Value) != 2 {
		return nil, fmt.Errorf("File.read: expected 2 arguments, got %d", len(l.Value))
	}
	fh, err := extractFileHandle(l.Value[0], "File.read")
	if err != nil {
		return nil, err
	}
	maxNode, ok := l.Value[1].(*ast.Number)
	if !ok {
		return nil, &EvalError{Token: l.Value[1].GetToken(), ErrorMsg: fmt.Sprintf("File.read: expected Int, got %s", ast.DescribeValueType(l.Value[1]))}
	}
	if maxNode.Value < 0 {
		return ast.ErrorValue(makeIoErrPair("invalid_input", "max_bytes must be >= 0")), nil
	}
	data, err := fh.Read(int(maxNode.Value))
	if err != nil {
		return ioErrorResult(err), nil
	}
	return ast.OkValue(ast.NewBytesOwned(data)), nil
}

func fsFileWriteBuiltin(l *ast.List) (ast.Node, error) {
	if len(l.Value) != 2 {
		return nil, fmt.Errorf("File.write: expected 2 arguments, got %d", len(l.Value))
	}
	fh, err := extractFileHandle(l.Value[0], "File.write")
	if err != nil {
		return nil, err
	}
	dataNode, ok := l.Value[1].(*ast.Bytes)
	if !ok {
		return nil, &EvalError{Token: l.Value[1].GetToken(), ErrorMsg: fmt.Sprintf("File.write: expected Bytes, got %s", ast.DescribeValueType(l.Value[1]))}
	}
	n, err := fh.Write(dataNode.Value)
	if err != nil {
		return ioErrorResult(err), nil
	}
	return ast.OkValue(intNode(int64(n))), nil
}

func fsFileCloseBuiltin(l *ast.List) (ast.Node, error) {
	fh, err := extractFileHandle(ast.Car(l), "File.close")
	if err != nil {
		return nil, err
	}
	if err := fh.Close(); err != nil {
		return ioErrorResult(err), nil
	}
	return ast.OkValue(ast.NilValue()), nil
}

func kwNode(name string) *ast.Keyword {
	return &ast.Keyword{
		Token: &tokens.Token{Type: tokens.KEYWORD, Literal: name},
		Value: name,
		Type:  ast.AKeywordType,
	}
}
