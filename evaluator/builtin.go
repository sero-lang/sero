package evaluator

import (
	"fmt"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

type Reducer func(ast.Node, ast.Node) ast.Node

func appendList(list ast.Node, item ast.Node) (ast.Node, error) {
	// fmt.Println("-------->", list, item)
	l, ok := list.(*ast.List)
	if !ok {
		return nil, &EvalError{
			ErrorMsg: "expected a list",
			Token:    item.GetToken(),
		}
	}
	i, ok := item.(*ast.List)
	if !ok {
		return nil, &EvalError{
			ErrorMsg: "expected a list",
			Token:    item.GetToken(),
		}
	}
	l.Value = append(l.Value, i.Value...)
	return l, nil
}

func Append(l *ast.List) (ast.Node, error) {
	firstNode := ast.Car(l)
	firstParam, ok := firstNode.(*ast.List)
	if !ok {
		return nil, fmt.Errorf("expected error")
	}
	final := &ast.List{Type: ast.AListType}
	for _, node := range firstParam.Value {
		el, ok := node.(*ast.List)
		if !ok {
			return nil, &EvalError{
				ErrorMsg: "expected a list",
				Token:    el.GetToken(),
			}
		}

		final.Value = append(final.Value, el.Value...)
	}
	return final, nil
}

// TODO: split this into type based functions
func Equal(params *ast.List) (ast.Node, error) {
	val := &ast.Boolean{Value: false}
	first := ast.Car(params)
	fmt.Println("equal: first arg", first.String())
	second := ast.Car(ast.Cdr(params))
	fmt.Println("equal: second arg", second.String())

	switch first.(type) {
	case *ast.Number:
		a, ok := first.(*ast.Number)
		b, ok := second.(*ast.Number)
		if !ok {
			return val, nil
		}
		return &ast.Boolean{Value: a.Value == b.Value}, nil
	case *ast.String:
		a, ok := first.(*ast.String)
		b, ok := second.(*ast.String)
		if !ok {
			return val, nil
		}
		return &ast.Boolean{Value: a.Value == b.Value}, nil
	case *ast.Nil:
		fmt.Println("comparing nil")
		_, ok := first.(*ast.Nil)
		_, ok = second.(*ast.Nil)
		if !ok {
			return val, nil
		}
		return &ast.Boolean{Value: true}, nil
	case *ast.Keyword:
		a, ok := first.(*ast.Keyword)
		b, ok := second.(*ast.Keyword)
		if !ok {
			return val, nil
		}
		return &ast.Boolean{Value: a.Value == b.Value}, nil
	case *ast.Symbol:
		a, ok := first.(*ast.Symbol)
		b, ok := second.(*ast.Symbol)
		if !ok {
			return val, nil
		}
		return &ast.Boolean{Value: a.Value == b.Value}, nil
	}
	return val, nil
}

// func Add(params *ast.List, env *ast.Environment) (ast.Node, error) {
// return evalReduce(ast.Add, params, &ast.Number{Value: 0})
// }

// func Sub(params *ast.List, env *ast.Environment) (ast.Node, error) {
// 	val, err := Eval(ast.Car(params), env, nil)
// 	if err != nil {
// 		return nil, err
// 	}
// 	return evalReduce(ast.Sub, ast.Cdr(params), val)
// }

func Concat(params *ast.List) (ast.Node, error) {
	final := &ast.String{Value: ""}
	for _, node := range ast.Car(params).(*ast.List).Value {
		val, ok := node.(*ast.String)
		if !ok {
			return nil, &EvalError{
				ErrorMsg: "expected a string",
				Token:    node.GetToken(),
			}
		}
		final.Value += val.Value
	}
	return final, nil
}

func evalReduce(reducer Reducer, list *ast.List, start ast.Node) (ast.Node, error) {
	acc := start
	for _, node := range list.Value {
		acc = reducer(acc, node)
	}
	return acc, nil
}

func Car(l *ast.List) (ast.Node, error) {
	first := ast.Car(l).(*ast.List)
	return ast.Car(first), nil
}

func Cdr(l *ast.List) (ast.Node, error) {
	first := ast.Car(l).(*ast.List)
	return ast.Cdr(first), nil
}

func Cons(l *ast.List) (ast.Node, error) {
	return ast.Cons(ast.Car(l), ast.Car(ast.Cdr(l)).(*ast.List)), nil
}

func Str(l *ast.List) (ast.Node, error) {
	final := &ast.String{Value: ""}
	for _, node := range l.Value {
		final.Value += node.String()
	}
	return final, nil
}

func Print(l *ast.List) (ast.Node, error) {
	str, err := Str(l)
	if err != nil {
		return nil, err
	}
	fmt.Print(str)
	return &ast.Nil{Token: &tokens.Token{Literal: tokens.NIL}}, nil
}

func Println(l *ast.List) (ast.Node, error) {
	str, err := Str(l)
	if err != nil {
		return nil, err
	}
	fmt.Println(str)
	return &ast.Nil{Token: &tokens.Token{Literal: tokens.NIL}}, nil
}

func Add(l *ast.List) (ast.Node, error) {
	final := &ast.Number{Value: 0}
	for _, node := range ast.Car(l).(*ast.List).Value {
		val, ok := node.(*ast.Number)
		if !ok {
			return nil, &EvalError{
				ErrorMsg: "expected a number",
				Token:    node.GetToken(),
			}
		}
		final.Value += val.Value
	}
	return final, nil
}

func LoadBuiltins(env *ast.Environment) *ast.Environment {
	// to prevent circular initialization
	ast.ConnectCircularReferences()

	env.Set("Expr", ast.ExpType)
	env.Set("append", &ast.BuiltIn{
		Token: &tokens.Token{Type: "builtin", Literal: "append"},
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{
				&ast.VariadicType{
					Token: &tokens.Token{Literal: ".."},
					ElementType: &ast.ListType{
						Token:       &tokens.Token{Literal: "List"},
						ElementType: ast.ExpType,
					},
				},
			},
			ReturnType: &ast.ListType{Token: &tokens.Token{Literal: "List"}, ElementType: ast.AStrType},
		},
		EvalFn: Append,
	})
	env.Set("=", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "="},
		EvalFn: Equal,
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{
				ast.AIntType,
				ast.AIntType,
			},
			ReturnType: &ast.BoolType{},
		},
	})
	env.Set("=", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "="},
		EvalFn: Equal,
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{
				ast.AStrType,
				ast.AStrType,
			},
			ReturnType: &ast.BoolType{},
		},
	})
	env.Set("=", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "="},
		EvalFn: Equal,
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{
				ast.ANilType,
				ast.ANilType,
			},
			ReturnType: &ast.BoolType{},
		},
	})
	// list
	env.Set("car", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "car"},
		EvalFn: Car,
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{ast.AListType},
			ReturnType: ast.AListType,
		},
	})
	env.Set("cdr", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "cdr"},
		EvalFn: Cdr,
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{ast.AListType},
			ReturnType: ast.AListType,
		},
	})
	env.Set("cons", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "cdr"},
		EvalFn: Cons,
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{ast.AListType},
			ReturnType: ast.AListType,
		},
	})
	// string
	// type concat (Fn [..Str] Str)
	env.Set("concat", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "concat"},
		EvalFn: Concat,
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{
				&ast.VariadicType{
					Token:       &tokens.Token{Literal: ".."},
					ElementType: ast.AStrType,
				},
			},
			ReturnType: ast.AStrType,
		},
	})
	env.Set("str", &ast.BuiltIn{Token: &tokens.Token{Type: "builtin", Literal: "str"}, EvalFn: Str})
	env.Set("print", &ast.BuiltIn{Token: &tokens.Token{Type: "builtin", Literal: "print"}, EvalFn: Print})
	env.Set("println", &ast.BuiltIn{Token: &tokens.Token{Type: "builtin", Literal: "println"}, EvalFn: Println})
	// match
	env.Set("+", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "+"},
		EvalFn: Add,
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{
				&ast.VariadicType{
					Token:       &tokens.Token{Literal: ".."},
					ElementType: ast.AIntType,
				},
			},
			ReturnType: ast.AIntType,
		},
	})
	// exec
	// $
	// map, reduce, filter
	return env
}
