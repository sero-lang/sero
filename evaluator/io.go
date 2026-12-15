package evaluator

import (
	"fmt"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

func init() {
	RegisterNativeModulePreloader("core/io", preloadCoreIO)
}

func preloadCoreIO(modEnv *ast.Environment) error {
	sig := func(name string) *ast.FnType {
		return &ast.FnType{
			Token:      &tokens.Token{Type: "builtin", Literal: name},
			Args:       []ast.TypeAsserter{ast.AStrType},
			ReturnType: ast.ANilType,
		}
	}
	register := func(name string, fn ast.BuiltInFn) {
		modEnv.Set(name, &ast.BuiltIn{
			Token:  &tokens.Token{Type: "builtin", Literal: name},
			EvalFn: fn,
			Type:   sig(name),
		})
	}
	register("__io_print", ioPrintBuiltin)
	register("__io_println", ioPrintlnBuiltin)
	register("__io_eprint", ioEprintBuiltin)
	register("__io_eprintln", ioEprintlnBuiltin)

	concatTok := &tokens.Token{Type: "builtin", Literal: "__io_concat_bytes"}
	modEnv.Set("__io_concat_bytes", &ast.BuiltIn{
		Token:  concatTok,
		EvalFn: ioConcatBytesBuiltin,
		Type: &ast.FnType{
			Token: concatTok,
			Args: []ast.TypeAsserter{
				&ast.VecType{Token: concatTok, ElementType: ast.ABytesType},
			},
			ReturnType: ast.ABytesType,
		},
	})
	return nil
}

func ioPrintBuiltin(l *ast.List) (ast.Node, error) {
	arg := ast.Car(l)
	s, ok := arg.(*ast.String)
	if !ok {
		return nil, &EvalError{Token: arg.GetToken(), ErrorMsg: fmt.Sprintf("io.print: expected Str, got %s", ast.DescribeValueType(arg))}
	}
	fmt.Fprint(currentStdout(), s.Value)
	return nilNode(), nil
}

func ioPrintlnBuiltin(l *ast.List) (ast.Node, error) {
	arg := ast.Car(l)
	s, ok := arg.(*ast.String)
	if !ok {
		return nil, &EvalError{Token: arg.GetToken(), ErrorMsg: fmt.Sprintf("io.println: expected Str, got %s", ast.DescribeValueType(arg))}
	}
	fmt.Fprintln(currentStdout(), s.Value)
	return nilNode(), nil
}

func ioEprintBuiltin(l *ast.List) (ast.Node, error) {
	arg := ast.Car(l)
	s, ok := arg.(*ast.String)
	if !ok {
		return nil, &EvalError{Token: arg.GetToken(), ErrorMsg: fmt.Sprintf("io.eprint: expected Str, got %s", ast.DescribeValueType(arg))}
	}
	fmt.Fprint(currentStderr(), s.Value)
	return nilNode(), nil
}

func ioEprintlnBuiltin(l *ast.List) (ast.Node, error) {
	arg := ast.Car(l)
	s, ok := arg.(*ast.String)
	if !ok {
		return nil, &EvalError{Token: arg.GetToken(), ErrorMsg: fmt.Sprintf("io.eprintln: expected Str, got %s", ast.DescribeValueType(arg))}
	}
	fmt.Fprintln(currentStderr(), s.Value)
	return nilNode(), nil
}

func ioConcatBytesBuiltin(l *ast.List) (ast.Node, error) {
	arg := ast.Car(l)
	vec, ok := arg.(*ast.Vector)
	if !ok {
		return nil, &EvalError{Token: arg.GetToken(), ErrorMsg: fmt.Sprintf("io.__io_concat_bytes: expected (Vec Bytes), got %s", ast.DescribeValueType(arg))}
	}
	total := 0
	for _, el := range vec.Value {
		b, ok := el.(*ast.Bytes)
		if !ok {
			return nil, &EvalError{Token: el.GetToken(), ErrorMsg: fmt.Sprintf("io.__io_concat_bytes: expected Bytes element, got %s", ast.DescribeValueType(el))}
		}
		total += len(b.Value)
	}
	if total == 0 {
		return ast.NewBytesOwned(nil), nil
	}
	out := make([]byte, total)
	off := 0
	for _, el := range vec.Value {
		b := el.(*ast.Bytes)
		copy(out[off:], b.Value)
		off += len(b.Value)
	}
	return ast.NewBytesOwned(out), nil
}
