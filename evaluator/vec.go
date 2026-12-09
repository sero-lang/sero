package evaluator

import (
	"fmt"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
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
	}
}
