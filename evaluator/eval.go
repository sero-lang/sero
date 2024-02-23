package evaluator

import (
	"fmt"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/object"
)

type Env struct {
	Outer *Env
}

func Eval(node ast.Node, env *object.Environment) object.Object {
	switch node.(type) {
	case *ast.Program:
		return evalProgram(node, env)
	case *ast.Number:
		return evalInt(node)
	case *ast.String:
		return evalString(node)
	case *ast.Boolean:
		return evalBoolean(node)
	case *ast.Keyword:
		return evalKeyword(node)
	case *ast.Symbol:
		return evalSymbol(node, env)
	case *ast.List:
		return evalList(node, env)
	}
	return nil
}

func evalProgram(node ast.Node, env *object.Environment) object.Object {
	var val object.Object
	exps, ok := node.(*ast.Program)
	if !ok {
		panic("expected a program")
	}
	for _, exp := range exps.Value {
		val = Eval(exp, env)
	}
	return val
}

func evalInt(node ast.Node) *object.Int {
	intAst, ok := node.(*ast.Number)
	if !ok {
		panic("expected an integer")
	}
	return &object.Int{Token: intAst.Token, Value: intAst.Value}
}

func evalString(node ast.Node) *object.String {
	ast, ok := node.(*ast.String)
	if !ok {
		panic("expected a string")
	}
	return &object.String{Token: ast.Token, Value: ast.Value}
}

func evalBoolean(node ast.Node) *object.Boolean {
	ast, ok := node.(*ast.Boolean)
	if !ok {
		panic("expected a boolean")
	}
	return &object.Boolean{Token: ast.Token, Value: ast.Value}
}

func evalKeyword(node ast.Node) *object.Keyword {
	ast, ok := node.(*ast.Keyword)
	if !ok {
		panic("expected a keyword")
	}
	return &object.Keyword{Token: ast.Token, Value: ast.Value}
}

func evalSymbol(node ast.Node, env *object.Environment) object.Object {
	ast, ok := node.(*ast.Symbol)
	if !ok {
		panic("expected a symbol")
	}
	val, ok := env.Get(ast.Value)
	if !ok {
		panic(fmt.Sprintf("Undeclared symbol %s", ast.Value))
	}
	return val
}

func evalList(node ast.Node, env *object.Environment) object.Object {
	list, ok := node.(*ast.List)
	if !ok {
		panic("expected a list")
	}
	first := ast.Car(list)
	rest := ast.Cdr(list)
	switch first.TokenLiteral() {
	case "let":
		return evalLet(rest, env)
	case "identity":
		return evalIdentity(rest, env)
	case "+":
		return evalAdd(rest, env)
	case "concat":
		return evalConcat(rest, env)
	default:
		panic(fmt.Sprintf("Symbol %s is not bound to any form", first.TokenLiteral()))
	}
}

func evalLet(params *ast.List, env *object.Environment) object.Object {
	var symbol ast.Node
	var val ast.Node
	for _, node := range params.Value {
		if symbol == nil {
			symbol = node
		} else if val == nil {
			val = node
		}

		if symbol != nil && val != nil {
			env.Set(symbol.TokenLiteral(), Eval(val, env))
			symbol = nil
			val = nil
		}
	}

	return &object.List{}
}

func evalIdentity(params *ast.List, env *object.Environment) object.Object {
	return Eval(ast.Car(params), env)
}

func evalAdd(params *ast.List, env *object.Environment) object.Object {
	return evalReduce(object.Add, params, &object.Int{Value: 0}, env)
}

func evalConcat(params *ast.List, env *object.Environment) object.Object {
	return evalReduce(object.Concat, params, &object.String{Value: ""}, env)
}

func evalReduce(reducer object.Reducer, list *ast.List, start object.Object, env *object.Environment) object.Object {
	acc := start
	for _, node := range list.Value {
		acc = reducer(acc, Eval(node, env))
	}
	return acc
}
