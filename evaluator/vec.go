package evaluator

import (
	"fmt"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

func vecLenBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	vec, ok := args[0].(*ast.Vector)
	if !ok {
		return nil, fmt.Errorf("Vec.len: expected Vec, got %s", ast.DescribeValueType(args[0]))
	}
	return &ast.Number{
		Token: &tokens.Token{Type: tokens.INT},
		Value: int64(len(vec.Value)),
		Type:  ast.AIntType,
	}, nil
}

func vecGetBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	vec, ok := args[0].(*ast.Vector)
	if !ok {
		return nil, fmt.Errorf("Vec.get: expected Vec, got %s", ast.DescribeValueType(args[0]))
	}
	idx, ok := args[1].(*ast.Number)
	if !ok {
		return nil, fmt.Errorf("Vec.get: expected Int index, got %s", ast.DescribeValueType(args[1]))
	}
	if idx.Value < 0 || idx.Value >= int64(len(vec.Value)) {
		return &ast.Nil{Token: &tokens.Token{Type: tokens.NIL, Literal: tokens.NIL}, Type: ast.ANilType}, nil
	}
	return vec.Value[int(idx.Value)], nil
}

func vecSetBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	vec, ok := args[0].(*ast.Vector)
	if !ok {
		return nil, fmt.Errorf("Vec.set: expected Vec, got %s", ast.DescribeValueType(args[0]))
	}
	idx, ok := args[1].(*ast.Number)
	if !ok {
		return nil, fmt.Errorf("Vec.set: expected Int index, got %s", ast.DescribeValueType(args[1]))
	}
	if idx.Value < 0 || idx.Value >= int64(len(vec.Value)) {
		return &ast.Nil{Token: &tokens.Token{Type: tokens.NIL, Literal: tokens.NIL}, Type: ast.ANilType}, nil
	}
	next := make([]ast.Node, len(vec.Value))
	copy(next, vec.Value)
	next[int(idx.Value)] = args[2]
	return &ast.Vector{
		Token: vec.Token,
		Value: next,
		Type:  ast.AVecType,
	}, nil
}

func vecPushBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	vec, ok := args[0].(*ast.Vector)
	if !ok {
		return nil, fmt.Errorf("Vec.push: expected Vec, got %s", ast.DescribeValueType(args[0]))
	}
	next := make([]ast.Node, len(vec.Value)+1)
	copy(next, vec.Value)
	next[len(vec.Value)] = args[1]
	return &ast.Vector{
		Token: vec.Token,
		Value: next,
		Type:  ast.AVecType,
	}, nil
}

func builtinVecHandlers() *ast.BuiltinVecHandlers {
	return &ast.BuiltinVecHandlers{
		Len:  vecLenBuiltin,
		Get:  vecGetBuiltin,
		Set:  vecSetBuiltin,
		Push: vecPushBuiltin,
	}
}
