package evaluator

import (
	"fmt"

	"github.com/sero-lang/sero/ast"
)

func boolNotBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	b, ok := args[0].(*ast.Boolean)
	if !ok {
		return nil, fmt.Errorf("Bool.not: expected Bool, got %s", ast.DescribeValueType(args[0]))
	}
	return boolNode(!b.Value), nil
}

func builtinBoolHandlers() *ast.BuiltinBoolHandlers {
	return &ast.BuiltinBoolHandlers{
		Not: boolNotBuiltin,
	}
}
