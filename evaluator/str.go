package evaluator

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

func strNode(val string) *ast.String {
	return &ast.String{
		Token: &tokens.Token{Type: tokens.STRING, Literal: val},
		Value: val,
		Type:  ast.AStrType,
	}
}

func intNode(val int64) *ast.Number {
	return &ast.Number{
		Token: &tokens.Token{Type: tokens.INT, Literal: strconv.FormatInt(val, 10)},
		Value: val,
		Type:  ast.AIntType,
	}
}

func nilNode() *ast.Nil {
	return &ast.Nil{
		Token: &tokens.Token{Type: tokens.NIL, Literal: tokens.NIL},
		Type:  ast.ANilType,
	}
}

func requireStrArg(method string, idx int, node ast.Node) (string, error) {
	s, ok := node.(*ast.String)
	if !ok {
		return "", fmt.Errorf("Str.%s: argument %d: expected Str, got %s", method, idx+1, ast.DescribeValueType(node))
	}
	return s.Value, nil
}

func requireIntArg(method string, idx int, node ast.Node) (int64, error) {
	n, ok := node.(*ast.Number)
	if !ok {
		return 0, fmt.Errorf("Str.%s: argument %d: expected Int, got %s", method, idx+1, ast.DescribeValueType(node))
	}
	return n.Value, nil
}

func strLenBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("len", 0, args[0])
	if err != nil {
		return nil, err
	}
	return intNode(int64(utf8.RuneCountInString(s))), nil
}

func strStartsWithBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("starts_with?", 0, args[0])
	if err != nil {
		return nil, err
	}
	prefix, err := requireStrArg("starts_with?", 1, args[1])
	if err != nil {
		return nil, err
	}
	return boolNode(strings.HasPrefix(s, prefix)), nil
}

func strEndsWithBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("ends_with?", 0, args[0])
	if err != nil {
		return nil, err
	}
	suffix, err := requireStrArg("ends_with?", 1, args[1])
	if err != nil {
		return nil, err
	}
	return boolNode(strings.HasSuffix(s, suffix)), nil
}

func strContainsBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("contains?", 0, args[0])
	if err != nil {
		return nil, err
	}
	sub, err := requireStrArg("contains?", 1, args[1])
	if err != nil {
		return nil, err
	}
	return boolNode(strings.Contains(s, sub)), nil
}

func strTrimBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("trim", 0, args[0])
	if err != nil {
		return nil, err
	}
	return strNode(strings.TrimSpace(s)), nil
}

func strTrimPrefixBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("trim_prefix", 0, args[0])
	if err != nil {
		return nil, err
	}
	prefix, err := requireStrArg("trim_prefix", 1, args[1])
	if err != nil {
		return nil, err
	}
	return strNode(strings.TrimPrefix(s, prefix)), nil
}

func strTrimSuffixBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("trim_suffix", 0, args[0])
	if err != nil {
		return nil, err
	}
	suffix, err := requireStrArg("trim_suffix", 1, args[1])
	if err != nil {
		return nil, err
	}
	return strNode(strings.TrimSuffix(s, suffix)), nil
}

func strReplaceBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("replace", 0, args[0])
	if err != nil {
		return nil, err
	}
	oldStr, err := requireStrArg("replace", 1, args[1])
	if err != nil {
		return nil, err
	}
	newStr, err := requireStrArg("replace", 2, args[2])
	if err != nil {
		return nil, err
	}
	return strNode(strings.ReplaceAll(s, oldStr, newStr)), nil
}

func strSplitBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("split", 0, args[0])
	if err != nil {
		return nil, err
	}
	sep, err := requireStrArg("split", 1, args[1])
	if err != nil {
		return nil, err
	}
	parts := strings.Split(s, sep)
	elems := make([]ast.Node, len(parts))
	for i, part := range parts {
		elems[i] = strNode(part)
	}
	return &ast.Vector{
		Token: &tokens.Token{Type: tokens.LBRACKET, Literal: tokens.LBRACKET},
		Value: elems,
		Type:  &ast.VecType{Token: &tokens.Token{Type: "builtin", Literal: "Vec"}, ElementType: ast.AStrType},
	}, nil
}

func strSplitOnceBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("split_once", 0, args[0])
	if err != nil {
		return nil, err
	}
	sep, err := requireStrArg("split_once", 1, args[1])
	if err != nil {
		return nil, err
	}
	before, after, found := strings.Cut(s, sep)
	if !found {
		return nilNode(), nil
	}
	return &ast.Vector{
		Token: &tokens.Token{Type: tokens.LBRACKET, Literal: tokens.LBRACKET},
		Value: []ast.Node{strNode(before), strNode(after)},
		Type: &ast.VecLiteralType{
			Token:       &tokens.Token{Type: "builtin", Literal: "[]"},
			ElementType: []ast.TypeAsserter{ast.AStrType, ast.AStrType},
		},
	}, nil
}

func strSliceBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("slice", 0, args[0])
	if err != nil {
		return nil, err
	}
	start, err := requireIntArg("slice", 1, args[1])
	if err != nil {
		return nil, err
	}
	end, err := requireIntArg("slice", 2, args[2])
	if err != nil {
		return nil, err
	}
	runes := []rune(s)
	if start < 0 || end < start || end > int64(len(runes)) {
		return nilNode(), nil
	}
	return strNode(string(runes[start:end])), nil
}

func strUpperBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("upper", 0, args[0])
	if err != nil {
		return nil, err
	}
	return strNode(strings.ToUpper(s)), nil
}

func strLowerBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("lower", 0, args[0])
	if err != nil {
		return nil, err
	}
	return strNode(strings.ToLower(s)), nil
}

func strParseIntBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("parse_int", 0, args[0])
	if err != nil {
		return nil, err
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nilNode(), nil
	}
	return intNode(n), nil
}

func builtinStrHandlers() *ast.BuiltinStrHandlers {
	return &ast.BuiltinStrHandlers{
		Len:        strLenBuiltin,
		StartsWith: strStartsWithBuiltin,
		EndsWith:   strEndsWithBuiltin,
		Contains:   strContainsBuiltin,
		Trim:       strTrimBuiltin,
		TrimPrefix: strTrimPrefixBuiltin,
		TrimSuffix: strTrimSuffixBuiltin,
		Replace:    strReplaceBuiltin,
		Split:      strSplitBuiltin,
		SplitOnce:  strSplitOnceBuiltin,
		Slice:      strSliceBuiltin,
		Upper:      strUpperBuiltin,
		Lower:      strLowerBuiltin,
		ParseInt:   strParseIntBuiltin,
	}
}
