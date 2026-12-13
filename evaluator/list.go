package evaluator

import (
	"context"
	"fmt"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

func requireListArg(method string, idx int, node ast.Node) (*ast.List, error) {
	l, ok := node.(*ast.List)
	if !ok {
		return nil, fmt.Errorf("List.%s: argument %d: expected List, got %s", method, idx+1, ast.DescribeValueType(node))
	}
	return l, nil
}

func requireListIntArg(method string, idx int, node ast.Node) (int64, error) {
	n, ok := node.(*ast.Number)
	if !ok {
		return 0, fmt.Errorf("List.%s: argument %d: expected Int, got %s", method, idx+1, ast.DescribeValueType(node))
	}
	return n.Value, nil
}

func cloneListSlice(src []ast.Node) *ast.List {
	next := make([]ast.Node, len(src))
	copy(next, src)
	return &ast.List{
		Token: tokens.Token{Type: tokens.LPAREN, Literal: tokens.LPAREN},
		Value: next,
		Type:  ast.AListType,
	}
}

func listCountBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	l, err := requireListArg("count", 0, args[0])
	if err != nil {
		return nil, err
	}
	return intNode(int64(len(l.Value))), nil
}

func listNthBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	l, err := requireListArg("nth", 0, args[0])
	if err != nil {
		return nil, err
	}
	idx, err := requireListIntArg("nth", 1, args[1])
	if err != nil {
		return nil, err
	}
	if idx < 0 || idx >= int64(len(l.Value)) {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(l.Value[int(idx)]), nil
}

func listFirstBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	l, err := requireListArg("first", 0, args[0])
	if err != nil {
		return nil, err
	}
	if len(l.Value) == 0 {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(l.Value[0]), nil
}

func listRestBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	l, err := requireListArg("rest", 0, args[0])
	if err != nil {
		return nil, err
	}
	if len(l.Value) <= 1 {
		return cloneListSlice(nil), nil
	}
	return cloneListSlice(l.Value[1:]), nil
}

func listLastBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	l, err := requireListArg("last", 0, args[0])
	if err != nil {
		return nil, err
	}
	if len(l.Value) == 0 {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(l.Value[len(l.Value)-1]), nil
}

// listConjBuiltin prepends args[1] to the front of args[0] (Clojure PersistentList semantics).
func listConjBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	l, err := requireListArg("conj", 0, args[0])
	if err != nil {
		return nil, err
	}
	next := make([]ast.Node, 1+len(l.Value))
	next[0] = args[1]
	copy(next[1:], l.Value)
	return &ast.List{
		Token: tokens.Token{Type: tokens.LPAREN, Literal: tokens.LPAREN},
		Value: next,
		Type:  ast.AListType,
	}, nil
}

func listPeekBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	l, err := requireListArg("peek", 0, args[0])
	if err != nil {
		return nil, err
	}
	if len(l.Value) == 0 {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(l.Value[0]), nil
}

func listPopBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	l, err := requireListArg("pop", 0, args[0])
	if err != nil {
		return nil, err
	}
	if len(l.Value) == 0 {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(cloneListSlice(l.Value[1:])), nil
}

func listConcatBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, err := requireListArg("concat", 0, args[0])
	if err != nil {
		return nil, err
	}
	b, err := requireListArg("concat", 1, args[1])
	if err != nil {
		return nil, err
	}
	next := make([]ast.Node, len(a.Value)+len(b.Value))
	copy(next, a.Value)
	copy(next[len(a.Value):], b.Value)
	return &ast.List{
		Token: tokens.Token{Type: tokens.LPAREN, Literal: tokens.LPAREN},
		Value: next,
		Type:  ast.AListType,
	}, nil
}

func listReverseBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	l, err := requireListArg("reverse", 0, args[0])
	if err != nil {
		return nil, err
	}
	n := len(l.Value)
	next := make([]ast.Node, n)
	for i := 0; i < n; i++ {
		next[i] = l.Value[n-1-i]
	}
	return &ast.List{
		Token: tokens.Token{Type: tokens.LPAREN, Literal: tokens.LPAREN},
		Value: next,
		Type:  ast.AListType,
	}, nil
}

func listTakeBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	l, err := requireListArg("take", 0, args[0])
	if err != nil {
		return nil, err
	}
	n, err := requireListIntArg("take", 1, args[1])
	if err != nil {
		return nil, err
	}
	if n <= 0 {
		return cloneListSlice(nil), nil
	}
	if n >= int64(len(l.Value)) {
		return cloneListSlice(l.Value), nil
	}
	return cloneListSlice(l.Value[:int(n)]), nil
}

func listDropBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	l, err := requireListArg("drop", 0, args[0])
	if err != nil {
		return nil, err
	}
	n, err := requireListIntArg("drop", 1, args[1])
	if err != nil {
		return nil, err
	}
	if n <= 0 {
		return cloneListSlice(l.Value), nil
	}
	if n >= int64(len(l.Value)) {
		return cloneListSlice(nil), nil
	}
	return cloneListSlice(l.Value[int(n):]), nil
}

func listToVecBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	l, err := requireListArg("to_vec", 0, args[0])
	if err != nil {
		return nil, err
	}
	return cloneVecSlice(nil, l.Value), nil
}

func listMapBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	l, err := requireListArg("map", 0, args[0])
	if err != nil {
		return nil, err
	}
	fn := args[1]
	callTok := fn.GetToken()
	tc := TaskCtxFromContext(ctx)
	out := make([]ast.Node, len(l.Value))
	for i, elem := range l.Value {
		if tc != nil && tc.IsCancelled() {
			return nil, ErrTaskCancelled
		}
		mapped, err := applyCallable(fn, []ast.Node{elem}, callTok, env, tc)
		if err != nil {
			return nil, err
		}
		out[i] = mapped
	}
	return &ast.List{
		Token: tokens.Token{Type: tokens.LPAREN, Literal: tokens.LPAREN},
		Value: out,
		Type:  ast.AListType,
	}, nil
}

func listFilterBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	l, err := requireListArg("filter", 0, args[0])
	if err != nil {
		return nil, err
	}
	pred := args[1]
	callTok := pred.GetToken()
	tc := TaskCtxFromContext(ctx)
	out := make([]ast.Node, 0, len(l.Value))
	for _, elem := range l.Value {
		if tc != nil && tc.IsCancelled() {
			return nil, ErrTaskCancelled
		}
		res, err := applyCallable(pred, []ast.Node{elem}, callTok, env, tc)
		if err != nil {
			return nil, err
		}
		keep, ok := res.(*ast.Boolean)
		if !ok {
			return nil, fmt.Errorf("List.filter: predicate must return Bool, got %s", ast.DescribeValueType(res))
		}
		if keep.Value {
			out = append(out, elem)
		}
	}
	return &ast.List{
		Token: tokens.Token{Type: tokens.LPAREN, Literal: tokens.LPAREN},
		Value: out,
		Type:  ast.AListType,
	}, nil
}

func listReduceBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	l, err := requireListArg("reduce", 0, args[0])
	if err != nil {
		return nil, err
	}
	acc := args[1]
	fn := args[2]
	callTok := fn.GetToken()
	tc := TaskCtxFromContext(ctx)
	for _, elem := range l.Value {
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

func listEachBuiltin(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	l, err := requireListArg("each", 0, args[0])
	if err != nil {
		return nil, err
	}
	fn := args[1]
	callTok := fn.GetToken()
	tc := TaskCtxFromContext(ctx)
	for _, elem := range l.Value {
		if tc != nil && tc.IsCancelled() {
			return nil, ErrTaskCancelled
		}
		if _, err := applyCallable(fn, []ast.Node{elem}, callTok, env, tc); err != nil {
			return nil, err
		}
	}
	return ast.NilValue(), nil
}

func builtinListHandlers() *ast.BuiltinListHandlers {
	return &ast.BuiltinListHandlers{
		Count:   listCountBuiltin,
		Nth:     listNthBuiltin,
		First:   listFirstBuiltin,
		Rest:    listRestBuiltin,
		Last:    listLastBuiltin,
		Conj:    listConjBuiltin,
		Peek:    listPeekBuiltin,
		Pop:     listPopBuiltin,
		Concat:  listConcatBuiltin,
		Reverse: listReverseBuiltin,
		Take:    listTakeBuiltin,
		Drop:    listDropBuiltin,
		ToVec:   listToVecBuiltin,
		Map:     listMapBuiltin,
		Filter:  listFilterBuiltin,
		Reduce:  listReduceBuiltin,
		Each:    listEachBuiltin,
	}
}
