package evaluator

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

func requireMapArg(method string, idx int, node ast.Node) (*ast.Map, error) {
	m, ok := node.(*ast.Map)
	if !ok {
		return nil, fmt.Errorf("Map.%s: argument %d: expected Map, got %s", method, idx+1, ast.DescribeValueType(node))
	}
	return m, nil
}

func resolveMapHashAndEq(env *ast.Environment) (hashPF, eqPF *ast.ProtocolFn, err error) {
	hashProto := resolveRuntimeBuiltinProtocol(env, "Hash")
	if hashProto == nil || hashProto.Fns["hash"] == nil {
		return nil, nil, fmt.Errorf("Map: Hash protocol not registered")
	}
	eqProto := resolveRuntimeBuiltinProtocol(env, "Eq")
	if eqProto == nil || eqProto.Fns["="] == nil {
		return nil, nil, fmt.Errorf("Map: Eq protocol not registered")
	}
	return hashProto.Fns["hash"], eqProto.Fns["="], nil
}

func mapKeysEqual(eqPF *ast.ProtocolFn, a, b ast.Node, env *ast.Environment, tc *TaskCtx) (bool, error) {
	res, err := applyProtocolFn(eqPF, []ast.Node{a, b}, nil, env, tc, false)
	if err != nil {
		return false, err
	}
	bv, ok := res.(*ast.Boolean)
	if !ok {
		return false, fmt.Errorf("Eq.=: expected Bool, got %s", ast.DescribeValueType(res))
	}
	return bv.Value, nil
}

func mapLookupBucket(bucket []ast.MapEntry, key ast.Node, eqPF *ast.ProtocolFn, env *ast.Environment, tc *TaskCtx) (int, error) {
	for i, entry := range bucket {
		same, err := mapKeysEqual(eqPF, entry.Key, key, env, tc)
		if err != nil {
			return -1, err
		}
		if same {
			return i, nil
		}
	}
	return -1, nil
}

func cloneMapBuckets(src map[int64][]ast.MapEntry, extraCap int) map[int64][]ast.MapEntry {
	dst := make(map[int64][]ast.MapEntry, len(src)+extraCap)
	for h, bucket := range src {
		dst[h] = bucket
	}
	return dst
}

func mapAssocOne(m *ast.Map, key, val ast.Node, hashPF, eqPF *ast.ProtocolFn, env *ast.Environment, tc *TaskCtx) (*ast.Map, error) {
	h, err := invokeHash(hashPF, key, env, tc)
	if err != nil {
		return nil, err
	}
	oldBucket := m.Buckets[h]
	idx, err := mapLookupBucket(oldBucket, key, eqPF, env, tc)
	if err != nil {
		return nil, err
	}
	newBuckets := cloneMapBuckets(m.Buckets, 1)
	newSize := m.Size
	if idx >= 0 {
		copied := make([]ast.MapEntry, len(oldBucket))
		copy(copied, oldBucket)
		copied[idx] = ast.MapEntry{Key: key, Value: val, Hash: h}
		newBuckets[h] = copied
	} else {
		copied := make([]ast.MapEntry, len(oldBucket)+1)
		copy(copied, oldBucket)
		copied[len(oldBucket)] = ast.MapEntry{Key: key, Value: val, Hash: h}
		newBuckets[h] = copied
		newSize++
	}
	return &ast.Map{
		Token:   m.Token,
		Buckets: newBuckets,
		Size:    newSize,
		Type:    m.Type,
	}, nil
}

func mapEmptyBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	return ast.NewEmptyMap(ast.AMapType), nil
}

func mapFromBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	vec, ok := args[0].(*ast.Vector)
	if !ok {
		return nil, fmt.Errorf("Map.from: argument 1: expected Vec, got %s", ast.DescribeValueType(args[0]))
	}
	if len(vec.Value) == 0 {
		return ast.NewEmptyMap(ast.AMapType), nil
	}
	hashPF, eqPF, err := resolveMapHashAndEq(env)
	if err != nil {
		return nil, err
	}
	tc := TaskCtxFromContext(ctx)
	buckets := make(map[int64][]ast.MapEntry, len(vec.Value))
	size := 0
	for i, item := range vec.Value {
		if tc != nil && tc.IsCancelled() {
			return nil, ErrTaskCancelled
		}
		pair, ok := item.(*ast.Vector)
		if !ok || len(pair.Value) != 2 {
			return nil, fmt.Errorf("Map.from: element %d must be a [key val] pair", i)
		}
		k, v := pair.Value[0], pair.Value[1]
		h, err := invokeHash(hashPF, k, env, tc)
		if err != nil {
			return nil, err
		}
		bucket := buckets[h]
		idx, err := mapLookupBucket(bucket, k, eqPF, env, tc)
		if err != nil {
			return nil, err
		}
		if idx >= 0 {
			// Duplicate key: last entry wins.
			bucket[idx] = ast.MapEntry{Key: k, Value: v, Hash: h}
		} else {
			buckets[h] = append(bucket, ast.MapEntry{Key: k, Value: v, Hash: h})
			size++
		}
	}
	return &ast.Map{
		Token:   &tokens.Token{Type: "map", Literal: "Map{}"},
		Buckets: buckets,
		Size:    size,
		Type:    ast.AMapType,
	}, nil
}

func mapGetBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	m, err := requireMapArg("get", 0, args[0])
	if err != nil {
		return nil, err
	}
	if m.Size == 0 {
		return ast.NoneValue(), nil
	}
	hashPF, eqPF, err := resolveMapHashAndEq(env)
	if err != nil {
		return nil, err
	}
	tc := TaskCtxFromContext(ctx)
	h, err := invokeHash(hashPF, args[1], env, tc)
	if err != nil {
		return nil, err
	}
	bucket := m.Buckets[h]
	idx, err := mapLookupBucket(bucket, args[1], eqPF, env, tc)
	if err != nil {
		return nil, err
	}
	if idx < 0 {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(bucket[idx].Value), nil
}

func mapHasBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	m, err := requireMapArg("has?", 0, args[0])
	if err != nil {
		return nil, err
	}
	if m.Size == 0 {
		return boolNode(false), nil
	}
	hashPF, eqPF, err := resolveMapHashAndEq(env)
	if err != nil {
		return nil, err
	}
	tc := TaskCtxFromContext(ctx)
	h, err := invokeHash(hashPF, args[1], env, tc)
	if err != nil {
		return nil, err
	}
	idx, err := mapLookupBucket(m.Buckets[h], args[1], eqPF, env, tc)
	if err != nil {
		return nil, err
	}
	return boolNode(idx >= 0), nil
}

func mapAssocBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	m, err := requireMapArg("assoc", 0, args[0])
	if err != nil {
		return nil, err
	}
	hashPF, eqPF, err := resolveMapHashAndEq(env)
	if err != nil {
		return nil, err
	}
	return mapAssocOne(m, args[1], args[2], hashPF, eqPF, env, TaskCtxFromContext(ctx))
}

func mapDissocBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	m, err := requireMapArg("dissoc", 0, args[0])
	if err != nil {
		return nil, err
	}
	if m.Size == 0 {
		return m, nil
	}
	hashPF, eqPF, err := resolveMapHashAndEq(env)
	if err != nil {
		return nil, err
	}
	tc := TaskCtxFromContext(ctx)
	h, err := invokeHash(hashPF, args[1], env, tc)
	if err != nil {
		return nil, err
	}
	oldBucket := m.Buckets[h]
	idx, err := mapLookupBucket(oldBucket, args[1], eqPF, env, tc)
	if err != nil {
		return nil, err
	}
	if idx < 0 {
		return m, nil
	}
	newBuckets := cloneMapBuckets(m.Buckets, 0)
	if len(oldBucket) == 1 {
		delete(newBuckets, h)
	} else {
		copied := make([]ast.MapEntry, 0, len(oldBucket)-1)
		copied = append(copied, oldBucket[:idx]...)
		copied = append(copied, oldBucket[idx+1:]...)
		newBuckets[h] = copied
	}
	return &ast.Map{
		Token:   m.Token,
		Buckets: newBuckets,
		Size:    m.Size - 1,
		Type:    m.Type,
	}, nil
}

func mapEntriesBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	m, err := requireMapArg("entries", 0, args[0])
	if err != nil {
		return nil, err
	}
	items := make([]ast.Node, 0, m.Size)
	for _, bucket := range m.Buckets {
		for _, entry := range bucket {
			items = append(items, &ast.Vector{
				Token: &tokens.Token{Type: tokens.LBRACKET, Literal: tokens.LBRACKET},
				Value: []ast.Node{entry.Key, entry.Value},
				Type:  ast.AVecType,
			})
		}
	}
	return &ast.Vector{
		Token: &tokens.Token{Type: tokens.LBRACKET, Literal: tokens.LBRACKET},
		Value: items,
		Type:  ast.AVecType,
	}, nil
}

func mapKeysBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	m, err := requireMapArg("keys", 0, args[0])
	if err != nil {
		return nil, err
	}
	items := make([]ast.Node, 0, m.Size)
	for _, bucket := range m.Buckets {
		for _, entry := range bucket {
			items = append(items, entry.Key)
		}
	}
	return &ast.Vector{
		Token: &tokens.Token{Type: tokens.LBRACKET, Literal: tokens.LBRACKET},
		Value: items,
		Type:  ast.AVecType,
	}, nil
}

func mapValuesBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	m, err := requireMapArg("values", 0, args[0])
	if err != nil {
		return nil, err
	}
	items := make([]ast.Node, 0, m.Size)
	for _, bucket := range m.Buckets {
		for _, entry := range bucket {
			items = append(items, entry.Value)
		}
	}
	return &ast.Vector{
		Token: &tokens.Token{Type: tokens.LBRACKET, Literal: tokens.LBRACKET},
		Value: items,
		Type:  ast.AVecType,
	}, nil
}

func mapCountBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	m, err := requireMapArg("count", 0, args[0])
	if err != nil {
		return nil, err
	}
	return intNode(int64(m.Size)), nil
}

func mapMergeBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	left, err := requireMapArg("merge", 0, args[0])
	if err != nil {
		return nil, err
	}
	right, err := requireMapArg("merge", 1, args[1])
	if err != nil {
		return nil, err
	}
	if right.Size == 0 {
		return left, nil
	}
	if left.Size == 0 {
		return right, nil
	}
	_, eqPF, err := resolveMapHashAndEq(env)
	if err != nil {
		return nil, err
	}
	tc := TaskCtxFromContext(ctx)
	buckets := make(map[int64][]ast.MapEntry, len(left.Buckets)+len(right.Buckets))
	for h, b := range left.Buckets {
		cp := make([]ast.MapEntry, len(b))
		copy(cp, b)
		buckets[h] = cp
	}
	size := left.Size
	for h, rBucket := range right.Buckets {
		for _, entry := range rBucket {
			if tc != nil && tc.IsCancelled() {
				return nil, ErrTaskCancelled
			}
			lBucket := buckets[h]
			idx, err := mapLookupBucket(lBucket, entry.Key, eqPF, env, tc)
			if err != nil {
				return nil, err
			}
			if idx >= 0 {
				// Right-hand map wins on key collision.
				lBucket[idx] = entry
			} else {
				buckets[h] = append(lBucket, entry)
				size++
			}
		}
	}
	return &ast.Map{
		Token:   left.Token,
		Buckets: buckets,
		Size:    size,
		Type:    left.Type,
	}, nil
}

func mapEqNative(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.Map)
	b, okB := args[1].(*ast.Map)
	if !okA || !okB {
		return boolNode(false), nil
	}
	if a.Size != b.Size {
		return boolNode(false), nil
	}
	for h, aBucket := range a.Buckets {
		bBucket := b.Buckets[h]
		if len(bBucket) == 0 {
			return boolNode(false), nil
		}
		for _, aEntry := range aBucket {
			idx, err := mapLookupBucket(bBucket, aEntry.Key, pf, env, nil)
			if err != nil {
				return nil, err
			}
			if idx < 0 {
				return boolNode(false), nil
			}
			sameVal, err := mapKeysEqual(pf, aEntry.Value, bBucket[idx].Value, env, nil)
			if err != nil {
				return nil, err
			}
			if !sameVal {
				return boolNode(false), nil
			}
		}
	}
	return boolNode(true), nil
}

func mapToStrNative(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	m, ok := args[0].(*ast.Map)
	if !ok {
		return nil, fmt.Errorf("to_str: expected Map, got %s", ast.DescribeValueType(args[0]))
	}
	if m.Size == 0 {
		return strValNode("Map{}"), nil
	}
	parts := make([]string, 0, m.Size)
	for _, bucket := range m.Buckets {
		for _, entry := range bucket {
			kStr, err := invokeToStrElem(pf, entry.Key, env, "map key")
			if err != nil {
				return nil, err
			}
			vStr, err := invokeToStrElem(pf, entry.Value, env, "map value")
			if err != nil {
				return nil, err
			}
			parts = append(parts, kStr+" "+vStr)
		}
	}
	sort.Strings(parts)
	return strValNode("Map{" + strings.Join(parts, " ") + "}"), nil
}

func builtinMapHandlers() *ast.BuiltinMapHandlers {
	return &ast.BuiltinMapHandlers{
		Empty:   mapEmptyBuiltin,
		From:    mapFromBuiltin,
		Get:     mapGetBuiltin,
		Has:     mapHasBuiltin,
		Assoc:   mapAssocBuiltin,
		Dissoc:  mapDissocBuiltin,
		Entries: mapEntriesBuiltin,
		Keys:    mapKeysBuiltin,
		Values:  mapValuesBuiltin,
		Count:   mapCountBuiltin,
		Merge:   mapMergeBuiltin,
	}
}
