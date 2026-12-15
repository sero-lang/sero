package evaluator

import (
	"bytes"
	"cmp"
	"fmt"
	"sort"

	"github.com/sero-lang/sero/ast"
)

func intOrdNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.Number)
	b, okB := args[1].(*ast.Number)
	if !okA || !okB {
		return nil, fmt.Errorf("Ord.cmp: expected Int arguments")
	}
	return ast.OrderingFromCmp(cmp.Compare(a.Value, b.Value)), nil
}

func floatOrdNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.Float)
	b, okB := args[1].(*ast.Float)
	if !okA || !okB {
		return nil, fmt.Errorf("Ord.cmp: expected Float arguments")
	}
	// Go cmp.Compare total ordering: NaN < -Inf < ... < +Inf, NaN == NaN, -0.0 == 0.0.
	return ast.OrderingFromCmp(cmp.Compare(a.Value, b.Value)), nil
}

func strOrdNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.String)
	b, okB := args[1].(*ast.String)
	if !okA || !okB {
		return nil, fmt.Errorf("Ord.cmp: expected Str arguments")
	}
	return ast.OrderingFromCmp(cmp.Compare(a.Value, b.Value)), nil
}

func bytesOrdNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.Bytes)
	b, okB := args[1].(*ast.Bytes)
	if !okA || !okB {
		return nil, fmt.Errorf("Ord.cmp: expected Bytes arguments")
	}
	return ast.OrderingFromCmp(bytes.Compare(a.Value, b.Value)), nil
}

func boolOrdNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.Boolean)
	b, okB := args[1].(*ast.Boolean)
	if !okA || !okB {
		return nil, fmt.Errorf("Ord.cmp: expected Bool arguments")
	}
	if a.Value == b.Value {
		return ast.EqualValue(), nil
	}
	if !a.Value {
		return ast.LessValue(), nil
	}
	return ast.GreaterValue(), nil
}

func nilOrdNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	_, okA := args[0].(*ast.Nil)
	_, okB := args[1].(*ast.Nil)
	if !okA || !okB {
		return nil, fmt.Errorf("Ord.cmp: expected Nil arguments")
	}
	return ast.EqualValue(), nil
}

func symbolOrdNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.Symbol)
	b, okB := args[1].(*ast.Symbol)
	if !okA || !okB {
		return nil, fmt.Errorf("Ord.cmp: expected Symbol arguments")
	}
	return ast.OrderingFromCmp(cmp.Compare(a.Value, b.Value)), nil
}

func keywordOrdNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.Keyword)
	b, okB := args[1].(*ast.Keyword)
	if !okA || !okB {
		return nil, fmt.Errorf("Ord.cmp: expected Keyword arguments")
	}
	return ast.OrderingFromCmp(cmp.Compare(a.Value, b.Value)), nil
}

func utf8ErrorOrdNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.NominalValue)
	b, okB := args[1].(*ast.NominalValue)
	if !okA || !okB || a.Def != ast.Utf8ErrorDef || b.Def != ast.Utf8ErrorDef {
		return nil, fmt.Errorf("Ord.cmp: expected Utf8Error arguments")
	}
	offA, errA := utf8ErrorOffset(a)
	offB, errB := utf8ErrorOffset(b)
	if errA != nil || errB != nil {
		return nil, fmt.Errorf("Ord.cmp: invalid Utf8Error")
	}
	return ast.OrderingFromCmp(cmp.Compare(offA, offB)), nil
}

func orderingRank(v string) int {
	switch v {
	case "Less":
		return 0
	case "Equal":
		return 1
	case "Greater":
		return 2
	default:
		return 3
	}
}

func orderingOrdNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.EnumValue)
	b, okB := args[1].(*ast.EnumValue)
	if !okA || !okB || a.Def != ast.OrderingDef || b.Def != ast.OrderingDef {
		return nil, fmt.Errorf("Ord.cmp: expected Ordering arguments")
	}
	return ast.OrderingFromCmp(cmp.Compare(orderingRank(a.Variant), orderingRank(b.Variant))), nil
}

func enumVariantRank(def *ast.EnumDef, name string) int {
	for i, v := range def.Variants {
		if v.Name == name {
			return i
		}
	}
	return len(def.Variants)
}

func orderingToInt(node ast.Node) (int, error) {
	ev, ok := node.(*ast.EnumValue)
	if !ok || ev.Def != ast.OrderingDef {
		return 0, fmt.Errorf("Ord.cmp: expected Ordering, got %s", ast.DescribeValueType(node))
	}
	switch ev.Variant {
	case "Less":
		return -1, nil
	case "Equal":
		return 0, nil
	case "Greater":
		return 1, nil
	default:
		return 0, fmt.Errorf("Ord.cmp: invalid Ordering variant %s", ev.Variant)
	}
}

func invokeOrdCmp(cmpPF *ast.ProtocolFn, a, b ast.Node, env *ast.Environment, tc *TaskCtx) (int, error) {
	res, err := applyProtocolFn(cmpPF, []ast.Node{a, b}, nil, env, tc, false)
	if err != nil {
		return 0, err
	}
	return orderingToInt(res)
}

func listOrdNative(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.List)
	b, okB := args[1].(*ast.List)
	if !okA || !okB {
		return nil, fmt.Errorf("Ord.cmp: expected List arguments")
	}
	minLen := len(a.Value)
	if len(b.Value) < minLen {
		minLen = len(b.Value)
	}
	for i := 0; i < minLen; i++ {
		c, err := invokeOrdCmp(pf, a.Value[i], b.Value[i], env, nil)
		if err != nil {
			return nil, err
		}
		if c != 0 {
			return ast.OrderingFromCmp(c), nil
		}
	}
	return ast.OrderingFromCmp(cmp.Compare(len(a.Value), len(b.Value))), nil
}

func vecOrdNative(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.Vector)
	b, okB := args[1].(*ast.Vector)
	if !okA || !okB {
		return nil, fmt.Errorf("Ord.cmp: expected Vec arguments")
	}
	minLen := len(a.Value)
	if len(b.Value) < minLen {
		minLen = len(b.Value)
	}
	for i := 0; i < minLen; i++ {
		c, err := invokeOrdCmp(pf, a.Value[i], b.Value[i], env, nil)
		if err != nil {
			return nil, err
		}
		if c != 0 {
			return ast.OrderingFromCmp(c), nil
		}
	}
	return ast.OrderingFromCmp(cmp.Compare(len(a.Value), len(b.Value))), nil
}

func structOrdNative(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.Struct)
	b, okB := args[1].(*ast.Struct)
	if !okA || !okB {
		return nil, fmt.Errorf("Ord.cmp: expected Struct arguments")
	}
	keysA := make([]string, 0, len(a.Entries))
	for k := range a.Entries {
		keysA = append(keysA, k)
	}
	sort.Strings(keysA)
	keysB := make([]string, 0, len(b.Entries))
	for k := range b.Entries {
		keysB = append(keysB, k)
	}
	sort.Strings(keysB)

	minLen := len(keysA)
	if len(keysB) < minLen {
		minLen = len(keysB)
	}
	for i := 0; i < minLen; i++ {
		if c := cmp.Compare(keysA[i], keysB[i]); c != 0 {
			return ast.OrderingFromCmp(c), nil
		}
		c, err := invokeOrdCmp(pf, a.Entries[keysA[i]].Value, b.Entries[keysB[i]].Value, env, nil)
		if err != nil {
			return nil, err
		}
		if c != 0 {
			return ast.OrderingFromCmp(c), nil
		}
	}
	return ast.OrderingFromCmp(cmp.Compare(len(keysA), len(keysB))), nil
}

func enumOrdNative(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.EnumValue)
	b, okB := args[1].(*ast.EnumValue)
	if !okA || !okB || a.Def != b.Def {
		return nil, fmt.Errorf("Ord.cmp: expected matching Enum arguments")
	}
	if a.Variant != b.Variant {
		return ast.OrderingFromCmp(cmp.Compare(enumVariantRank(a.Def, a.Variant), enumVariantRank(b.Def, b.Variant))), nil
	}
	minLen := len(a.Args)
	if len(b.Args) < minLen {
		minLen = len(b.Args)
	}
	for i := 0; i < minLen; i++ {
		c, err := invokeOrdCmp(pf, a.Args[i], b.Args[i], env, nil)
		if err != nil {
			return nil, err
		}
		if c != 0 {
			return ast.OrderingFromCmp(c), nil
		}
	}
	return ast.OrderingFromCmp(cmp.Compare(len(a.Args), len(b.Args))), nil
}

func ordDefaultCmp(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (int, error) {
	cmpPF := pf.Protocol.Fns["cmp"]
	if cmpPF == nil {
		if liveOrd := resolveRuntimeBuiltinProtocol(env, "Ord"); liveOrd != nil {
			cmpPF = liveOrd.Fns["cmp"]
		}
	}
	if cmpPF == nil {
		return 0, fmt.Errorf("Ord.%s: missing cmp protocol dispatcher", pf.Name)
	}
	return invokeOrdCmp(cmpPF, args[0], args[1], env, nil)
}

func ordDefaultLt(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	c, err := ordDefaultCmp(pf, args, env)
	if err != nil {
		return nil, err
	}
	return boolNode(c < 0), nil
}

func ordDefaultLte(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	c, err := ordDefaultCmp(pf, args, env)
	if err != nil {
		return nil, err
	}
	return boolNode(c <= 0), nil
}

func ordDefaultGt(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	c, err := ordDefaultCmp(pf, args, env)
	if err != nil {
		return nil, err
	}
	return boolNode(c > 0), nil
}

func ordDefaultGte(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	c, err := ordDefaultCmp(pf, args, env)
	if err != nil {
		return nil, err
	}
	return boolNode(c >= 0), nil
}

func ordDefaultMin(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	c, err := ordDefaultCmp(pf, args, env)
	if err != nil {
		return nil, err
	}
	if c > 0 {
		return args[1], nil
	}
	return args[0], nil
}

func ordDefaultMax(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	c, err := ordDefaultCmp(pf, args, env)
	if err != nil {
		return nil, err
	}
	if c < 0 {
		return args[1], nil
	}
	return args[0], nil
}

// crossVariantOrdResult orders two values of different runtime union variants
// deterministically by their canonical runtime dispatch tag.
func crossVariantOrdResult(methodName string, a, b ast.Node) (ast.Node, bool) {
	tagA, _ := ast.RuntimeTypeTag(a)
	tagB, _ := ast.RuntimeTypeTag(b)
	c := cmp.Compare(tagA, tagB)
	switch methodName {
	case "cmp":
		return ast.OrderingFromCmp(c), true
	case "<":
		return boolNode(c < 0), true
	case "<=":
		return boolNode(c <= 0), true
	case ">":
		return boolNode(c > 0), true
	case ">=":
		return boolNode(c >= 0), true
	case "min":
		if c > 0 {
			return b, true
		}
		return a, true
	case "max":
		if c < 0 {
			return b, true
		}
		return a, true
	default:
		return nil, false
	}
}

func builtinOrdHandlers() *ast.BuiltinOrdHandlers {
	return &ast.BuiltinOrdHandlers{
		Int:        intOrdNative,
		Float:      floatOrdNative,
		Str:        strOrdNative,
		Bytes:      bytesOrdNative,
		Bool:       boolOrdNative,
		Nil:        nilOrdNative,
		Symbol:     symbolOrdNative,
		Keyword:    keywordOrdNative,
		List:       listOrdNative,
		Vec:        vecOrdNative,
		Struct:     structOrdNative,
		Option:     enumOrdNative,
		Result:     enumOrdNative,
		Ordering:   orderingOrdNative,
		Utf8Error:  utf8ErrorOrdNative,
		DefaultLt:  ordDefaultLt,
		DefaultLte: ordDefaultLte,
		DefaultGt:  ordDefaultGt,
		DefaultGte: ordDefaultGte,
		DefaultMin: ordDefaultMin,
		DefaultMax: ordDefaultMax,
	}
}
