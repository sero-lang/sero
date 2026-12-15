package evaluator

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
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
	return ast.NilValue()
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

func strVecNode(parts []string) *ast.Vector {
	elems := make([]ast.Node, len(parts))
	for i, part := range parts {
		elems[i] = strNode(part)
	}
	return &ast.Vector{
		Token: &tokens.Token{Type: tokens.LBRACKET, Literal: tokens.LBRACKET},
		Value: elems,
		Type:  &ast.VecType{Token: &tokens.Token{Type: "builtin", Literal: "Vec"}, ElementType: ast.AStrType},
	}
}

func strCountBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("count", 0, args[0])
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

func strIncludesBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("includes?", 0, args[0])
	if err != nil {
		return nil, err
	}
	sub, err := requireStrArg("includes?", 1, args[1])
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
	return strVecNode(strings.Split(s, sep)), nil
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
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(&ast.Vector{
		Token: &tokens.Token{Type: tokens.LBRACKET, Literal: tokens.LBRACKET},
		Value: []ast.Node{strNode(before), strNode(after)},
		Type: &ast.VecLiteralType{
			Token:       &tokens.Token{Type: "builtin", Literal: "[]"},
			ElementType: []ast.TypeAsserter{ast.AStrType, ast.AStrType},
		},
	}), nil
}

func strSplitLinesBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("split_lines", 0, args[0])
	if err != nil {
		return nil, err
	}
	var parts []string
	hasNewline := false
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			hasNewline = true
			end := i
			if end > start && s[end-1] == '\r' {
				end--
			}
			parts = append(parts, s[start:end])
			start = i + 1
		}
	}
	if !hasNewline {
		parts = []string{s}
	} else {
		parts = append(parts, s[start:])
		for len(parts) > 0 && parts[len(parts)-1] == "" {
			parts = parts[:len(parts)-1]
		}
	}
	return strVecNode(parts), nil
}

func strSubsBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("subs", 0, args[0])
	if err != nil {
		return nil, err
	}
	start, err := requireIntArg("subs", 1, args[1])
	if err != nil {
		return nil, err
	}
	end, err := requireIntArg("subs", 2, args[2])
	if err != nil {
		return nil, err
	}
	runes := []rune(s)
	if start < 0 || end < start || end > int64(len(runes)) {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(strNode(string(runes[start:end]))), nil
}

func strUpperCaseBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("upper_case", 0, args[0])
	if err != nil {
		return nil, err
	}
	return strNode(strings.ToUpper(s)), nil
}

func strLowerCaseBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("lower_case", 0, args[0])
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
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(intNode(n)), nil
}

func strConcatBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("concat", 0, args[0])
	if err != nil {
		return nil, err
	}
	other, err := requireStrArg("concat", 1, args[1])
	if err != nil {
		return nil, err
	}
	return strNode(s + other), nil
}

func strBlankBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("blank?", 0, args[0])
	if err != nil {
		return nil, err
	}
	return boolNode(strings.TrimSpace(s) == ""), nil
}

func strIndexOfBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("index_of", 0, args[0])
	if err != nil {
		return nil, err
	}
	sub, err := requireStrArg("index_of", 1, args[1])
	if err != nil {
		return nil, err
	}
	byteIdx := strings.Index(s, sub)
	if byteIdx < 0 {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(intNode(int64(utf8.RuneCountInString(s[:byteIdx])))), nil
}

func strJoinBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	sep, err := requireStrArg("join", 0, args[0])
	if err != nil {
		return nil, err
	}
	vec, ok := args[1].(*ast.Vector)
	if !ok {
		return nil, fmt.Errorf("Str.join: argument 2: expected Vec, got %s", ast.DescribeValueType(args[1]))
	}
	parts := make([]string, len(vec.Value))
	for i, elem := range vec.Value {
		part, ok := elem.(*ast.String)
		if !ok {
			return nil, fmt.Errorf("Str.join: argument 2 element %d: expected Str, got %s", i, ast.DescribeValueType(elem))
		}
		parts[i] = part.Value
	}
	return strNode(strings.Join(parts, sep)), nil
}

func strReverseBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("reverse", 0, args[0])
	if err != nil {
		return nil, err
	}
	runes := []rune(s)
	for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
		runes[i], runes[j] = runes[j], runes[i]
	}
	return strNode(string(runes)), nil
}

func strToBytesBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, err := requireStrArg("to_bytes", 0, args[0])
	if err != nil {
		return nil, err
	}
	if len(s) == 0 {
		return ast.NewBytesOwned(nil), nil
	}
	return ast.NewBytesOwned([]byte(s)), nil
}

func strFromCodepointBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	cp, err := requireIntArg("from_codepoint", 0, args[0])
	if err != nil {
		return nil, err
	}
	if cp < 0 || cp > utf8.MaxRune || !utf8.ValidRune(rune(cp)) {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(strNode(string(rune(cp)))), nil
}

func builtinStrHandlers() *ast.BuiltinStrHandlers {
	return &ast.BuiltinStrHandlers{
		Count:         strCountBuiltin,
		StartsWith:    strStartsWithBuiltin,
		EndsWith:      strEndsWithBuiltin,
		Includes:      strIncludesBuiltin,
		Trim:          strTrimBuiltin,
		TrimPrefix:    strTrimPrefixBuiltin,
		TrimSuffix:    strTrimSuffixBuiltin,
		Replace:       strReplaceBuiltin,
		Split:         strSplitBuiltin,
		SplitOnce:     strSplitOnceBuiltin,
		SplitLines:    strSplitLinesBuiltin,
		Subs:          strSubsBuiltin,
		UpperCase:     strUpperCaseBuiltin,
		LowerCase:     strLowerCaseBuiltin,
		ParseInt:      strParseIntBuiltin,
		ParseFloat:    strParseFloatBuiltin,
		Concat:        strConcatBuiltin,
		Blank:         strBlankBuiltin,
		IndexOf:       strIndexOfBuiltin,
		Join:          strJoinBuiltin,
		Reverse:       strReverseBuiltin,
		ToBytes:       strToBytesBuiltin,
		FromCodepoint: strFromCodepointBuiltin,
	}
}
