package evaluator

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

func floatNode(val float64) *ast.Float {
	return &ast.Float{
		Token: &tokens.Token{Type: tokens.FLOAT, Literal: ast.FormatFloat(val)},
		Value: val,
		Type:  ast.AFloatType,
	}
}

func requireFloatPair(method string, args []ast.Node) (float64, float64, error) {
	a, ok := args[0].(*ast.Float)
	if !ok {
		return 0, 0, fmt.Errorf("Float.%s: argument 1: expected Float, got %s", method, ast.DescribeValueType(args[0]))
	}
	b, ok := args[1].(*ast.Float)
	if !ok {
		return 0, 0, fmt.Errorf("Float.%s: argument 2: expected Float, got %s", method, ast.DescribeValueType(args[1]))
	}
	return a.Value, b.Value, nil
}

func requireFloatSingle(method string, args []ast.Node) (float64, error) {
	a, ok := args[0].(*ast.Float)
	if !ok {
		return 0, fmt.Errorf("Float.%s: argument 1: expected Float, got %s", method, ast.DescribeValueType(args[0]))
	}
	return a.Value, nil
}

func floatAddBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, b, err := requireFloatPair("+", args)
	if err != nil {
		return nil, err
	}
	return floatNode(a + b), nil
}

func floatSubBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, b, err := requireFloatPair("-", args)
	if err != nil {
		return nil, err
	}
	return floatNode(a - b), nil
}

func floatMulBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, b, err := requireFloatPair("*", args)
	if err != nil {
		return nil, err
	}
	return floatNode(a * b), nil
}

func floatDivBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, b, err := requireFloatPair("/", args)
	if err != nil {
		return nil, err
	}
	return floatNode(a / b), nil
}

func floatAbsBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, err := requireFloatSingle("abs", args)
	if err != nil {
		return nil, err
	}
	return floatNode(math.Abs(a)), nil
}

func floatNegBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, err := requireFloatSingle("neg", args)
	if err != nil {
		return nil, err
	}
	return floatNode(-a), nil
}

func floatFloorBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, err := requireFloatSingle("floor", args)
	if err != nil {
		return nil, err
	}
	return floatNode(math.Floor(a)), nil
}

func floatCeilBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, err := requireFloatSingle("ceil", args)
	if err != nil {
		return nil, err
	}
	return floatNode(math.Ceil(a)), nil
}

func floatRoundBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, err := requireFloatSingle("round", args)
	if err != nil {
		return nil, err
	}
	return floatNode(math.Round(a)), nil
}

func floatNaNBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, err := requireFloatSingle("nan?", args)
	if err != nil {
		return nil, err
	}
	return boolNode(math.IsNaN(a)), nil
}

func floatInfBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, err := requireFloatSingle("inf?", args)
	if err != nil {
		return nil, err
	}
	return boolNode(math.IsInf(a, 0)), nil
}

var (
	minInt64Float = -math.Ldexp(1, 63)
	maxInt64Bound = math.Ldexp(1, 63)
)

func floatToIntBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, err := requireFloatSingle("to_int", args)
	if err != nil {
		return nil, err
	}
	if math.IsNaN(a) || math.IsInf(a, 0) {
		return ast.NoneValue(), nil
	}
	t := math.Trunc(a)
	if t < minInt64Float || t >= maxInt64Bound {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(intNode(int64(t))), nil
}

func strParseFloatBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("parse_float", 0, args[0])
	if err != nil {
		return nil, err
	}
	if s == "" || strings.ContainsAny(s, "_xXpP") {
		return ast.NoneValue(), nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(floatNode(f)), nil
}

func floatEqNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.Float)
	b, okB := args[1].(*ast.Float)
	if !okA || !okB {
		return boolNode(false), nil
	}
	// IEEE 754 equality: NaN == NaN is false; -0.0 == 0.0 is true.
	return boolNode(a.Value == b.Value), nil
}

func floatToStrNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	f, ok := args[0].(*ast.Float)
	if !ok {
		return nil, fmt.Errorf("to_str: expected Float, got %s", ast.DescribeValueType(args[0]))
	}
	return strValNode(ast.FormatFloat(f.Value)), nil
}

func builtinFloatHandlers() *ast.BuiltinFloatHandlers {
	return &ast.BuiltinFloatHandlers{
		Add:   floatAddBuiltin,
		Sub:   floatSubBuiltin,
		Mul:   floatMulBuiltin,
		Div:   floatDivBuiltin,
		Abs:   floatAbsBuiltin,
		Neg:   floatNegBuiltin,
		Floor: floatFloorBuiltin,
		Ceil:  floatCeilBuiltin,
		Round: floatRoundBuiltin,
		NaN:   floatNaNBuiltin,
		Inf:   floatInfBuiltin,
		ToInt: floatToIntBuiltin,
	}
}
