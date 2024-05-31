package evaluator

import (
	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

func appendList(list ast.Node, item ast.Node) ast.Node {
	l, ok := list.(*ast.List)
	if !ok {
		panic("expected a list")
	}
	i, ok := item.(*ast.List)
	if !ok {
		panic("expected a list")
	}
	l.Value = append(l.Value, i.Value...)
	return l
}

func Append(l *ast.List, env *ast.Environment) ast.Node {
	return evalReduce(appendList, l, &ast.List{}, env)
}

func LoadBuiltins(env *ast.Environment) *ast.Environment {
	env.Set("append", &ast.BuiltIn{Token: &tokens.Token{Type: "builtin", Literal: "append"}, EvalFn: Append})
	return env
}
