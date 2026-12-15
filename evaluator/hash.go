package evaluator

import (
	"encoding/binary"
	"fmt"
	"hash/maphash"
	"sort"

	"github.com/sero-lang/sero/ast"
)

// processHashSeed randomizes all built-in Hash outputs per process so hash-backed
// Maps are resistant to HashDoS collision attacks on untrusted HTTP/JSON keys.
var processHashSeed = maphash.MakeSeed()

func hashTaggedString(tag byte, s string) int64 {
	var h maphash.Hash
	h.SetSeed(processHashSeed)
	_ = h.WriteByte(tag)
	_, _ = h.WriteString(s)
	return int64(h.Sum64())
}

func hashTaggedBytes(tag byte, b []byte) int64 {
	var h maphash.Hash
	h.SetSeed(processHashSeed)
	_ = h.WriteByte(tag)
	_, _ = h.Write(b)
	return int64(h.Sum64())
}

func hashTaggedInt64(tag byte, v int64) int64 {
	var buf [9]byte
	buf[0] = tag
	binary.LittleEndian.PutUint64(buf[1:], uint64(v))
	return int64(maphash.Bytes(processHashSeed, buf[:]))
}

// hashCombineValues deterministically mixes two 64-bit hash integers using the
// process-seeded maphash function (order-sensitive so combine(a, b) != combine(b, a)).
func hashCombineValues(h1, h2 int64) int64 {
	var buf [16]byte
	binary.LittleEndian.PutUint64(buf[0:8], uint64(h1))
	binary.LittleEndian.PutUint64(buf[8:16], uint64(h2))
	return int64(maphash.Bytes(processHashSeed, buf[:]))
}

func hashCombineBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("hash_combine: expected 2 arguments, got %d", len(args))
	}
	a, ok := args[0].(*ast.Number)
	if !ok {
		return nil, fmt.Errorf("hash_combine: argument 1: expected Int, got %s", ast.DescribeValueType(args[0]))
	}
	b, ok := args[1].(*ast.Number)
	if !ok {
		return nil, fmt.Errorf("hash_combine: argument 2: expected Int, got %s", ast.DescribeValueType(args[1]))
	}
	return intNode(hashCombineValues(a.Value, b.Value)), nil
}

func intHashNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	n, ok := args[0].(*ast.Number)
	if !ok {
		return nil, fmt.Errorf("hash: expected Int, got %s", ast.DescribeValueType(args[0]))
	}
	return intNode(hashTaggedInt64('I', n.Value)), nil
}

func strHashNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, ok := args[0].(*ast.String)
	if !ok {
		return nil, fmt.Errorf("hash: expected Str, got %s", ast.DescribeValueType(args[0]))
	}
	return intNode(hashTaggedString('S', s.Value)), nil
}

func bytesHashNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	b, ok := args[0].(*ast.Bytes)
	if !ok {
		return nil, fmt.Errorf("hash: expected Bytes, got %s", ast.DescribeValueType(args[0]))
	}
	return intNode(hashTaggedBytes('B', b.Value)), nil
}

func boolHashNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	b, ok := args[0].(*ast.Boolean)
	if !ok {
		return nil, fmt.Errorf("hash: expected Bool, got %s", ast.DescribeValueType(args[0]))
	}
	var v int64
	if b.Value {
		v = 1
	}
	return intNode(hashTaggedInt64('b', v)), nil
}

func nilHashNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	if _, ok := args[0].(*ast.Nil); !ok {
		return nil, fmt.Errorf("hash: expected Nil, got %s", ast.DescribeValueType(args[0]))
	}
	return intNode(hashTaggedInt64('N', 0)), nil
}

func symbolHashNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, ok := args[0].(*ast.Symbol)
	if !ok {
		return nil, fmt.Errorf("hash: expected Symbol, got %s", ast.DescribeValueType(args[0]))
	}
	return intNode(hashTaggedString('y', s.Value)), nil
}

func keywordHashNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	k, ok := args[0].(*ast.Keyword)
	if !ok {
		return nil, fmt.Errorf("hash: expected Keyword, got %s", ast.DescribeValueType(args[0]))
	}
	return intNode(hashTaggedString('k', k.Value)), nil
}

func utf8ErrorHashNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	nv, ok := args[0].(*ast.NominalValue)
	if !ok || nv.Def != ast.Utf8ErrorDef {
		return nil, fmt.Errorf("hash: expected Utf8Error, got %s", ast.DescribeValueType(args[0]))
	}
	off, err := utf8ErrorOffset(nv)
	if err != nil {
		return nil, err
	}
	return intNode(hashTaggedInt64('U', off)), nil
}

func orderingHashNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	ev, ok := args[0].(*ast.EnumValue)
	if !ok || ev.Def != ast.OrderingDef {
		return nil, fmt.Errorf("hash: expected Ordering, got %s", ast.DescribeValueType(args[0]))
	}
	return intNode(hashTaggedInt64('O', int64(orderingRank(ev.Variant)))), nil
}

func invokeHash(hashPF *ast.ProtocolFn, elem ast.Node, env *ast.Environment, tc *TaskCtx) (int64, error) {
	res, err := applyProtocolFn(hashPF, []ast.Node{elem}, nil, env, tc, false)
	if err != nil {
		return 0, err
	}
	n, ok := res.(*ast.Number)
	if !ok {
		return 0, fmt.Errorf("hash: expected Int, got %s", ast.DescribeValueType(res))
	}
	return n.Value, nil
}

func listHashNative(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	l, ok := args[0].(*ast.List)
	if !ok {
		return nil, fmt.Errorf("hash: expected List, got %s", ast.DescribeValueType(args[0]))
	}
	acc := hashTaggedInt64('L', int64(len(l.Value)))
	for _, elem := range l.Value {
		eh, err := invokeHash(pf, elem, env, nil)
		if err != nil {
			return nil, err
		}
		acc = hashCombineValues(acc, eh)
	}
	return intNode(acc), nil
}

func vecHashNative(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	v, ok := args[0].(*ast.Vector)
	if !ok {
		return nil, fmt.Errorf("hash: expected Vec, got %s", ast.DescribeValueType(args[0]))
	}
	acc := hashTaggedInt64('V', int64(len(v.Value)))
	for _, elem := range v.Value {
		eh, err := invokeHash(pf, elem, env, nil)
		if err != nil {
			return nil, err
		}
		acc = hashCombineValues(acc, eh)
	}
	return intNode(acc), nil
}

func structHashNative(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	s, ok := args[0].(*ast.Struct)
	if !ok {
		return nil, fmt.Errorf("hash: expected Struct, got %s", ast.DescribeValueType(args[0]))
	}
	keys := make([]string, 0, len(s.Entries))
	for k := range s.Entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	acc := hashTaggedInt64('R', int64(len(keys)))
	for _, k := range keys {
		acc = hashCombineValues(acc, hashTaggedString('k', k))
		vh, err := invokeHash(pf, s.Entries[k].Value, env, nil)
		if err != nil {
			return nil, err
		}
		acc = hashCombineValues(acc, vh)
	}
	return intNode(acc), nil
}

func enumHashNative(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	ev, ok := args[0].(*ast.EnumValue)
	if !ok {
		return nil, fmt.Errorf("hash: expected Enum, got %s", ast.DescribeValueType(args[0]))
	}
	acc := hashTaggedString('E', ev.Def.Name.Value+"::"+ev.Variant)
	for _, arg := range ev.Args {
		ah, err := invokeHash(pf, arg, env, nil)
		if err != nil {
			return nil, err
		}
		acc = hashCombineValues(acc, ah)
	}
	return intNode(acc), nil
}

func builtinHashHandlers() *ast.BuiltinHashHandlers {
	return &ast.BuiltinHashHandlers{
		Int:       intHashNative,
		Str:       strHashNative,
		Bytes:     bytesHashNative,
		Bool:      boolHashNative,
		Nil:       nilHashNative,
		Symbol:    symbolHashNative,
		Keyword:   keywordHashNative,
		List:      listHashNative,
		Vec:       vecHashNative,
		Struct:    structHashNative,
		Option:    enumHashNative,
		Result:    enumHashNative,
		Ordering:  orderingHashNative,
		Utf8Error: utf8ErrorHashNative,
	}
}
