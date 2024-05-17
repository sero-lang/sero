package evaluator

import (
	"fmt"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/object"
)

type Env struct {
	Outer *Env
}

func EvalData(node ast.Node, env *object.Environment) object.Object {
	switch node.(type) {
	case *ast.Number:
		return evalInt(node)
	case *ast.String:
		return evalString(node)
	case *ast.Boolean:
		return evalBoolean(node)
	case *ast.Keyword:
		return evalKeyword(node)
	case *ast.Symbol:
		ast, ok := node.(*ast.Symbol)
		if !ok {
			panic("expected a symbol")
		}
		return &object.Symbol{
			Token: ast.Token,
			Value: ast.Value,
		}
	case *ast.Nil:
		return evalNil(node)
	case *ast.List:
		return evalList(node, env)
	}
	panic("this should not happen")
}

func Eval(node ast.Node, env *object.Environment) object.Object {
	switch node.(type) {
	case *ast.Do:
		return evalDo(node, env)
	case *ast.Let:
		return evalLet(node, env)
	case *ast.Fn:
		return evalFn(node, env)
	case *ast.If:
		return evalIf(node, env)
	case *ast.Call:
		return evalCall(node, env)
	case *ast.Symbol:
		return evalSymbol(node, env)
	case *ast.Quote:
		return evalQuote(node, env)
	// case *ast.Unquote:
	// 	return evalUnquote(node, env)
	default:
		return EvalData(node, env)
	}
}

func evalDo(node ast.Node, env *object.Environment) object.Object {
	var val object.Object
	exps, ok := node.(*ast.Do)
	if !ok {
		panic("expected a program")
	}
	for _, exp := range exps.Body {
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

func evalQuote(node ast.Node, env *object.Environment) object.Object {
	ast, ok := node.(*ast.Quote)
	if !ok {
		panic("expected ast.Quote ")
	}
	return EvalData(ast.Value, env)
}

func evalUnquote(node ast.Node, env *object.Environment) object.Object {
	ast, ok := node.(*ast.Unquote)
	if !ok {
		panic("expected ast.Unquote ")
	}
	return Eval(ast.Value, env)
}

// we get here only if (quote (1 2 3 (a b))) or (list 1 2 3)
func evalList(node ast.Node, env *object.Environment) *object.List {
	astList, ok := node.(*ast.List)
	if !ok {
		panic("expected ast.List ")
	}
	first := ast.Car(astList)
	if first == nil {
		return &object.List{}
	}
	switch first.(type) {
	case *ast.Symbol:
		astSymbol := first.(*ast.Symbol)
		if astSymbol.TokenLiteral() == "unquote" {
			// this wil return non list, even if we pass the arg of unquote like (+ 1 2) to eval, it will
			// treat it as a list, not a call
			return object.Cons(Eval(ast.Cdr(astList), env), evalList(ast.Cdr(astList), env))
		}
	default:
		return object.Cons(EvalData(first, env), evalList(ast.Cdr(astList), env))
	}
}

func evalNil(node ast.Node) object.Object {
	return &object.Nil{}
}

func evalCall(node ast.Node, env *object.Environment) object.Object {
	callAst, ok := node.(*ast.Call)
	if !ok {
		panic("expected a call ast")
	}

	var fn object.Object
	switch callAst.Caller.(type) {
	case *ast.Symbol:
		switch callAst.Caller.TokenLiteral() {
		case "identity":
			return evalIdentity(callAst.Params, env)
		case "=":
			return evalEqual(callAst.Params, env)
		case "+":
			return evalAdd(callAst.Params, env)
		case "-":
			return evalSub(callAst.Params, env)
		case "concat":
			return evalConcat(callAst.Params, env)
		default:
			symbol := callAst.Caller.(*ast.Symbol)
			fn, ok = env.Get(symbol.TokenLiteral())
			if !ok {
				panic(fmt.Sprintf("%s is not a function", symbol.TokenLiteral()))
			}
		}
	default:
		fn = Eval(callAst.Caller, env)
	}
	fnObject, ok := fn.(*object.Fn)
	if !ok {
		panic("Expected a fn object")
	}
	newEnv := object.ExtendEnvironment(fnObject.Env)

	for i, arg := range fnObject.Args.Value {
		argSymbol, ok := arg.(*ast.Symbol)
		if !ok {
			panic("expected arg symbol")
		}
		newEnv.Set(argSymbol.TokenLiteral(), Eval(callAst.Params.Value[i], fnObject.Env))
	}

	var val object.Object
	for _, exp := range fnObject.Body.Value {
		val = Eval(exp, newEnv)
	}
	return val
}

func evalFn(node ast.Node, env *object.Environment) *object.Fn {
	fnAst, ok := node.(*ast.Fn)
	if !ok {
		panic("Expected fn")
	}
	return &object.Fn{Token: fnAst.Token, Args: fnAst.Args.(*ast.List), Body: fnAst.Body, Env: env}
}

func isTruthy(val object.Object) bool {
	switch val.(type) {
	case *object.Boolean:
		boolValue := val.(*object.Boolean)
		return boolValue.Value
	case *object.Nil:
		return false
	default:
		return true
	}
}

func evalIf(node ast.Node, env *object.Environment) object.Object {
	ifAst := node.(*ast.If)

	if isTruthy(Eval(ifAst.Predicate, env)) {
		return Eval(ifAst.IfTrue, env)
	} else {
		if ifAst.Else != nil {
			return Eval(ifAst.Else, env)
		}
	}
	return &object.Nil{}
}

func evalLet(node ast.Node, env *object.Environment) object.Object {
	letAst, ok := node.(*ast.Let)
	if !ok {
		panic("expected let")
	}
	value := Eval(letAst.Value, env)
	env.Set(letAst.Symbol.TokenLiteral(), value)
	return value
}

func evalIdentity(params *ast.List, env *object.Environment) object.Object {
	return Eval(ast.Car(params), env)
}

func evalEqual(params *ast.List, env *object.Environment) object.Object {
	val := &object.Boolean{Value: false}
	first := Eval(ast.Car(params), env)
	second := Eval(ast.Car(ast.Cdr(params)), env)

	switch first.(type) {
	case *object.Int:
		a, ok := first.(*object.Int)
		b, ok := second.(*object.Int)
		if !ok {
			return val
		}
		return &object.Boolean{Value: a.Value == b.Value}
	case *object.String:
		a, ok := first.(*object.String)
		b, ok := second.(*object.String)
		if !ok {
			return val
		}
		return &object.Boolean{Value: a.Value == b.Value}
	case *object.Nil:
		_, ok := first.(*object.Nil)
		_, ok = second.(*object.Nil)
		if !ok {
			return val
		}
		return &object.Boolean{Value: true}
	case *object.Keyword:
		a, ok := first.(*object.Keyword)
		b, ok := second.(*object.Keyword)
		if !ok {
			return val
		}
		return &object.Boolean{Value: a.Value == b.Value}
	case *object.Symbol:
		a, ok := first.(*object.Symbol)
		b, ok := second.(*object.Symbol)
		if !ok {
			return val
		}
		return &object.Boolean{Value: a.Value == b.Value}
	}
	return val
}

func evalAdd(params *ast.List, env *object.Environment) object.Object {
	return evalReduce(object.Add, params, &object.Int{Value: 0}, env)
}

func evalSub(params *ast.List, env *object.Environment) object.Object {
	return evalReduce(object.Sub, ast.Cdr(params), Eval(ast.Car(params), env), env)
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
