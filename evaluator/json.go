package evaluator

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

func init() {
	RegisterNativeModulePreloader("core/json", preloadCoreJson)
}

func jsonUnionType(nullT ast.TypeAsserter) *ast.Union {
	tok := &tokens.Token{Type: "builtin", Literal: "Json"}
	u := &ast.Union{Token: tok}
	vecT := &ast.VecType{Token: tok, ElementType: u}
	mapT := &ast.MapType{Token: tok, KeyType: ast.AStrType, ValueType: u}
	u.Variants = []ast.TypeAsserter{
		nullT,
		ast.ABoolType,
		ast.AIntType,
		ast.AFloatType,
		ast.AStrType,
		vecT,
		mapT,
	}
	return u
}

func preloadCoreJson(modEnv *ast.Environment) error {
	tokN := &tokens.Token{Type: "builtin", Literal: "n"}
	tvN := &ast.TypeVar{Token: tokN, Name: "n"}
	jsonT := jsonUnionType(tvN)
	errTuple := &ast.VecLiteralType{
		Token:       &tokens.Token{Type: "builtin", Literal: "JsonParseErrorTuple"},
		ElementType: []ast.TypeAsserter{ast.AStrType, ast.AIntType, ast.AIntType, ast.AIntType},
	}

	reg := func(name string, typeParams []string, args []ast.TypeAsserter, ret ast.TypeAsserter, fn ast.BuiltInEnvFn) error {
		t := &tokens.Token{Type: "builtin", Literal: name}
		_, err := modEnv.Set(name, &ast.BuiltIn{
			Token:     t,
			EnvEvalFn: fn,
			Type: &ast.FnType{
				Token:      t,
				TypeParams: typeParams,
				Args:       args,
				ReturnType: ret,
			},
		})
		return err
	}

	if err := reg(
		"__json_parse_bytes",
		[]string{"n"},
		[]ast.TypeAsserter{ast.ABytesType, tvN},
		ast.ResultOf(jsonT, errTuple),
		jsonParseBytesBuiltin,
	); err != nil {
		return err
	}
	if err := reg(
		"__json_quote_str",
		nil,
		[]ast.TypeAsserter{ast.AStrType},
		ast.AStrType,
		jsonQuoteStrBuiltin,
	); err != nil {
		return err
	}
	if err := reg(
		"__json_stringify",
		[]string{"n"},
		[]ast.TypeAsserter{tvN, jsonT},
		ast.AStrType,
		jsonStringifyBuiltin,
	); err != nil {
		return err
	}
	if err := reg(
		"__json_stringify_pretty",
		[]string{"n"},
		[]ast.TypeAsserter{tvN, jsonT, ast.AIntType},
		ast.AStrType,
		jsonStringifyPrettyBuiltin,
	); err != nil {
		return err
	}
	if err := reg(
		"__json_macro_error",
		nil,
		[]ast.TypeAsserter{ast.AStrType},
		ast.ExpType,
		jsonMacroErrorBuiltin,
	); err != nil {
		return err
	}
	return nil
}

func jsonMacroErrorBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, &EvalError{ErrorMsg: fmt.Sprintf("__json_macro_error: expected 1 argument, got %d", len(args))}
	}
	msg, ok := args[0].(*ast.String)
	if !ok {
		return nil, &EvalError{ErrorMsg: fmt.Sprintf("__json_macro_error: expected Str, got %s", ast.DescribeValueType(args[0]))}
	}
	return nil, &EvalError{ErrorMsg: msg.Value}
}

func jsonParseBytesBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("__json_parse_bytes: expected 2 arguments, got %d", len(args))
	}
	b, ok := args[0].(*ast.Bytes)
	if !ok {
		return nil, fmt.Errorf("__json_parse_bytes: expected Bytes, got %s", ast.DescribeValueType(args[0]))
	}
	nullVal := args[1]
	val, parseErr := parseJSONBytes(b.Value, nullVal)
	if parseErr != nil {
		errVec := &ast.Vector{
			Token: &tokens.Token{Type: tokens.LBRACKET, Literal: "["},
			Value: []ast.Node{
				strNode(parseErr.message),
				intNode(int64(parseErr.offset)),
				intNode(int64(parseErr.line)),
				intNode(int64(parseErr.col)),
			},
			Type: &ast.VecLiteralType{
				Token:       &tokens.Token{Type: "builtin", Literal: "[]"},
				ElementType: []ast.TypeAsserter{ast.AStrType, ast.AIntType, ast.AIntType, ast.AIntType},
			},
		}
		return ast.ErrorValue(errVec), nil
	}
	return ast.OkValue(val), nil
}

func jsonQuoteStrBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("__json_quote_str: expected 1 argument, got %d", len(args))
	}
	s, ok := args[0].(*ast.String)
	if !ok {
		return nil, fmt.Errorf("__json_quote_str: expected Str, got %s", ast.DescribeValueType(args[0]))
	}
	return strNode(quoteJSONString(s.Value)), nil
}

func jsonStringifyBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("__json_stringify: expected 2 arguments, got %d", len(args))
	}
	var sb strings.Builder
	if err := writeJSONValue(&sb, args[1], 0, 0); err != nil {
		return nil, err
	}
	return strNode(sb.String()), nil
}

func jsonStringifyPrettyBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 3 {
		return nil, fmt.Errorf("__json_stringify_pretty: expected 3 arguments, got %d", len(args))
	}
	indentNode, ok := args[2].(*ast.Number)
	if !ok {
		return nil, fmt.Errorf("__json_stringify_pretty: expected Int indent, got %s", ast.DescribeValueType(args[2]))
	}
	indent := int(indentNode.Value)
	if indent < 0 {
		indent = 0
	}
	var sb strings.Builder
	if err := writeJSONValue(&sb, args[1], indent, 0); err != nil {
		return nil, err
	}
	return strNode(sb.String()), nil
}

const hexDigits = "0123456789abcdef"

// quoteJSONString encodes s as an RFC 8259 double-quoted JSON string literal.
func quoteJSONString(s string) string {
	needsEscape := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c == '"' || c == '\\' {
			needsEscape = true
			break
		}
	}
	if !needsEscape {
		return "\"" + s + "\""
	}
	var sb strings.Builder
	sb.Grow(len(s) + 8)
	writeJSONQuotedString(&sb, s)
	return sb.String()
}

func writeJSONQuotedString(sb *strings.Builder, s string) {
	sb.WriteByte('"')
	segStart := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x20 && c != '"' && c != '\\' {
			continue
		}
		if segStart < i {
			sb.WriteString(s[segStart:i])
		}
		switch c {
		case '"':
			sb.WriteString(`\"`)
		case '\\':
			sb.WriteString(`\\`)
		case '\b':
			sb.WriteString(`\b`)
		case '\f':
			sb.WriteString(`\f`)
		case '\n':
			sb.WriteString(`\n`)
		case '\r':
			sb.WriteString(`\r`)
		case '\t':
			sb.WriteString(`\t`)
		default:
			sb.WriteString(`\u00`)
			sb.WriteByte(hexDigits[c>>4])
			sb.WriteByte(hexDigits[c&0x0f])
		}
		segStart = i + 1
	}
	if segStart < len(s) {
		sb.WriteString(s[segStart:])
	}
	sb.WriteByte('"')
}

type jsonObjEntry struct {
	key string
	val ast.Node
}

func writeIndentSpaces(sb *strings.Builder, n int) {
	for i := 0; i < n; i++ {
		sb.WriteByte(' ')
	}
}

func writeJSONValue(sb *strings.Builder, val ast.Node, indent, depth int) error {
	switch v := val.(type) {
	case *ast.EnumValue:
		sb.WriteString("null")
		return nil
	case *ast.Boolean:
		if v.Value {
			sb.WriteString("true")
		} else {
			sb.WriteString("false")
		}
		return nil
	case *ast.Number:
		sb.WriteString(strconv.FormatInt(v.Value, 10))
		return nil
	case *ast.Float:
		if math.IsNaN(v.Value) || math.IsInf(v.Value, 0) {
			sb.WriteString("null")
		} else {
			sb.WriteString(ast.FormatFloat(v.Value))
		}
		return nil
	case *ast.String:
		writeJSONQuotedString(sb, v.Value)
		return nil
	case *ast.Vector:
		if len(v.Value) == 0 {
			sb.WriteString("[]")
			return nil
		}
		if indent <= 0 {
			sb.WriteByte('[')
			for i, el := range v.Value {
				if i > 0 {
					sb.WriteByte(',')
				}
				if err := writeJSONValue(sb, el, 0, depth+1); err != nil {
					return err
				}
			}
			sb.WriteByte(']')
			return nil
		}
		nextDepth := depth + 1
		sb.WriteString("[\n")
		for i, el := range v.Value {
			if i > 0 {
				sb.WriteString(",\n")
			}
			writeIndentSpaces(sb, nextDepth*indent)
			if err := writeJSONValue(sb, el, indent, nextDepth); err != nil {
				return err
			}
		}
		sb.WriteByte('\n')
		writeIndentSpaces(sb, depth*indent)
		sb.WriteByte(']')
		return nil
	case *ast.Map:
		if v.Size == 0 {
			sb.WriteString("{}")
			return nil
		}
		entries := make([]jsonObjEntry, 0, v.Size)
		for _, bucket := range v.Buckets {
			for _, kv := range bucket {
				ks, ok := kv.Key.(*ast.String)
				if !ok {
					return fmt.Errorf("stringify: expected Str map key, got %s", ast.DescribeValueType(kv.Key))
				}
				entries = append(entries, jsonObjEntry{key: ks.Value, val: kv.Value})
			}
		}
		sort.Slice(entries, func(i, j int) bool {
			return entries[i].key < entries[j].key
		})
		if indent <= 0 {
			sb.WriteByte('{')
			for i, e := range entries {
				if i > 0 {
					sb.WriteByte(',')
				}
				writeJSONQuotedString(sb, e.key)
				sb.WriteByte(':')
				if err := writeJSONValue(sb, e.val, 0, depth+1); err != nil {
					return err
				}
			}
			sb.WriteByte('}')
			return nil
		}
		nextDepth := depth + 1
		sb.WriteString("{\n")
		for i, e := range entries {
			if i > 0 {
				sb.WriteString(",\n")
			}
			writeIndentSpaces(sb, nextDepth*indent)
			writeJSONQuotedString(sb, e.key)
			sb.WriteString(": ")
			if err := writeJSONValue(sb, e.val, indent, nextDepth); err != nil {
				return err
			}
		}
		sb.WriteByte('\n')
		writeIndentSpaces(sb, depth*indent)
		sb.WriteByte('}')
		return nil
	default:
		return fmt.Errorf("stringify: unsupported JSON value %s", ast.DescribeValueType(val))
	}
}
