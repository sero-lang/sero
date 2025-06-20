package evaluator

import (
	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

func appendList(list ast.Node, item ast.Node) ast.Node {
	// fmt.Println("-------->", list, item)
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

func Append(l *ast.List) ast.Node {
	return evalReduce(appendList, l, &ast.List{})
}

func Equal(params *ast.List) ast.Node {
	val := &ast.Boolean{Value: false}
	first := ast.Car(params)
	second := ast.Car(ast.Cdr(params))

	switch first.(type) {
	case *ast.Number:
		a, ok := first.(*ast.Number)
		b, ok := second.(*ast.Number)
		if !ok {
			return val
		}
		return &ast.Boolean{Value: a.Value == b.Value}
	case *ast.String:
		a, ok := first.(*ast.String)
		b, ok := second.(*ast.String)
		if !ok {
			return val
		}
		return &ast.Boolean{Value: a.Value == b.Value}
	case *ast.Nil:
		_, ok := first.(*ast.Nil)
		_, ok = second.(*ast.Nil)
		if !ok {
			return val
		}
		return &ast.Boolean{Value: true}
	case *ast.Keyword:
		a, ok := first.(*ast.Keyword)
		b, ok := second.(*ast.Keyword)
		if !ok {
			return val
		}
		return &ast.Boolean{Value: a.Value == b.Value}
	case *ast.Symbol:
		a, ok := first.(*ast.Symbol)
		b, ok := second.(*ast.Symbol)
		if !ok {
			return val
		}
		return &ast.Boolean{Value: a.Value == b.Value}
	}
	return val
}

func Identity(params *ast.List, env *ast.Environment) ast.Node {
	return Eval(ast.Car(params), env, nil)
}

func Add(params *ast.List, env *ast.Environment) ast.Node {
	return evalReduce(ast.Add, params, &ast.Number{Value: 0})
}

func Sub(params *ast.List, env *ast.Environment) ast.Node {
	return evalReduce(ast.Sub, ast.Cdr(params), Eval(ast.Car(params), env, nil))
}

func Concat(params *ast.List) ast.Node {
	return evalReduce(ast.Concat, params, &ast.String{Value: ""})
}

func evalReduce(reducer Reducer, list *ast.List, start ast.Node) ast.Node {
	acc := start
	for _, node := range list.Value {
		acc = reducer(acc, node)
	}
	return acc
}

func LoadBuiltins(env *ast.Environment) *ast.Environment {
	env.Set("append", &ast.BuiltIn{Token: &tokens.Token{Type: "builtin", Literal: "append"}, EvalFn: Append})
	env.Set("=", &ast.BuiltIn{Token: &tokens.Token{Type: "builtin", Literal: "="}, EvalFn: Equal})
	env.Set("car", &ast.BuiltIn{Token: &tokens.Token{Type: "builtin", Literal: "car"}, EvalFn: func(l *ast.List) ast.Node { first := ast.Car(l).(*ast.List); return ast.Car(first) }})
	env.Set("cdr", &ast.BuiltIn{Token: &tokens.Token{Type: "builtin", Literal: "cdr"}, EvalFn: func(l *ast.List) ast.Node { first := ast.Car(l).(*ast.List); return ast.Cdr(first) }})
	env.Set("cons", &ast.BuiltIn{Token: &tokens.Token{Type: "builtin", Literal: "cdr"}, EvalFn: func(l *ast.List) ast.Node { return ast.Cons(ast.Car(l), ast.Car(ast.Cdr(l)).(*ast.List)) }})
	env.Set("concat", &ast.BuiltIn{Token: &tokens.Token{Type: "builtin", Literal: "concat"}, EvalFn: Concat})
	return env
}
