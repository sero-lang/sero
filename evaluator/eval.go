package evaluator

import (
	"fmt"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/object"
)

func Eval(node ast.Node) object.Object {
	switch node.(type) {
	case *ast.Program:
		return evalProgram(node)
	case *ast.Number:
		return evalInt(node)
	case *ast.String:
		return evalString(node)
	case *ast.Boolean:
		return evalBoolean(node)
	case *ast.Keyword:
		return evalKeyword(node)
	case *ast.Symbol:
		return evalSymbol(node)
	case *ast.List:
		return evalList(node)
	}
	return nil
}

func evalProgram(node ast.Node) object.Object {
	var val object.Object
	exps, ok := node.(*ast.Program)
	if !ok {
		panic("expected a program")
	}
	for _, exp := range exps.Value {
		val = Eval(exp)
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

func evalSymbol(node ast.Node) *object.Symbol {
	ast, ok := node.(*ast.Symbol)
	if !ok {
		panic("expected a symbol")
	}
	return &object.Symbol{Token: ast.Token, Value: ast.Value}
}

func evalList(node ast.Node) object.Object {
	list, ok := node.(*ast.List)
	if !ok {
		panic("expected a list")
	}
	first := evalSymbol(ast.Car(list))
	rest := ast.Cdr(list)
	switch first.Value {
	case "identity":
		return evalIdentity(rest)
	case "+":
		return evalAdd(rest)
	case "concat":
		return evalConcat(rest)
	default:
		panic(fmt.Sprintf("Symbol %s is not bound to any form", first.Value))
	}
}

func evalIdentity(params *ast.List) object.Object {
	return Eval(ast.Car(params))
}

func evalAdd(params *ast.List) object.Object {
	return evalReduce(object.Add, params, &object.Int{Value: 0})
}

func evalConcat(params *ast.List) object.Object {
	return evalReduce(object.Concat, params, &object.String{Value: ""})
}

func evalReduce(reducer object.Reducer, list *ast.List, start object.Object) object.Object {
	acc := start
	for _, node := range list.Value {
		acc = reducer(acc, Eval(node))
	}
	return acc
}
