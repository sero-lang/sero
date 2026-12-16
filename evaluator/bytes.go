package evaluator

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/sero-lang/sero/ast"
)

func requireBytesArg(method string, idx int, node ast.Node) (*ast.Bytes, error) {
	b, ok := node.(*ast.Bytes)
	if !ok {
		return nil, fmt.Errorf("Bytes.%s: argument %d: expected Bytes, got %s", method, idx+1, ast.DescribeValueType(node))
	}
	return b, nil
}

func requireBytesIntArg(method string, idx int, node ast.Node) (int64, error) {
	n, ok := node.(*ast.Number)
	if !ok {
		return 0, fmt.Errorf("Bytes.%s: argument %d: expected Int, got %s", method, idx+1, ast.DescribeValueType(node))
	}
	return n.Value, nil
}

// bytesFromVecBuiltin implements `Bytes.from_vec : (Fn [(Vec Int)] (Result Bytes Str))`.
func bytesFromVecBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("Bytes.from_vec: expected 1 argument, got %d", len(args))
	}
	vec, ok := args[0].(*ast.Vector)
	if !ok {
		return nil, fmt.Errorf("Bytes.from_vec: expected (Vec Int), got %s", ast.DescribeValueType(args[0]))
	}
	if len(vec.Value) == 0 {
		return ast.OkValue(ast.NewBytesOwned(nil)), nil
	}
	buf := make([]byte, len(vec.Value))
	for i, el := range vec.Value {
		n, ok := el.(*ast.Number)
		if !ok {
			return nil, fmt.Errorf("Bytes.from_vec: element %d: expected Int, got %s", i, ast.DescribeValueType(el))
		}
		if n.Value < 0 || n.Value > 255 {
			return ast.ErrorValue(strNode(fmt.Sprintf("Bytes.from_vec: value %d at index %d out of range 0..255", n.Value, i))), nil
		}
		buf[i] = byte(n.Value)
	}
	return ast.OkValue(ast.NewBytesOwned(buf)), nil
}

func bytesCountBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	b, err := requireBytesArg("count", 0, args[0])
	if err != nil {
		return nil, err
	}
	return intNode(int64(len(b.Value))), nil
}

func bytesNthBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	b, err := requireBytesArg("nth", 0, args[0])
	if err != nil {
		return nil, err
	}
	idx, err := requireBytesIntArg("nth", 1, args[1])
	if err != nil {
		return nil, err
	}
	if idx < 0 || idx >= int64(len(b.Value)) {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(intNode(int64(b.Value[idx]))), nil
}

func bytesSliceBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	b, err := requireBytesArg("slice", 0, args[0])
	if err != nil {
		return nil, err
	}
	start, err := requireBytesIntArg("slice", 1, args[1])
	if err != nil {
		return nil, err
	}
	end, err := requireBytesIntArg("slice", 2, args[2])
	if err != nil {
		return nil, err
	}
	n := int64(len(b.Value))
	if start < 0 || end < start || end > n {
		return ast.NoneValue(), nil
	}
	if start == end {
		return ast.SomeValue(ast.NewBytesOwned(nil)), nil
	}
	// Full-slice expression caps capacity at end to preserve immutability.
	sub := b.Value[start:end:end]
	return ast.SomeValue(ast.NewBytesOwned(sub)), nil
}

func bytesConcatBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, err := requireBytesArg("concat", 0, args[0])
	if err != nil {
		return nil, err
	}
	b, err := requireBytesArg("concat", 1, args[1])
	if err != nil {
		return nil, err
	}
	if len(a.Value) == 0 {
		return b, nil
	}
	if len(b.Value) == 0 {
		return a, nil
	}
	out := make([]byte, len(a.Value)+len(b.Value))
	copy(out, a.Value)
	copy(out[len(a.Value):], b.Value)
	return ast.NewBytesOwned(out), nil
}

func bytesIndexOfBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	b, err := requireBytesArg("index_of", 0, args[0])
	if err != nil {
		return nil, err
	}
	needle, err := requireBytesArg("index_of", 1, args[1])
	if err != nil {
		return nil, err
	}
	idx := bytes.Index(b.Value, needle.Value)
	if idx < 0 {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(intNode(int64(idx))), nil
}

func bytesToUtf8Builtin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	b, err := requireBytesArg("to_utf8", 0, args[0])
	if err != nil {
		return nil, err
	}
	if utf8.Valid(b.Value) {
		return ast.OkValue(strNode(string(b.Value))), nil
	}
	offset := 0
	for offset < len(b.Value) {
		r, size := utf8.DecodeRune(b.Value[offset:])
		if r == utf8.RuneError && size == 1 {
			break
		}
		offset += size
	}
	return ast.ErrorValue(ast.NewUtf8Error(offset)), nil
}

func bytesToUtf8LossyBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	b, err := requireBytesArg("to_utf8_lossy", 0, args[0])
	if err != nil {
		return nil, err
	}
	if utf8.Valid(b.Value) {
		return strNode(string(b.Value)), nil
	}
	var sb strings.Builder
	sb.Grow(len(b.Value))
	for i := 0; i < len(b.Value); {
		r, size := utf8.DecodeRune(b.Value[i:])
		if r == utf8.RuneError && size == 1 {
			sb.WriteRune(utf8.RuneError)
			i++
			continue
		}
		sb.Write(b.Value[i : i+size])
		i += size
	}
	return strNode(sb.String()), nil
}

func utf8ErrorOffset(nv *ast.NominalValue) (int64, error) {
	st, ok := nv.Value.(*ast.Struct)
	if !ok {
		return 0, fmt.Errorf("malformed Utf8Error value")
	}
	field, exists := st.Entries[":offset"]
	if !exists {
		return 0, fmt.Errorf("malformed Utf8Error: missing :offset")
	}
	num, ok := field.Value.(*ast.Number)
	if !ok {
		return 0, fmt.Errorf("malformed Utf8Error: :offset is not Int")
	}
	return num.Value, nil
}

func utf8ErrorMessageBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("Utf8Error.message: expected 1 argument, got %d", len(args))
	}
	nv, ok := args[0].(*ast.NominalValue)
	if !ok || nv.Def != ast.Utf8ErrorDef {
		return nil, fmt.Errorf("Utf8Error.message: expected Utf8Error, got %s", ast.DescribeValueType(args[0]))
	}
	offset, err := utf8ErrorOffset(nv)
	if err != nil {
		return nil, err
	}
	return strNode(fmt.Sprintf("invalid UTF-8 at byte %d", offset)), nil
}

func builtinBytesHandlers() *ast.BuiltinBytesHandlers {
	return &ast.BuiltinBytesHandlers{
		FromVec:     bytesFromVecBuiltin,
		Count:       bytesCountBuiltin,
		Nth:         bytesNthBuiltin,
		Slice:       bytesSliceBuiltin,
		Concat:      bytesConcatBuiltin,
		IndexOf:     bytesIndexOfBuiltin,
		ToUtf8:      bytesToUtf8Builtin,
		ToUtf8Lossy: bytesToUtf8LossyBuiltin,
	}
}

func builtinUtf8ErrorHandlers() *ast.BuiltinUtf8ErrorHandlers {
	return &ast.BuiltinUtf8ErrorHandlers{
		Message: utf8ErrorMessageBuiltin,
	}
}
