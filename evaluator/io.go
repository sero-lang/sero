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
