// Lisp AST is combination of List, Symbol, Values. End of it. Lisp is a different language!
// Do not try to make it look like other langauges.
// How come macroexpand1 doesn't recurse
// there are 2 types of macro expanion
//   - 1. by eval during execution
//   - 2. by calling macroexpand form, it returns the expanded form but does not eval the final form
package evaluator

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/parser"
	"github.com/sero-lang/lm/tokens"
)

type Reducer func(ast.Node, ast.Node) ast.Node

// eval takes care of the forms
func Eval(node ast.Node, env *ast.Environment, module *ast.Module) ast.Node {
	fmt.Println("evaluating", node.String())
	form, ok := node.(*ast.List)
	if !ok {
		switch n := node.(type) {
		case *ast.Symbol:
			return evalSymbol(n, env)
		// built-in functions
		// return evalBuiltIn(node, env)
		case *ast.Vector:
			fmt.Println("evaluating vector", node.String())
			return evalVector(n, env)
		default:
			return node
		}
	}

	first := ast.Car(form)
	rest := ast.Cdr(form)
	switch first.TokenLiteral() {
	case "import":
		return evalImport(rest, env)
	case "do":
		return evalDo(rest, env, module)
	case "quote":
		return ast.Car(rest)
	case "'":
		return ast.Car(rest)
	case "`":
		syntaxQuote := evalSyntaxQuote(ast.Car(rest), env)
		return Eval(syntaxQuote, env, module)
	case "let":
		return evalLet(rest, env, module)
	case "fn":
		return evalFn(first, rest)
	case "if":
		return evalIf(rest, env)
	case "list":
		return evalList(rest, env)
	case "defmacro":
		return evalDefMacro(form, env, module)
	case "match":
		return evalMaatch(rest, env)
	case "eval":
		arg := ast.Car(rest)
		evaledArg := Eval(arg, env, nil)
		return Eval(evaledArg, env, nil)
	default:
		// TODO: if first is a symbol, eval it and pass the object to Apply
		// TODO: if first is a builtin, eval it and pass the object to Apply
		return Apply(first, rest, env, module)
	}
}

// apply takes care of function calls
func Apply(fn ast.Node, params *ast.List, env *ast.Environment, module *ast.Module) ast.Node {
	switch fn.(type) {
	case *ast.Symbol:
		// bug:
		return Apply(Eval(fn, env, nil), params, env, nil)
	case *ast.Fn:
		fn, _ := fn.(*ast.Fn)
		args, _ := fn.Args.(*ast.Vector)
		evaledParams := &ast.List{}
		for i, _ := range params.Value {
			evaledParams.Value = append(evaledParams.Value, Eval(params.Value[i], env, nil))
		}
		return Eval(fn.Body, assignArgs(args, evaledParams, ast.ExtendEnvironment(env)), nil)
	case *ast.Macro:
		macro, _ := fn.(*ast.Macro)
		return Eval(expandMacro(macro, params, env), env, module)
	case *ast.BuiltIn:
		// todo: eval the builtin ast to object
		evaledParams := &ast.List{}
		for i, _ := range params.Value {
			evaledParams.Value = append(evaledParams.Value, Eval(params.Value[i], env, nil))
		}
		builtIn, _ := fn.(*ast.BuiltIn)
		return builtIn.EvalFn(evaledParams)
	// values evaluates to themselves
	case *ast.Vector:
		return Eval(fn, env, nil)
	case *ast.Number:
		return fn
	case *ast.String:
		return fn
	case *ast.Boolean:
		return fn
	case *ast.Nil:
		return fn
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

var moduleRegistery map[string]*ast.Module

func LoadModule(moduleName string) (*ast.Module, error) {
	// project root
	dir, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}

	module := ast.NewModule(moduleName)
	files, err := os.ReadDir(filepath.Join(dir, moduleName))
	if err != nil {
		log.Fatal(err)
	}

	for _, file := range files {
		if !file.IsDir() {
			env := ast.NewEnvironment()
			filePath := filepath.Join(moduleName, file.Name())
			log.Println("file", filePath)
			content, err := os.ReadFile(filePath)
			if err != nil {
				fmt.Printf("Error reading file %s: %v\n", file.Name(), err)
				continue
			}

			p := parser.NewParser(string(content))
			p.Parse()
			if len(p.Errors) != 0 {
				fmt.Printf("Couldn't parse: %s", p.Errors)
				continue
			}
			Eval(p.Program, env, module)
		}
	}

	// check in core package
	// check in project package
	// check in dependency package
	return module, nil
}

func evalImport(l *ast.List, env *ast.Environment) *ast.Module {
	moduleName := ast.Car(l).String()
	module, ok := moduleRegistery[moduleName]
	if !ok {
		loadedModule, err := LoadModule(moduleName)
		if err != nil {
			panic(err)
		}
		moduleRegistery[moduleName] = loadedModule
		module = loadedModule
	}

	importsNode := ast.Car(ast.Cdr(l))
	if importsNode == nil {
		env.Set(moduleName, module)
		return module
	}

	imports, ok := importsNode.(*ast.List)
	if !ok {
		panic("imports must be a list of symbols")
	}

	for _, val := range imports.Value {
		variableName := val.String()
		env.Set(variableName, module.Exports[variableName])
	}
	return module
}

func evalDo(l *ast.List, env *ast.Environment, module *ast.Module) ast.Node {
	var val ast.Node
	for _, exp := range l.Value {
		val = Eval(exp, env, module)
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
	if isTruthy(Eval(predicate, env, nil)) {
		return Eval(trueClause, env, nil)
	} else {
		if falseClause != nil {
			return Eval(falseClause, env, nil)
		}
	}
	return &ast.Nil{}
}

func evalLet(node *ast.List, env *ast.Environment, module *ast.Module) ast.Node {
	symbol := ast.Car(node)
	value := Eval(ast.Car(ast.Cdr(node)), env, nil)
	env.Set(symbol.TokenLiteral(), value)

	// only register top level defs
	if module != nil {
		module.Exports[symbol.TokenLiteral()] = value
	}
	// if token literal does not start with _ add it to exports
	return value
}

func evalDefMacro(form *ast.List, env *ast.Environment, module *ast.Module) ast.Node {
	name := ast.Car(ast.Cdr(form))
	macro := &ast.Macro{
		Token: &tokens.Token{Literal: "defmacro"},
		Name:  name,
		Args:  ast.Car(ast.Cdr(ast.Cdr(form))),
		Body:  ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, ast.Cdr(ast.Cdr(ast.Cdr(form)))),
	}
	env.Set(name.String(), macro)

	// only register top level defs
	if module != nil {
		module.Exports[name.TokenLiteral()] = macro
	}

	return macro
}

func expandMacro(macro *ast.Macro, params *ast.List, env *ast.Environment) ast.Node {
	args, _ := macro.Args.(*ast.Vector)
	expanded := Eval(macro.Body, assignArgs(args, params, ast.ExtendEnvironment(env)), nil)
	return expanded
}

func assignArgs(args *ast.Vector, params *ast.List, env *ast.Environment) *ast.Environment {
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
		list.Value = append(list.Value, Eval(node, env, nil))
	}
	return &list
}

func evalSyntaxQuote(node ast.Node, env *ast.Environment) ast.Node {
	var l, _ = node.(*ast.List)
	var unquote = false
	var nextIsSpread = false
	spreads := []ast.Node{}
	newList := ast.List{}
	var values []ast.Node
	for i, node := range l.Value {
		fmt.Println(i, node.String())
		if node.TokenLiteral() == "~" {
			unquote = true
			continue
		}

		if nextIsSpread {
			spreads = append(spreads, node)
			nextIsSpread = false
		}

		if unquote {
			if node.TokenLiteral() == ".." {
				nextIsSpread = true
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
	if len(spreads) > 0 {
		firstSymbol = "append"
	}
	newList.Value = append(newList.Value, &ast.Symbol{Token: &tokens.Token{Type: tokens.SYMBOL, Literal: firstSymbol}, Value: firstSymbol})
	hasSpread := len(spreads) > 0
	for i, value := range values {
		fmt.Println(i, spreads)
		if hasSpread {
			if len(spreads) > 0 && spreads[0] == value {
				newList.Value = append(newList.Value, value)
				spreads = spreads[1:]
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

func evalVector(v *ast.Vector, env *ast.Environment) ast.Node {
	vector := &ast.Vector{
		Value: make([]ast.Node, 0, len(v.Value)),
		Type:  v.Type,
	}

	for _, node := range v.Value {
		vector.Value = append(vector.Value, Eval(node, env, nil))
	}

	return vector
}

func evalMaatch(l *ast.List, env *ast.Environment) ast.Node {
	if len(l.Value) < 2 {
		panic("match requires at least 2 arguments")
	}

	toMatchNode := Eval(ast.Car(l), env, nil)
	patternMatchers := ast.Cdr(l)

	for _, clause := range patternMatchers.Value {
		fmt.Println("clause", clause.String())
		exps := clause.(*ast.List)
		switch pattern := ast.Car(exps).(type) {
		case *ast.Vector:
			// it is a vector
			patternKeyword, ok := pattern.Value[0].(*ast.Keyword)
			if !ok {
				panic(fmt.Sprintf("expected a keyword, got %T", pattern.Value[0]))
			}
			toMatch, ok := toMatchNode.(*ast.Vector)
			if !ok {
				continue
			}
			toMatchKeyword, ok := toMatch.Value[0].(*ast.Keyword)
			if !ok {
				panic(fmt.Sprintf("expected a keyword, got %T", toMatch.Value[0]))
			}
			if patternKeyword.String() == toMatchKeyword.String() {
				// add variables to env
				// wrap the rest of the expressions in a do
				body := ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, ast.Cdr(exps))
				newEvn := ast.ExtendEnvironment(env)
				for i, param := range toMatch.Value[1:] {
					newEvn.Set(pattern.Value[i+1].TokenLiteral(), param)
				}
				return Eval(body, newEvn, nil)
			}
		default:
			// TODO: need to match the data type too.
			// e.g. logic below fails to distinguish 1 and "1"
			if toMatchNode.String() == pattern.String() {
				body := ast.Cdr(exps)
				if body == nil {
					panic(fmt.Sprintf("Expected a body after pattern match, %s", exps.String()))
				}
				return Eval(body, env, nil)
			}
		}
	}

	panic(fmt.Sprintf("No match found for %s", toMatchNode.String()))
}
