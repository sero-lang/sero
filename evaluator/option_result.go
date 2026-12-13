package evaluator

import (
	"context"
	"fmt"

	"github.com/sero-lang/sero/ast"
)

func builtinOptionHandlers() *ast.BuiltinOptionHandlers {
	return &ast.BuiltinOptionHandlers{
		Some:     optionIsSomeBuiltin,
		None:     optionIsNoneBuiltin,
		UnwrapOr: optionUnwrapOrBuiltin,
		Map:      optionMapBuiltin,
		AndThen:  optionAndThenBuiltin,
		OkOr:     optionOkOrBuiltin,
	}
}

func builtinResultHandlers() *ast.BuiltinResultHandlers {
	return &ast.BuiltinResultHandlers{
		Ok:       resultIsOkBuiltin,
		Error:    resultIsErrorBuiltin,
		UnwrapOr: resultUnwrapOrBuiltin,
		Map:      resultMapBuiltin,
		AndThen:  resultAndThenBuiltin,
		MapErr:   resultMapErrBuiltin,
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

func optionMapBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("Option.map: expected 2 arguments, got %d", len(args))
	}
	ev, ok := args[0].(*ast.EnumValue)
	if !ok || ev.Def != ast.OptionDef {
		return nil, fmt.Errorf("Option.map: expected Option, got %s", ast.DescribeValueType(args[0]))
	}
	if ev.Variant == "None" {
		return ev, nil
	}
	if ev.Variant != "Some" || len(ev.Args) != 1 {
		return nil, fmt.Errorf("Option.map: malformed Option value")
	}
	mapped, err := applyCallable(args[1], []ast.Node{ev.Args[0]}, args[1].GetToken(), env, TaskCtxFromContext(ctx))
	if err != nil {
		return nil, err
	}
	return ast.SomeValue(mapped), nil
}

func optionAndThenBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("Option.and_then: expected 2 arguments, got %d", len(args))
	}
	ev, ok := args[0].(*ast.EnumValue)
	if !ok || ev.Def != ast.OptionDef {
		return nil, fmt.Errorf("Option.and_then: expected Option, got %s", ast.DescribeValueType(args[0]))
	}
	if ev.Variant == "None" {
		return ev, nil
	}
	if ev.Variant != "Some" || len(ev.Args) != 1 {
		return nil, fmt.Errorf("Option.and_then: malformed Option value")
	}
	return applyCallable(args[1], []ast.Node{ev.Args[0]}, args[1].GetToken(), env, TaskCtxFromContext(ctx))
}

func optionOkOrBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("Option.ok_or: expected 2 arguments, got %d", len(args))
	}
	ev, ok := args[0].(*ast.EnumValue)
	if !ok || ev.Def != ast.OptionDef {
		return nil, fmt.Errorf("Option.ok_or: expected Option, got %s", ast.DescribeValueType(args[0]))
	}
	if ev.Variant == "Some" && len(ev.Args) == 1 {
		return ast.OkValue(ev.Args[0]), nil
	}
	return ast.ErrorValue(args[1]), nil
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

func resultMapBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("Result.map: expected 2 arguments, got %d", len(args))
	}
	ev, ok := args[0].(*ast.EnumValue)
	if !ok || ev.Def != ast.ResultDef {
		return nil, fmt.Errorf("Result.map: expected Result, got %s", ast.DescribeValueType(args[0]))
	}
	if ev.Variant == "Error" {
		return ev, nil
	}
	if ev.Variant != "Ok" || len(ev.Args) != 1 {
		return nil, fmt.Errorf("Result.map: malformed Result value")
	}
	mapped, err := applyCallable(args[1], []ast.Node{ev.Args[0]}, args[1].GetToken(), env, TaskCtxFromContext(ctx))
	if err != nil {
		return nil, err
	}
	return ast.OkValue(mapped), nil
}

func resultAndThenBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("Result.and_then: expected 2 arguments, got %d", len(args))
	}
	ev, ok := args[0].(*ast.EnumValue)
	if !ok || ev.Def != ast.ResultDef {
		return nil, fmt.Errorf("Result.and_then: expected Result, got %s", ast.DescribeValueType(args[0]))
	}
	if ev.Variant == "Error" {
		return ev, nil
	}
	if ev.Variant != "Ok" || len(ev.Args) != 1 {
		return nil, fmt.Errorf("Result.and_then: malformed Result value")
	}
	return applyCallable(args[1], []ast.Node{ev.Args[0]}, args[1].GetToken(), env, TaskCtxFromContext(ctx))
}

func resultMapErrBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("Result.map_err: expected 2 arguments, got %d", len(args))
	}
	ev, ok := args[0].(*ast.EnumValue)
	if !ok || ev.Def != ast.ResultDef {
		return nil, fmt.Errorf("Result.map_err: expected Result, got %s", ast.DescribeValueType(args[0]))
	}
	if ev.Variant == "Ok" {
		return ev, nil
	}
	if ev.Variant != "Error" || len(ev.Args) != 1 {
		return nil, fmt.Errorf("Result.map_err: malformed Result value")
	}
	mapped, err := applyCallable(args[1], []ast.Node{ev.Args[0]}, args[1].GetToken(), env, TaskCtxFromContext(ctx))
	if err != nil {
		return nil, err
	}
	return ast.ErrorValue(mapped), nil
}
