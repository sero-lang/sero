package evaluator

import (
	"fmt"
	"strings"

	"github.com/sero-lang/sero/ast"
)

func symbolNameBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	sym, ok := args[0].(*ast.Symbol)
	if !ok {
		return nil, fmt.Errorf("Symbol.name: expected Symbol, got %s", ast.DescribeValueType(args[0]))
	}
	name := sym.Value
	if name == "" && sym.Token != nil {
		name = sym.Token.Literal
	}
	return strNode(name), nil
}

func keywordNameBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	kw, ok := args[0].(*ast.Keyword)
	if !ok {
		return nil, fmt.Errorf("Keyword.name: expected Keyword, got %s", ast.DescribeValueType(args[0]))
	}
	raw := kw.Value
	if raw == "" && kw.Token != nil {
		raw = kw.Token.Literal
	}
	return strNode(strings.TrimPrefix(raw, ":")), nil
}

func builtinSymbolHandlers() *ast.BuiltinSymbolHandlers {
	return &ast.BuiltinSymbolHandlers{
		Name: symbolNameBuiltin,
	}
}

func builtinKeywordHandlers() *ast.BuiltinKeywordHandlers {
	return &ast.BuiltinKeywordHandlers{
		Name: keywordNameBuiltin,
	}
}
