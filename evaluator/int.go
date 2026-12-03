package evaluator

import (
	"fmt"

	"github.com/sero-lang/lm/ast"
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

func builtinIntHandlers() *ast.BuiltinIntHandlers {
	return &ast.BuiltinIntHandlers{
		Add: intAddBuiltin,
		Sub: intSubBuiltin,
		Lt:  intLtBuiltin,
		Lte: intLteBuiltin,
		Gt:  intGtBuiltin,
		Gte: intGteBuiltin,
	}
}
