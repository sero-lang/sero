package evaluator

import (
	"fmt"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

type Reducer func(ast.Node, ast.Node) ast.Node

func Atom(node ast.Node) bool {
	switch node.(type) {
	case *ast.Symbol:
		return true
	case *ast.Number:
		return true
	case *ast.String:
		return true
	case *ast.Nil:
		return true
	case *ast.Boolean:
		return true
	case *ast.Keyword:
		return true
	}
	return false
}

// eval takes care of the forms
func Eval(node ast.Node, env *ast.Environment) ast.Node {
	// fmt.Println("=====", node, env)
	form, ok := node.(*ast.List)
	if !ok {
		switch node.(type) {
		case *ast.Symbol:
			n, _ := node.(*ast.Symbol)
			return evalSymbol(n, env)
		default:
			return node
		}
	}

	first := ast.Car(form)
	rest := ast.Cdr(form)
	switch first.TokenLiteral() {
	case "do":
		return evalDo(rest, env)
	case "quote":
		return ast.Car(rest)
	case "'":
		return ast.Car(rest)
	case "`":
		syntaxQuote := evalSyntaxQuote(ast.Car(rest), env)
		fmt.Println("---------->", syntaxQuote)
		return Eval(syntaxQuote, env)
	case "let":
		return evalLet(rest, env)
	case "fn":
		return evalFn(first, rest)
	case "if":
		return evalIf(rest, env)
	case "list":
		return evalList(rest, env)
	case "defmacro":
		return evalDefMacro(form, env)
	default:
		return Apply(first, rest, env)
	}
}

// apply takes care of function calls
func Apply(fn ast.Node, params *ast.List, env *ast.Environment) ast.Node {
	switch fn.(type) {
	case *ast.Symbol:
		return Apply(Eval(fn, env), params, env)
	case *ast.Fn:
		fn, _ := fn.(*ast.Fn)
		args, _ := fn.Args.(*ast.List)
		for i, _ := range params.Value {
			params.Value[i] = Eval(params.Value[i], env)
		}
		return Eval(fn.Body, assignArgs(args, params, ast.ExtendEnvironment(env)))
	case *ast.Macro:
		macro, _ := fn.(*ast.Macro)
		return Eval(expandMacro(macro, params, env), env)
	case *ast.BuiltIn:
		builtIn, _ := fn.(*ast.BuiltIn)
		return builtIn.EvalFn(params, env)
	default:

		fmt.Println("unknown type at apply", fn)
		panic("")
	}
}

func evalFn(node ast.Node, l *ast.List) ast.Node {
	return &ast.Fn{
		Args: ast.Car(l),
		Body: ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, ast.Cdr(l)),
	}
}

func evalDo(l *ast.List, env *ast.Environment) ast.Node {
	var val ast.Node
	for _, exp := range l.Value {
		val = Eval(exp, env)
	}
	return val
}

func evalSymbol(node ast.Node, env *ast.Environment) ast.Node {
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

func isTruthy(val ast.Node) bool {
	switch val.(type) {
	case *ast.Boolean:
		boolValue := val.(*ast.Boolean)
		return boolValue.Value
	case *ast.Nil:
		return false
	default:
		return true
	}
}

func evalIf(l *ast.List, env *ast.Environment) ast.Node {
	predicate := ast.Car(l)
	trueClause := ast.Car(ast.Cdr(l))
	falseClause := ast.Car(ast.Cdr(ast.Cdr(l)))
	if isTruthy(Eval(predicate, env)) {
		return Eval(trueClause, env)
	} else {
		if falseClause != nil {
			return Eval(falseClause, env)
		}
	}
	return &ast.Nil{}
}

func evalLet(node *ast.List, env *ast.Environment) ast.Node {
	symbol := ast.Car(node)
	value := Eval(ast.Car(ast.Cdr(node)), env)
	env.Set(symbol.TokenLiteral(), value)
	return value
}

func evalIdentity(params *ast.List, env *ast.Environment) ast.Node {
	return Eval(ast.Car(params), env)
}

func evalEqual(params *ast.List, env *ast.Environment) ast.Node {
	val := &ast.Boolean{Value: false}
	first := Eval(ast.Car(params), env)
	second := Eval(ast.Car(ast.Cdr(params)), env)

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

func evalAdd(params *ast.List, env *ast.Environment) ast.Node {
	return evalReduce(ast.Add, params, &ast.Number{Value: 0}, env)
}

func evalSub(params *ast.List, env *ast.Environment) ast.Node {
	return evalReduce(ast.Sub, ast.Cdr(params), Eval(ast.Car(params), env), env)
}

func evalConcat(params *ast.List, env *ast.Environment) ast.Node {
	return evalReduce(ast.Concat, params, &ast.String{Value: ""}, env)
}

func evalReduce(reducer Reducer, list *ast.List, start ast.Node, env *ast.Environment) ast.Node {
	acc := start
	for _, node := range list.Value {
		acc = reducer(acc, Eval(node, env))
	}
	return acc
}

func evalDefMacro(form *ast.List, env *ast.Environment) ast.Node {
	name := ast.Car(ast.Cdr(form))
	macro := &ast.Macro{
		Token: &tokens.Token{Literal: "defmacro"},
		Name:  name,
		Args:  ast.Car(ast.Cdr(ast.Cdr(form))),
		Body:  ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, ast.Cdr(ast.Cdr(ast.Cdr(form)))),
	}
	env.Set(name.String(), macro)
	return macro
}

func expandMacro(macro *ast.Macro, params *ast.List, env *ast.Environment) ast.Node {
	args, _ := macro.Args.(*ast.List)
	return Eval(macro.Body, assignArgs(args, params, ast.ExtendEnvironment(env)))
}

func assignArgs(args *ast.List, params *ast.List, env *ast.Environment) *ast.Environment {
loop:
	for i, arg := range args.Value {
		switch arg.(type) {
		case *ast.Symbol:
			env.Set(arg.TokenLiteral(), params.Value[i])
		case *ast.Spread:
			spreadArg := args.Value[i+1]
			collectedParams := &ast.List{}
			for _, param := range params.Value[i:] {
				collectedParams.Value = append(collectedParams.Value, param)
			}
			env.Set(spreadArg.TokenLiteral(), collectedParams)
			break loop
		default:
			panic("expected arg symbol")
		}
	}
	return env
}

func evalList(l *ast.List, env *ast.Environment) ast.Node {
	list := ast.List{}
	for _, node := range l.Value {
		list.Value = append(list.Value, Eval(node, env))
	}
	return &list
}

func evalSyntaxQuote(node ast.Node, env *ast.Environment) ast.Node {
	var l, _ = node.(*ast.List)
	var unquote = false
	spreadIndex := -1
	newList := ast.List{}
	var values []ast.Node
	for i, node := range l.Value {
		if node.TokenLiteral() == "~" {
			unquote = true
			continue
		}

		if unquote {
			if node.TokenLiteral() == ".." {
				spreadIndex = i
				continue
			}

			values = append(values, node)
			unquote = false
			continue
		}

		switch node.(type) {
		case *ast.List:
			values = append(values, evalSyntaxQuote(node, env))
		default:
			values = append(
				values,
				&ast.List{
					Value: []ast.Node{
						&ast.Quote{Token: &tokens.Token{Type: tokens.QUOTE, Literal: tokens.QUOTE}},
						node,
					},
				},
			)
		}
	}

	firstSymbol := "list"
	if spreadIndex > -1 {
		firstSymbol = "append"
	}
	newList.Value = append(newList.Value, &ast.Symbol{Token: &tokens.Token{Type: tokens.SYMBOL, Literal: firstSymbol}, Value: firstSymbol})
	for i, value := range values {
		if spreadIndex > -1 {
			if spreadIndex-1 == i {
				newList.Value = append(newList.Value, value)
			} else {
				newList.Value = append(
					newList.Value,
					&ast.List{
						Value: []ast.Node{
							&ast.Symbol{Token: &tokens.Token{Type: tokens.SYMBOL, Literal: "list"}, Value: "list"},
							value,
						},
					},
				)
			}
		} else {
			newList.Value = append(newList.Value, value)
		}
	}
	return &newList
}
