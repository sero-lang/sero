package evaluator

import (
	"context"
	"fmt"
	"sort"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

func requireVecArg(method string, idx int, node ast.Node) (*ast.Vector, error) {
	vec, ok := node.(*ast.Vector)
	if !ok {
		return nil, fmt.Errorf("Vec.%s: argument %d: expected Vec, got %s", method, idx+1, ast.DescribeValueType(node))
	}
	return vec, nil
}

func requireVecIntArg(method string, idx int, node ast.Node) (int64, error) {
	n, ok := node.(*ast.Number)
	if !ok {
		return 0, fmt.Errorf("Vec.%s: argument %d: expected Int, got %s", method, idx+1, ast.DescribeValueType(node))
	}
	return n.Value, nil
}

func cloneVecSlice(tok *tokens.Token, src []ast.Node) *ast.Vector {
	next := make([]ast.Node, len(src))
	copy(next, src)
	if tok == nil {
		tok = &tokens.Token{Type: tokens.LBRACKET, Literal: tokens.LBRACKET}
	}
	return &ast.Vector{
		Token: tok,
		Value: next,
		Type:  ast.AVecType,
	}
}

func vecCountBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	vec, err := requireVecArg("count", 0, args[0])
	if err != nil {
		return nil, err
	}
	return intNode(int64(len(vec.Value))), nil
}

func vecNthBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	vec, err := requireVecArg("nth", 0, args[0])
	if err != nil {
		return nil, err
	}
	idx, err := requireVecIntArg("nth", 1, args[1])
	if err != nil {
		return nil, err
	}
	if idx < 0 || idx >= int64(len(vec.Value)) {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(vec.Value[int(idx)]), nil
}

func vecAssocBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	vec, err := requireVecArg("assoc", 0, args[0])
	if err != nil {
		return nil, err
	}
	idx, err := requireVecIntArg("assoc", 1, args[1])
	if err != nil {
		return nil, err
	}
	if idx < 0 || idx >= int64(len(vec.Value)) {
		return ast.NoneValue(), nil
	}
	next := make([]ast.Node, len(vec.Value))
	copy(next, vec.Value)
	next[int(idx)] = args[2]
	return ast.SomeValue(&ast.Vector{
		Token: vec.Token,
		Value: next,
		Type:  ast.AVecType,
	}), nil
}

func vecConjBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	vec, err := requireVecArg("conj", 0, args[0])
	if err != nil {
		return nil, err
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

func vecFirstBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	vec, err := requireVecArg("first", 0, args[0])
	if err != nil {
		return nil, err
	}
	if len(vec.Value) == 0 {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(vec.Value[0]), nil
}

func vecRestBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	vec, err := requireVecArg("rest", 0, args[0])
	if err != nil {
		return nil, err
	}
	if len(vec.Value) <= 1 {
		return cloneVecSlice(vec.Token, nil), nil
	}
	return cloneVecSlice(vec.Token, vec.Value[1:]), nil
}

func vecLastBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	vec, err := requireVecArg("last", 0, args[0])
	if err != nil {
		return nil, err
	}
	if len(vec.Value) == 0 {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(vec.Value[len(vec.Value)-1]), nil
}

func vecPeekBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	vec, err := requireVecArg("peek", 0, args[0])
	if err != nil {
		return nil, err
	}
	if len(vec.Value) == 0 {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(vec.Value[len(vec.Value)-1]), nil
}

func vecPopBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	vec, err := requireVecArg("pop", 0, args[0])
	if err != nil {
		return nil, err
	}
	if len(vec.Value) == 0 {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(cloneVecSlice(vec.Token, vec.Value[:len(vec.Value)-1])), nil
}

func vecConcatBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, err := requireVecArg("concat", 0, args[0])
	if err != nil {
		return nil, err
	}
	b, err := requireVecArg("concat", 1, args[1])
	if err != nil {
		return nil, err
	}
	next := make([]ast.Node, len(a.Value)+len(b.Value))
	copy(next, a.Value)
	copy(next[len(a.Value):], b.Value)
	return &ast.Vector{
		Token: a.Token,
		Value: next,
		Type:  ast.AVecType,
	}, nil
}

func vecReverseBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	vec, err := requireVecArg("reverse", 0, args[0])
	if err != nil {
		return nil, err
	}
	n := len(vec.Value)
	next := make([]ast.Node, n)
	for i := 0; i < n; i++ {
		next[i] = vec.Value[n-1-i]
	}
	return &ast.Vector{
		Token: vec.Token,
		Value: next,
		Type:  ast.AVecType,
	}, nil
}

func vecTakeBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	vec, err := requireVecArg("take", 0, args[0])
	if err != nil {
		return nil, err
	}
	n, err := requireVecIntArg("take", 1, args[1])
	if err != nil {
		return nil, err
	}
	if n <= 0 {
		return cloneVecSlice(vec.Token, nil), nil
	}
	if n >= int64(len(vec.Value)) {
		return cloneVecSlice(vec.Token, vec.Value), nil
	}
	return cloneVecSlice(vec.Token, vec.Value[:int(n)]), nil
}

func vecDropBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	vec, err := requireVecArg("drop", 0, args[0])
	if err != nil {
		return nil, err
	}
	n, err := requireVecIntArg("drop", 1, args[1])
	if err != nil {
		return nil, err
	}
	if n <= 0 {
		return cloneVecSlice(vec.Token, vec.Value), nil
	}
	if n >= int64(len(vec.Value)) {
		return cloneVecSlice(vec.Token, nil), nil
	}
	return cloneVecSlice(vec.Token, vec.Value[int(n):]), nil
}

func vecSubvecBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	vec, err := requireVecArg("subvec", 0, args[0])
	if err != nil {
		return nil, err
	}
	start, err := requireVecIntArg("subvec", 1, args[1])
	if err != nil {
		return nil, err
	}
	end, err := requireVecIntArg("subvec", 2, args[2])
	if err != nil {
		return nil, err
	}
	if start < 0 || end < start || end > int64(len(vec.Value)) {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(cloneVecSlice(vec.Token, vec.Value[int(start):int(end)])), nil
}

func vecToListBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	vec, err := requireVecArg("to_list", 0, args[0])
	if err != nil {
		return nil, err
	}
	items := make([]ast.Node, len(vec.Value))
	copy(items, vec.Value)
	return &ast.List{
		Token: tokens.Token{Type: tokens.LPAREN, Literal: tokens.LPAREN},
		Value: items,
		Type:  ast.AListType,
	}, nil
}

func vecMapBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	vec, err := requireVecArg("map", 0, args[0])
	if err != nil {
		return nil, err
	}
	fn := args[1]
	callTok := fn.GetToken()
	tc := TaskCtxFromContext(ctx)
	out := make([]ast.Node, len(vec.Value))
	for i, elem := range vec.Value {
		if tc != nil && tc.IsCancelled() {
			return nil, ErrTaskCancelled
		}
		mapped, err := applyCallable(fn, []ast.Node{elem}, callTok, env, tc)
		if err != nil {
			return nil, err
		}
		out[i] = mapped
	}
	return &ast.Vector{
		Token: vec.Token,
		Value: out,
		Type:  ast.AVecType,
	}, nil
}

func vecFilterBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	vec, err := requireVecArg("filter", 0, args[0])
	if err != nil {
		return nil, err
	}
	pred := args[1]
	callTok := pred.GetToken()
	tc := TaskCtxFromContext(ctx)
	out := make([]ast.Node, 0, len(vec.Value))
	for _, elem := range vec.Value {
		if tc != nil && tc.IsCancelled() {
			return nil, ErrTaskCancelled
		}
		res, err := applyCallable(pred, []ast.Node{elem}, callTok, env, tc)
		if err != nil {
			return nil, err
		}
		keep, ok := res.(*ast.Boolean)
		if !ok {
			return nil, fmt.Errorf("Vec.filter: predicate must return Bool, got %s", ast.DescribeValueType(res))
		}
		if keep.Value {
			out = append(out, elem)
		}
	}
	return &ast.Vector{
		Token: vec.Token,
		Value: out,
		Type:  ast.AVecType,
	}, nil
}

func vecReduceBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	vec, err := requireVecArg("reduce", 0, args[0])
	if err != nil {
		return nil, err
	}
	acc := args[1]
	fn := args[2]
	callTok := fn.GetToken()
	tc := TaskCtxFromContext(ctx)
	for _, elem := range vec.Value {
		if tc != nil && tc.IsCancelled() {
			return nil, ErrTaskCancelled
		}
		next, err := applyCallable(fn, []ast.Node{acc, elem}, callTok, env, tc)
		if err != nil {
			return nil, err
		}
		acc = next
	}
	return acc, nil
}

func vecEachBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	vec, err := requireVecArg("each", 0, args[0])
	if err != nil {
		return nil, err
	}
	fn := args[1]
	callTok := fn.GetToken()
	tc := TaskCtxFromContext(ctx)
	for _, elem := range vec.Value {
		if tc != nil && tc.IsCancelled() {
			return nil, ErrTaskCancelled
		}
		if _, err := applyCallable(fn, []ast.Node{elem}, callTok, env, tc); err != nil {
			return nil, err
		}
	}
	return ast.NilValue(), nil
}

func vecSortBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	vec, err := requireVecArg("sort", 0, args[0])
	if err != nil {
		return nil, err
	}
	out := make([]ast.Node, len(vec.Value))
	copy(out, vec.Value)
	if len(out) <= 1 {
		return &ast.Vector{Token: vec.Token, Value: out, Type: ast.AVecType}, nil
	}
	ordProto := resolveRuntimeBuiltinProtocol(env, "Ord")
	if ordProto == nil {
		return nil, fmt.Errorf("Vec.sort: Ord protocol not registered")
	}
	cmpPF := ordProto.Fns["cmp"]
	tc := TaskCtxFromContext(ctx)
	var sortErr error
	sort.SliceStable(out, func(i, j int) bool {
		if sortErr != nil {
			return false
		}
		if tc != nil && tc.IsCancelled() {
			sortErr = ErrTaskCancelled
			return false
		}
		c, cmpErr := invokeOrdCmp(cmpPF, out[i], out[j], env, tc)
		if cmpErr != nil {
			sortErr = cmpErr
			return false
		}
		return c < 0
	})
	if sortErr != nil {
		return nil, sortErr
	}
	return &ast.Vector{Token: vec.Token, Value: out, Type: ast.AVecType}, nil
}

func vecSortByBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	vec, err := requireVecArg("sort_by", 0, args[0])
	if err != nil {
		return nil, err
	}
	cmpFn := args[1]
	callTok := cmpFn.GetToken()
	out := make([]ast.Node, len(vec.Value))
	copy(out, vec.Value)
	if len(out) <= 1 {
		return &ast.Vector{Token: vec.Token, Value: out, Type: ast.AVecType}, nil
	}
	tc := TaskCtxFromContext(ctx)
	var sortErr error
	sort.SliceStable(out, func(i, j int) bool {
		if sortErr != nil {
			return false
		}
		if tc != nil && tc.IsCancelled() {
			sortErr = ErrTaskCancelled
			return false
		}
		res, callErr := applyCallable(cmpFn, []ast.Node{out[i], out[j]}, callTok, env, tc)
		if callErr != nil {
			sortErr = callErr
			return false
		}
		c, ordErr := orderingToInt(res)
		if ordErr != nil {
			sortErr = fmt.Errorf("Vec.sort_by: %v", ordErr)
			return false
		}
		return c < 0
	})
	if sortErr != nil {
		return nil, sortErr
	}
	return &ast.Vector{Token: vec.Token, Value: out, Type: ast.AVecType}, nil
}

func builtinVecHandlers() *ast.BuiltinVecHandlers {
	return &ast.BuiltinVecHandlers{
		Count:   vecCountBuiltin,
		Nth:     vecNthBuiltin,
		Assoc:   vecAssocBuiltin,
		Conj:    vecConjBuiltin,
		First:   vecFirstBuiltin,
		Rest:    vecRestBuiltin,
		Last:    vecLastBuiltin,
		Peek:    vecPeekBuiltin,
		Pop:     vecPopBuiltin,
		Concat:  vecConcatBuiltin,
		Reverse: vecReverseBuiltin,
		Take:    vecTakeBuiltin,
		Drop:    vecDropBuiltin,
		Subvec:  vecSubvecBuiltin,
		ToList:  vecToListBuiltin,
		Map:     vecMapBuiltin,
		Filter:  vecFilterBuiltin,
		Reduce:  vecReduceBuiltin,
		Each:    vecEachBuiltin,
		Sort:    vecSortBuiltin,
		SortBy:  vecSortByBuiltin,
	}
}
