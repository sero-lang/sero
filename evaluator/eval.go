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
	case *ast.Let:
		return evalLet(node, env)
	case *ast.Fn:
		return evalFn(node, env)
	case *ast.Call:
		return evalCall(node, env)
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

// 1
// prelude loads built in functions to env
// callable := eval(ast.Car(list))

// 2
// make basic constructs dedicated ast e.g. let, fn, +, concat so that they can be evaluated outside evalList

// 3
// eval takes care of turning ast to object
// evalList takes care of applying ast to object (function call)

// 4
// @parser level, separate between function call and normal list value and symbol
// quote and macros should not exist at eval level but only at parser level
func evalList(node ast.Node, env *object.Environment) object.Object {
	list, ok := node.(*ast.List)
	if !ok {
		panic("expected a list")
	}
	first := ast.Car(list)
	rest := ast.Cdr(list)
	switch first.TokenLiteral() {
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

func evalCall(node ast.Node, env *object.Environment) object.Object {
	callAst, ok := node.(*ast.Call)
	if !ok {
		panic("expected a call ast")
	}
	fnLiteral := callAst.TokenLiteral()
	fn, ok := env.Get(fnLiteral)
	if !ok {
		panic(fmt.Sprintf("%s is not a function", fnLiteral))
	}
	fnObject, ok := fn.(*object.Fn)
	if !ok {
		panic("Expected a fn object")
	}
	newEnv := object.ExtendEnvironment(env)
	fnObject.Env = newEnv

	argsNode := ast.Car(fnObject.Value)
	args, ok := argsNode.(*ast.List)
	if !ok {
		panic("expected arg list")
	}

	bodyNode := ast.Cdr(fnObject.Value)
	for i, arg := range args.Value {
		argSymbol, ok := arg.(*ast.Symbol)
		if !ok {
			panic("expected arg symbol")
		}
		newEnv.Set(argSymbol.TokenLiteral(), Eval(callAst.Value.Value[i], env))
	}

	var val object.Object
	for _, exp := range bodyNode.Value {
		val = Eval(exp, newEnv)
	}
	return val
}

func evalFn(node ast.Node, env *object.Environment) *object.Fn {
	fnAst, ok := node.(*ast.Fn)
	if !ok {
		panic("Expected fn")
	}
	return &object.Fn{Token: fnAst.Token, Value: fnAst.Value}
}

func evalLet(node ast.Node, env *object.Environment) object.Object {
	letAst, ok := node.(*ast.Let)
	if !ok {
		panic("expected let")
	}
	var symbol ast.Node
	var val ast.Node
	for _, node := range letAst.Value.Value {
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
