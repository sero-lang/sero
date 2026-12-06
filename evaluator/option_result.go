package evaluator

import (
	"fmt"

	"github.com/sero-lang/lm/ast"
)

func builtinOptionHandlers() *ast.BuiltinOptionHandlers {
	return &ast.BuiltinOptionHandlers{
		Some:     optionIsSomeBuiltin,
		None:     optionIsNoneBuiltin,
		UnwrapOr: optionUnwrapOrBuiltin,
	}
}

func builtinResultHandlers() *ast.BuiltinResultHandlers {
	return &ast.BuiltinResultHandlers{
		Ok:       resultIsOkBuiltin,
		Error:    resultIsErrorBuiltin,
		UnwrapOr: resultUnwrapOrBuiltin,
	}
}

func optionIsSomeBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("Option.some?: expected 1 argument, got %d", len(args))
	}
	ev, ok := args[0].(*ast.EnumValue)
	if !ok || ev.Def != ast.OptionDef {
		return nil, fmt.Errorf("Option.some?: expected Option, got %s", ast.DescribeValueType(args[0]))
	}
	return boolNode(ev.Variant == "Some"), nil
}

func optionIsNoneBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("Option.none?: expected 1 argument, got %d", len(args))
	}
	ev, ok := args[0].(*ast.EnumValue)
	if !ok || ev.Def != ast.OptionDef {
		return nil, fmt.Errorf("Option.none?: expected Option, got %s", ast.DescribeValueType(args[0]))
	}
	return boolNode(ev.Variant == "None"), nil
}

func optionUnwrapOrBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("Option.unwrap_or: expected 2 arguments, got %d", len(args))
	}
	ev, ok := args[0].(*ast.EnumValue)
	if !ok || ev.Def != ast.OptionDef {
		return nil, fmt.Errorf("Option.unwrap_or: expected Option, got %s", ast.DescribeValueType(args[0]))
	}
	if ev.Variant == "Some" && len(ev.Args) == 1 {
		return ev.Args[0], nil
	}
	return args[1], nil
}

func resultIsOkBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("Result.ok?: expected 1 argument, got %d", len(args))
	}
	ev, ok := args[0].(*ast.EnumValue)
	if !ok || ev.Def != ast.ResultDef {
		return nil, fmt.Errorf("Result.ok?: expected Result, got %s", ast.DescribeValueType(args[0]))
	}
	return boolNode(ev.Variant == "Ok"), nil
}

func resultIsErrorBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("Result.error?: expected 1 argument, got %d", len(args))
	}
	ev, ok := args[0].(*ast.EnumValue)
	if !ok || ev.Def != ast.ResultDef {
		return nil, fmt.Errorf("Result.error?: expected Result, got %s", ast.DescribeValueType(args[0]))
	}
	return boolNode(ev.Variant == "Error"), nil
}

func resultUnwrapOrBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("Result.unwrap_or: expected 2 arguments, got %d", len(args))
	}
	ev, ok := args[0].(*ast.EnumValue)
	if !ok || ev.Def != ast.ResultDef {
		return nil, fmt.Errorf("Result.unwrap_or: expected Result, got %s", ast.DescribeValueType(args[0]))
	}
	if ev.Variant == "Ok" && len(ev.Args) == 1 {
		return ev.Args[0], nil
	}
	return args[1], nil
}
