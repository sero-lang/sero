package evaluator

import (
	"fmt"

	"github.com/sero-lang/sero/ast"
)

func requireIntPair(method string, args []ast.Node) (int64, int64, error) {
	a, ok := args[0].(*ast.Number)
	if !ok {
		return 0, 0, fmt.Errorf("Int.%s: argument 1: expected Int, got %s", method, ast.DescribeValueType(args[0]))
	}
	b, ok := args[1].(*ast.Number)
	if !ok {
		return 0, 0, fmt.Errorf("Int.%s: argument 2: expected Int, got %s", method, ast.DescribeValueType(args[1]))
	}
	return a.Value, b.Value, nil
}

func requireIntSingle(method string, args []ast.Node) (int64, error) {
	a, ok := args[0].(*ast.Number)
	if !ok {
		return 0, fmt.Errorf("Int.%s: argument 1: expected Int, got %s", method, ast.DescribeValueType(args[0]))
	}
	return a.Value, nil
}

func intAddBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, b, err := requireIntPair("+", args)
	if err != nil {
		return nil, err
	}
	return intNode(a + b), nil
}

func intSubBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, b, err := requireIntPair("-", args)
	if err != nil {
		return nil, err
	}
	return intNode(a - b), nil
}

func intMulBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, b, err := requireIntPair("*", args)
	if err != nil {
		return nil, err
	}
	return intNode(a * b), nil
}

func intQuotBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, b, err := requireIntPair("quot", args)
	if err != nil {
		return nil, err
	}
	if b == 0 {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(intNode(a / b)), nil
}

func intRemBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, b, err := requireIntPair("rem", args)
	if err != nil {
		return nil, err
	}
	if b == 0 {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(intNode(a % b)), nil
}

func intModBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, b, err := requireIntPair("mod", args)
	if err != nil {
		return nil, err
	}
	if b == 0 {
		return ast.NoneValue(), nil
	}
	r := a % b
	if r != 0 && (r < 0) != (b < 0) {
		r += b
	}
	return ast.SomeValue(intNode(r)), nil
}

func intLtBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, b, err := requireIntPair("<", args)
	if err != nil {
		return nil, err
	}
	return boolNode(a < b), nil
}

func intLteBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, b, err := requireIntPair("<=", args)
	if err != nil {
		return nil, err
	}
	return boolNode(a <= b), nil
}

func intGtBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, b, err := requireIntPair(">", args)
	if err != nil {
		return nil, err
	}
	return boolNode(a > b), nil
}

func intGteBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, b, err := requireIntPair(">=", args)
	if err != nil {
		return nil, err
	}
	return boolNode(a >= b), nil
}

func intAbsBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, err := requireIntSingle("abs", args)
	if err != nil {
		return nil, err
	}
	if a < 0 {
		a = -a
	}
	return intNode(a), nil
}

func intNegBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, err := requireIntSingle("neg", args)
	if err != nil {
		return nil, err
	}
	return intNode(-a), nil
}

func intToFloatBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, err := requireIntSingle("to_float", args)
	if err != nil {
		return nil, err
	}
	return floatNode(float64(a)), nil
}

func builtinIntHandlers() *ast.BuiltinIntHandlers {
	return &ast.BuiltinIntHandlers{
		Add:     intAddBuiltin,
		Sub:     intSubBuiltin,
		Mul:     intMulBuiltin,
		Quot:    intQuotBuiltin,
		Rem:     intRemBuiltin,
		Mod:     intModBuiltin,
		Lt:      intLtBuiltin,
		Lte:     intLteBuiltin,
		Gt:      intGtBuiltin,
		Gte:     intGteBuiltin,
		Abs:     intAbsBuiltin,
		Neg:     intNegBuiltin,
		ToFloat: intToFloatBuiltin,
	}
}
