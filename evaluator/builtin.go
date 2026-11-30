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
				Token:    node.GetToken(),
			}
		}

		final.Value = append(final.Value, el.Value...)
	}
	return final, nil
}

func Equal(params *ast.List) (ast.Node, error) {
	first := ast.Car(params)
	second := ast.Car(ast.Cdr(params))
	return &ast.Boolean{Value: nodesEqual(first, second), Type: ast.ABoolType}, nil
}

func nodesEqual(first, second ast.Node) bool {
	if first == second {
		return true
	}
	if first == nil || second == nil {
		return false
	}
	switch a := first.(type) {
	case *ast.NominalValue:
		b, ok := second.(*ast.NominalValue)
		if !ok || a.Def != b.Def {
			return false
		}
		return nodesEqual(a.Value, b.Value)
	case *ast.Number:
		b, ok := second.(*ast.Number)
		return ok && a.Value == b.Value
	case *ast.String:
		b, ok := second.(*ast.String)
		return ok && a.Value == b.Value
	case *ast.Boolean:
		b, ok := second.(*ast.Boolean)
		return ok && a.Value == b.Value
	case *ast.Nil:
		_, ok := second.(*ast.Nil)
		return ok
	case *ast.Symbol:
		b, ok := second.(*ast.Symbol)
		return ok && a.Value == b.Value
	case *ast.Keyword:
		b, ok := second.(*ast.Keyword)
		return ok && a.Value == b.Value
	case *ast.List:
		b, ok := second.(*ast.List)
		if !ok || len(a.Value) != len(b.Value) {
			return false
		}
		for i := range a.Value {
			if !nodesEqual(a.Value[i], b.Value[i]) {
				return false
			}
		}
		return true
	case *ast.Vector:
		b, ok := second.(*ast.Vector)
		if !ok || len(a.Value) != len(b.Value) {
			return false
		}
		for i := range a.Value {
			if !nodesEqual(a.Value[i], b.Value[i]) {
				return false
			}
		}
		return true
	case *ast.Struct:
		b, ok := second.(*ast.Struct)
		if !ok || len(a.Entries) != len(b.Entries) {
			return false
		}
		for k, ae := range a.Entries {
			be, exists := b.Entries[k]
			if !exists || !nodesEqual(ae.Value, be.Value) {
				return false
			}
		}
		return true
	default:
		return false
	}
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
	final := &ast.String{Value: "", Type: ast.AStrType}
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

func stringifyNodes(nodes []ast.Node) *ast.String {
	final := &ast.String{Value: "", Type: ast.AStrType}
	for _, node := range nodes {
		final.Value += node.String()
	}
	return final
}

func Str(l *ast.List) (ast.Node, error) {
	return stringifyNodes(ast.Car(l).(*ast.List).Value), nil
}

func Print(l *ast.List) (ast.Node, error) {
	fmt.Print(stringifyNodes(ast.Car(l).(*ast.List).Value))
	return &ast.Nil{Token: &tokens.Token{Type: tokens.NIL, Literal: tokens.NIL}, Type: ast.ANilType}, nil
}

func Println(l *ast.List) (ast.Node, error) {
	fmt.Println(stringifyNodes(ast.Car(l).(*ast.List).Value))
	return &ast.Nil{Token: &tokens.Token{Type: tokens.NIL, Literal: tokens.NIL}, Type: ast.ANilType}, nil
}

func Add(l *ast.List) (ast.Node, error) {
	final := &ast.Number{Value: 0, Type: ast.AIntType}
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

func LoadBuiltins(env *ast.Environment) (*ast.Environment, error) {
	// to prevent circular initialization
	ast.ConnectCircularReferences()

	tvA := &ast.TypeVar{Token: &tokens.Token{Literal: "a"}, Name: "a"}
	listOfA := &ast.ListType{Token: &tokens.Token{Literal: "List"}, ElementType: tvA}
	maybeOfA := &ast.Union{Token: &tokens.Token{Literal: "Union"}, Variants: []ast.TypeAsserter{ast.ANilType, tvA}}

	env.Set("append", &ast.BuiltIn{
		Token: &tokens.Token{Type: "builtin", Literal: "append"},
		Type: &ast.FnType{
			TypeParams: []string{"a"},
			Args: []ast.TypeAsserter{
				&ast.VariadicType{
					Token:       &tokens.Token{Literal: ".."},
					ElementType: listOfA,
				},
			},
			ReturnType: listOfA,
		},
		EvalFn: Append,
	})
	env.Set("=", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "="},
		EvalFn: Equal,
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{
				ast.AAnyType,
				ast.AAnyType,
			},
			ReturnType: ast.ABoolType,
		},
	})
	// list
	env.Set("car", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "car"},
		EvalFn: Car,
		Type: &ast.FnType{
			TypeParams: []string{"a"},
			Args:       []ast.TypeAsserter{listOfA},
			ReturnType: maybeOfA,
		},
	})
	env.Set("cdr", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "cdr"},
		EvalFn: Cdr,
		Type: &ast.FnType{
			TypeParams: []string{"a"},
			Args:       []ast.TypeAsserter{listOfA},
			ReturnType: listOfA,
		},
	})
	env.Set("cons", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "cons"},
		EvalFn: Cons,
		Type: &ast.FnType{
			TypeParams: []string{"a"},
			Args:       []ast.TypeAsserter{tvA, listOfA},
			ReturnType: listOfA,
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
	env.Set("str", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "str"},
		EvalFn: Str,
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{
				&ast.VariadicType{
					Token:       &tokens.Token{Literal: ".."},
					ElementType: ast.AAnyType,
				},
			},
			ReturnType: ast.AStrType,
		},
	})
	env.Set("print", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "print"},
		EvalFn: Print,
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{
				&ast.VariadicType{
					Token:       &tokens.Token{Literal: ".."},
					ElementType: ast.AAnyType,
				},
			},
			ReturnType: ast.ANilType,
		},
	})
	env.Set("println", &ast.BuiltIn{
		Token: &tokens.Token{Type: "builtin", Literal: "println"},
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{
				&ast.VariadicType{
					Token:       &tokens.Token{Literal: ".."},
					ElementType: ast.AAnyType,
				},
			},
			ReturnType: ast.ANilType,
		},
		EvalFn: Println,
	})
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
	return env, nil
}
