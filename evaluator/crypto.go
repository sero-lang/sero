package evaluator

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"io"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

func init() {
	RegisterNativeModulePreloader("core/crypto", preloadCoreCrypto)
}

func preloadCoreCrypto(modEnv *ast.Environment) error {
	reg := func(name string, args []ast.TypeAsserter, ret ast.TypeAsserter, fn func(*ast.List) (ast.Node, error)) error {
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

	if err := reg("__crypto_random_bytes", []ast.TypeAsserter{ast.AIntType}, ast.ResultOf(ast.ABytesType, ast.AStrType), cryptoRandomBytesBuiltin); err != nil {
		return err
	}
	if err := reg("__crypto_sha256", []ast.TypeAsserter{ast.ABytesType}, ast.ABytesType, cryptoSHA256Builtin); err != nil {
		return err
	}
	if err := reg("__crypto_sha1", []ast.TypeAsserter{ast.ABytesType}, ast.ABytesType, cryptoSHA1Builtin); err != nil {
		return err
	}
	if err := reg("__crypto_hmac_sha256", []ast.TypeAsserter{ast.ABytesType, ast.ABytesType}, ast.ABytesType, cryptoHMACSHA256Builtin); err != nil {
		return err
	}
	if err := reg("__crypto_constant_time_eq", []ast.TypeAsserter{ast.ABytesType, ast.ABytesType}, ast.ABoolType, cryptoConstantTimeEqBuiltin); err != nil {
		return err
	}
	return nil
}

func extractBytesArg(l *ast.List, idx int, fnName string) (*ast.Bytes, error) {
	if idx >= len(l.Value) {
		return nil, fmt.Errorf("%s: missing argument %d", fnName, idx+1)
	}
	b, ok := l.Value[idx].(*ast.Bytes)
	if !ok {
		return nil, &EvalError{Token: l.Value[idx].GetToken(), ErrorMsg: fmt.Sprintf("%s: expected Bytes, got %s", fnName, ast.DescribeValueType(l.Value[idx]))}
	}
	return b, nil
}

func cryptoRandomBytesBuiltin(l *ast.List) (ast.Node, error) {
	n, err := extractIntArg(l, 0, "__crypto_random_bytes")
	if err != nil {
		return nil, err
	}
	if n < 0 {
		return ast.ErrorValue(strNode(fmt.Sprintf("invalid length: %d", n))), nil
	}
	if n == 0 {
		return ast.OkValue(ast.NewBytesOwned(nil)), nil
	}
	buf := make([]byte, int(n))
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return ast.ErrorValue(strNode(err.Error())), nil
	}
	return ast.OkValue(ast.NewBytesOwned(buf)), nil
}

func cryptoSHA256Builtin(l *ast.List) (ast.Node, error) {
	b, err := extractBytesArg(l, 0, "__crypto_sha256")
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b.Value)
	out := make([]byte, len(sum))
	copy(out, sum[:])
	return ast.NewBytesOwned(out), nil
}

func cryptoSHA1Builtin(l *ast.List) (ast.Node, error) {
	b, err := extractBytesArg(l, 0, "__crypto_sha1")
	if err != nil {
		return nil, err
	}
	sum := sha1.Sum(b.Value)
	out := make([]byte, len(sum))
	copy(out, sum[:])
	return ast.NewBytesOwned(out), nil
}

func cryptoHMACSHA256Builtin(l *ast.List) (ast.Node, error) {
	key, err := extractBytesArg(l, 0, "__crypto_hmac_sha256")
	if err != nil {
		return nil, err
	}
	data, err := extractBytesArg(l, 1, "__crypto_hmac_sha256")
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, key.Value)
	mac.Write(data.Value)
	return ast.NewBytesOwned(mac.Sum(nil)), nil
}

func cryptoConstantTimeEqBuiltin(l *ast.List) (ast.Node, error) {
	a, err := extractBytesArg(l, 0, "__crypto_constant_time_eq")
	if err != nil {
		return nil, err
	}
	b, err := extractBytesArg(l, 1, "__crypto_constant_time_eq")
	if err != nil {
		return nil, err
	}
	return boolNode(subtle.ConstantTimeCompare(a.Value, b.Value) == 1), nil
}
