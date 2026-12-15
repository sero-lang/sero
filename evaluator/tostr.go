package evaluator

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

func init() {
	RegisterNativeModulePreloader("core", preloadCoreMacros)
}

func preloadCoreMacros(modEnv *ast.Environment) error {
	tok := &tokens.Token{Type: "builtin", Literal: "__macro_error"}
	_, err := modEnv.Set("__macro_error", &ast.BuiltIn{
		Token: tok,
		EnvEvalFn: func(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
			if len(args) != 1 {
				return nil, &EvalError{ErrorMsg: fmt.Sprintf("__macro_error: expected 1 argument, got %d", len(args))}
			}
			msg, ok := args[0].(*ast.String)
			if !ok {
				return nil, &EvalError{ErrorMsg: fmt.Sprintf("__macro_error: expected Str, got %s", ast.DescribeValueType(args[0]))}
			}
			return nil, &EvalError{ErrorMsg: msg.Value}
		},
		Type: &ast.FnType{
			Token:      tok,
			Args:       []ast.TypeAsserter{ast.AStrType},
			ReturnType: ast.ExpType,
		},
	})
	return err
}

func strValNode(v string) *ast.String {
	return &ast.String{Value: v, Type: ast.AStrType}
}

func intToStrNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	n, ok := args[0].(*ast.Number)
	if !ok {
		return nil, fmt.Errorf("to_str: expected Int, got %s", ast.DescribeValueType(args[0]))
	}
	return strValNode(strconv.FormatInt(n.Value, 10)), nil
}

func strToStrNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, ok := args[0].(*ast.String)
	if !ok {
		return nil, fmt.Errorf("to_str: expected Str, got %s", ast.DescribeValueType(args[0]))
	}
	return strValNode(s.Value), nil
}

func bytesToStrNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	b, ok := args[0].(*ast.Bytes)
	if !ok {
		return nil, fmt.Errorf("to_str: expected Bytes, got %s", ast.DescribeValueType(args[0]))
	}
	return strValNode(b.String()), nil
}

func utf8ErrorToStrNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	nv, ok := args[0].(*ast.NominalValue)
	if !ok || nv.Def != ast.Utf8ErrorDef {
		return nil, fmt.Errorf("to_str: expected Utf8Error, got %s", ast.DescribeValueType(args[0]))
	}
	offset, err := utf8ErrorOffset(nv)
	if err != nil {
		return nil, err
	}
	return strValNode(fmt.Sprintf("(Utf8Error {:offset %d})", offset)), nil
}

func boolToStrNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	b, ok := args[0].(*ast.Boolean)
	if !ok {
		return nil, fmt.Errorf("to_str: expected Bool, got %s", ast.DescribeValueType(args[0]))
	}
	if b.Value {
		return strValNode("true"), nil
	}
	return strValNode("false"), nil
}

func nilToStrNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if _, ok := args[0].(*ast.Nil); !ok {
		return nil, fmt.Errorf("to_str: expected Nil, got %s", ast.DescribeValueType(args[0]))
	}
	return strValNode("Nil"), nil
}

func symbolToStrNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	sym, ok := args[0].(*ast.Symbol)
	if !ok {
		return nil, fmt.Errorf("to_str: expected Symbol, got %s", ast.DescribeValueType(args[0]))
	}
	return strValNode(sym.Value), nil
}

func keywordToStrNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	kw, ok := args[0].(*ast.Keyword)
	if !ok {
		return nil, fmt.Errorf("to_str: expected Keyword, got %s", ast.DescribeValueType(args[0]))
	}
	return strValNode(kw.String()), nil
}

func invokeToStrElem(pf *ast.ProtocolFn, elem ast.Node, env *ast.Environment, ctx string) (string, error) {
	res, err := applyProtocolFn(pf, []ast.Node{elem}, nil, env, nil, false)
	if err != nil {
		return "", err
	}
	s, ok := res.(*ast.String)
	if !ok {
		return "", fmt.Errorf("to_str: expected Str from %s, got %s", ctx, ast.DescribeValueType(res))
	}
	return s.Value, nil
}

func listToStrNative(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	l, ok := args[0].(*ast.List)
	if !ok {
		return nil, fmt.Errorf("to_str: expected List, got %s", ast.DescribeValueType(args[0]))
	}
	parts := make([]string, 0, len(l.Value)+2)
	parts = append(parts, "(")
	for _, el := range l.Value {
		s, err := invokeToStrElem(pf, el, env, "list element")
		if err != nil {
			return nil, err
		}
		parts = append(parts, s)
	}
	parts = append(parts, ")")
	return strValNode(strings.Join(parts, " ")), nil
}

func vecToStrNative(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	v, ok := args[0].(*ast.Vector)
	if !ok {
		return nil, fmt.Errorf("to_str: expected Vec, got %s", ast.DescribeValueType(args[0]))
	}
	parts := make([]string, 0, len(v.Value)+2)
	parts = append(parts, "[")
	for _, el := range v.Value {
		s, err := invokeToStrElem(pf, el, env, "vec element")
		if err != nil {
			return nil, err
		}
		parts = append(parts, s)
	}
	parts = append(parts, "]")
	return strValNode(strings.Join(parts, " ")), nil
}

func structToStrNative(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	s, ok := args[0].(*ast.Struct)
	if !ok {
		return nil, fmt.Errorf("to_str: expected Struct, got %s", ast.DescribeValueType(args[0]))
	}
	keys := make([]string, 0, len(s.Entries))
	for k := range s.Entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		entry := s.Entries[k]
		valStr, err := invokeToStrElem(pf, entry.Value, env, fmt.Sprintf("field %s", k))
		if err != nil {
			return nil, err
		}
		parts = append(parts, entry.Key.String()+" "+valStr)
	}
	return strValNode("{" + strings.Join(parts, " ") + "}"), nil
}

func enumToStrNative(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	ev, ok := args[0].(*ast.EnumValue)
	if !ok {
		return nil, fmt.Errorf("to_str: expected Enum, got %s", ast.DescribeValueType(args[0]))
	}
	if len(ev.Args) == 0 {
		return strValNode(ev.Variant), nil
	}
	parts := make([]string, len(ev.Args))
	for i, arg := range ev.Args {
		s, err := invokeToStrElem(pf, arg, env, "enum payload")
		if err != nil {
			return nil, err
		}
		parts[i] = s
	}
	return strValNode("(" + ev.Variant + " " + strings.Join(parts, " ") + ")"), nil
}

func builtinToStrHandlers() *ast.BuiltinToStrHandlers {
	return &ast.BuiltinToStrHandlers{
		Int:       intToStrNative,
		Float:     floatToStrNative,
		Str:       strToStrNative,
		Bytes:     bytesToStrNative,
		Bool:      boolToStrNative,
		Nil:       nilToStrNative,
		Symbol:    symbolToStrNative,
		Keyword:   keywordToStrNative,
		List:      listToStrNative,
		Vec:       vecToStrNative,
		Map:       mapToStrNative,
		Struct:    structToStrNative,
		Option:    enumToStrNative,
		Result:    enumToStrNative,
		Utf8Error: utf8ErrorToStrNative,
	}
}
