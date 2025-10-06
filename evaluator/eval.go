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

type EvalError struct {
	//FilePath string
	Token    *tokens.Token
	ErrorMsg string
}

func (p *EvalError) Error() string {
	return fmt.Sprintf("Eval: %d:%d: %s\n", p.Token.Line, p.Token.Col, p.ErrorMsg)
}

// eval takes care of the forms
func Eval(node ast.Node, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	// fmt.Println("----", node.String())
	fmt.Println("evaluating", node.String())
	form, ok := node.(*ast.List)
	if !ok {
		switch n := node.(type) {
		case *ast.Symbol:
			return evalSymbol(n, env)
		// built-in functions
		// return evalBuiltIn(node, env)
		case *ast.Vector:
			return evalVector(n, env)
		case *ast.Struct:
			return evalStruct(n, env, module)
		default:
			return n, nil
		}
	}

	first := ast.Car(form)
	rest := ast.Cdr(form)
	switch first.TokenLiteral() {
	case "type":
		return evalType(first, rest, env, module)
	// case "typefn":
	// 	return evalTypeFn(first, rest, env, module)
	case "import":
		return evalImport(rest, env)
	case "do":
		return evalDo(rest, env, module)
	case "quote":
		return ast.Car(rest), nil
	case "'":
		return ast.Car(rest), nil
	case "`":
		syntaxQuote := evalSyntaxQuote(ast.Car(rest), env)
		return Eval(syntaxQuote, env, module)
	case "let":
		return evalLet(rest, env, module)
	case "defn":
		return evalDefn(first, rest, env)
	case "if":
		return evalIf(rest, env)
	case "list":
		return evalList(rest, env)
	case "defmacro":
		return evalDefMacro(form, env, module)
	case "match":
		return evalMatch(rest, env)
	case "eval":
		arg := ast.Car(rest)
		evaledArg, err := Eval(arg, env, nil)
		if err != nil {
			return nil, err
		}
		return Eval(evaledArg, env, nil)
	default:
		return Apply(first, rest, env, module)
	}
}

// apply takes care of function calls
func Apply(fn ast.Node, params *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	fmt.Println("applying", fn.String(), "with params", params.String())
	switch el := fn.(type) {
	case *ast.Symbol:
		// bug:
		// get function wihtout arguments and macros
		fn, ok := env.Get(el.Value)
		if !ok {
			evaluatedParams, err := evalParams(params, env)
			if err != nil {
				return nil, err
			}
			fmt.Println("evaluatedParams", evaluatedParams.String())
			firstParam := ast.Car(evaluatedParams)
			fmt.Println("symbol name", el.String())
			fmt.Println("firstParam", firstParam.String())
			fmt.Println("first param type", firstParam.GetType())
			fn, ok = env.GetFunc(el.Value, firstParam)
			if !ok {
				return nil, &EvalError{
					Token:    el.GetToken(),
					ErrorMsg: fmt.Sprintf("Undeclared function %s", el.Value),
				}
			}
			return Apply(fn, evaluatedParams, env, nil)
		}

		return Apply(fn, params, env, nil)
	case *ast.Macro:
		fmt.Println("at macro")
		expanded, err := expandMacro(el, params, env, module)
		if err != nil {
			return nil, err
		}
		return Eval(expanded, env, module)
	case *ast.Fn:
		// TODO: check type compatibility check
		// (+ 1 (+ 2 3))
		// How do we assert type without evaluting above expression?
		// (+ 2 3) gets evaluated, if type check is passed 5 is returned
		// (+ 1 5) gets type checked and evaluated
		// In Repl, type checks are performed one exp at a time.
		// Think about how type check and evaluation can be separated in compile(dont forget about macro support) and runtime
		args, _ := el.Args.(*ast.Vector)
		// type assertion here
		// collect variadic args to single variable
		fnType, ok := el.Type.(*ast.FnType)
		if !ok {
			return nil, &EvalError{
				Token:    el.GetToken(),
				ErrorMsg: fmt.Sprintf("Expected a function type asserter, got %T", el.Type),
			}
		}
		// normalise params to match args
		normalizedParams := normalizeParams(args, params)
		normalizedArgs := normalizeArgs(args)
		if len(fnType.Args) != len(normalizedArgs.Value) {
			return nil, &EvalError{
				Token:    el.GetToken(),
				ErrorMsg: fmt.Sprintf("Expected %d arguments, got %d", len(fnType.Args), len(normalizedArgs.Value)),
			}
		}
		_, err := el.Type.AssertType(params)
		if err != nil {
			return nil, err
		}
		return Eval(el.Body, assignArgs(args, normalizedParams, ast.ExtendEnvironment(env)), nil)
	case *ast.BuiltIn:
		// normalise params to match args
		args := el.Type.(*ast.FnType).Args
		//fmt.Println("before normalization", params.String())
		normalizedParams := normalizeParamsBuiltIn(args, params)
		//fmt.Printf("normalizedParams: %s\n", normalizedParams.String())
		_, err := el.Type.AssertType(normalizedParams)
		if err != nil {
			return nil, err
		}
		return el.EvalFn(normalizedParams)
	// values evaluates to themselves
	case *ast.Vector:
		return Eval(el, env, nil)
	case *ast.Struct:
		numberOfArgs := len(params.Value)
		if numberOfArgs != 1 && numberOfArgs != 2 {
			return nil, &EvalError{Token: el.Token, ErrorMsg: "A struct takes 1 or 2 arguments."}
		}
		arg1, err := Eval(ast.Car(params), env, module)
		if err != nil {
			return nil, err
		}
		fieldName := arg1.String()
		keyVal, ok := el.Entries[fieldName]
		if !ok {
			return nil, &EvalError{Token: el.Token, ErrorMsg: fmt.Sprintf("field %s does not exist", fieldName)}
		}
		// get
		if numberOfArgs == 1 {
			return keyVal.Value, nil
		}
		// set
		arg2 := ast.Car(ast.Cdr(params))
		val, err := Eval(arg2, env, module)
		if err != nil {
			return nil, err
		}
		keyVal.Value = val
		return el, nil
	default:
		// Type construction
		// type User {:name Str}
		// type Users (Vec User)
		typeAsserter, ok := el.(ast.TypeAsserter)
		if ok {
			val, err := Eval(ast.Car(params), env, module)
			if err != nil {
				return nil, err
			}
			err = typeAsserter.ConstructType(val)
			if err != nil {
				return nil, err
			}
			return val, nil
		}

		// values evaluates to themselves
		if len(params.Value) != 0 {
			return nil, &EvalError{
				Token:    fn.GetToken(),
				ErrorMsg: fmt.Sprintf("%s is not callable", el.String()),
			}
		}
		return el, nil
	}
}

func evalDefn(node ast.Node, l *ast.List, env *ast.Environment) (ast.Node, error) {
	name := ast.Car(l).String()
	typeNode, ok := env.Get(name)
	if !ok {
		return nil, &EvalError{
			Token:    node.GetToken(),
			ErrorMsg: fmt.Sprintf("Undeclared function %s, define its type first using 'type'", node.TokenLiteral()),
		}
	}
	// delete type definition from environment
	env.Unset(name)
	typeAsserter, ok := typeNode.(ast.TypeAsserter)
	if !ok {
		return nil, &EvalError{
			Token:    node.GetToken(),
			ErrorMsg: fmt.Sprintf("@evalDefn: Expected a type asserter for %s, got %T", node.TokenLiteral(), typeAsserter),
		}
	}
	fnDef := &ast.Fn{
		Token: node.GetToken(),
		Name:  name,
		Args:  ast.Car(ast.Cdr(l)),
		Body:  ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, ast.Cdr(ast.Cdr(l))),
		Type:  typeAsserter,
	}
	env.Set(name, fnDef)
	return fnDef, nil
}

var moduleRegistery map[string]*ast.Module

func GetProjectRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}

	for {
		mainGoPath := filepath.Join(dir, "main.go")
		if _, err := os.Stat(mainGoPath); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			// Reached root directory
			break
		}
		dir = parent
	}
	return "", nil
}

func LoadModule(moduleName string) (*ast.Module, error) {
	projectRoot, err := GetProjectRoot()
	if err != nil {
		return nil, err
	}

	module := ast.NewModule(moduleName)
	files, err := os.ReadDir(filepath.Join(projectRoot, moduleName))
	if err != nil {
		log.Fatal(err)
	}

	for _, file := range files {
		if !file.IsDir() {
			env := ast.NewEnvironment()
			filePath := filepath.Join(projectRoot, moduleName, file.Name())
			// log.Println("file", filePath)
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

// import module
// import module alias
// import module [export1 export2]
func evalImport(l *ast.List, env *ast.Environment) (*ast.Module, error) {
	// import <module>
	moduleName := ast.Car(l).String()
	module, ok := moduleRegistery[moduleName]
	if !ok {
		loadedModule, err := LoadModule(moduleName)
		if err != nil {
			return nil, err
		}
		moduleRegistery[moduleName] = loadedModule
		module = loadedModule
	}

	// import module <alias|exports>
	alias := ast.Cdr(l)
	if alias == nil {
		env.Set(moduleName, module)
		return module, nil
	}

	switch aliasNode := ast.Car(alias).(type) {
	case *ast.Symbol:
		env.Set(aliasNode.Value, module)
		return module, nil
	case *ast.List:
		// import module [export1 export2]
		if len(aliasNode.Value) == 0 {
			env.Set(moduleName, module)
			return module, nil
		}

		for _, val := range aliasNode.Value {
			variableName := val.String()
			env.Set(variableName, module.Exports[variableName])
		}
	default:
		return nil, &EvalError{
			// Token:    moduleName.Token,
			ErrorMsg: fmt.Sprintf("Expected a symbol or a list of symbols, got %T", aliasNode),
		}
	}
	return module, nil
}

func evalDo(l *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	var val ast.Node
	for _, exp := range l.Value {
		evaluated, err := Eval(exp, env, module)
		if err != nil {
			return nil, err
		}
		val = evaluated
	}
	return val, nil
}

func evalSymbol(sym *ast.Symbol, env *ast.Environment) (ast.Node, error) {
	val, ok := env.Get(sym.Value)
	if !ok {
		return nil, &EvalError{Token: sym.Token, ErrorMsg: fmt.Sprintf("Undeclared symbol %s", sym.Value)}
	}
	return val, nil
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

func evalIf(l *ast.List, env *ast.Environment) (ast.Node, error) {
	predicate := ast.Car(l)
	trueClause := ast.Car(ast.Cdr(l))
	falseClause := ast.Car(ast.Cdr(ast.Cdr(l)))
	val, err := Eval(predicate, env, nil)
	if err != nil {
		return nil, err
	}
	if isTruthy(val) {
		return Eval(trueClause, env, nil)
	} else {
		if falseClause != nil {
			return Eval(falseClause, env, nil)
		}
	}
	return nil, nil
}

func evalLet(node *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	symbol := ast.Car(node)
	value, err := Eval(ast.Car(ast.Cdr(node)), env, nil)
	if err != nil {
		return nil, err
	}
	env.Set(symbol.TokenLiteral(), value)

	// only register top level defs
	if module != nil {
		module.Exports[symbol.TokenLiteral()] = value
	}
	// if token literal does not start with _ add it to exports
	return value, nil
}

func evalDefMacro(form *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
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

	return macro, nil
}

func expandMacro(macro *ast.Macro, params *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	args, _ := macro.Args.(*ast.Vector)
	normalizedParams := normalizeParams(args, params)
	// first eval constructs the executable form
	macroEvaled, err := Eval(macro.Body, assignArgs(normalizeArgs(args), normalizedParams, ast.ExtendEnvironment(env)), module)
	if err != nil {
		return nil, err
	}
	// second eval evaluates the form
	return Eval(macroEvaled, env, module)
}

func evalParams(params *ast.List, env *ast.Environment) (*ast.List, error) {
	evaledParams := &ast.List{Type: ast.AListType}
	for _, toEvalVal := range params.Value {
		val, err := Eval(toEvalVal, env, nil)
		if err != nil {
			return nil, err
		}
		evaledParams.Value = append(evaledParams.Value, val)
	}
	return evaledParams, nil
}

func normalizeParamsBuiltIn(args []ast.TypeAsserter, params *ast.List) *ast.List {
	normalizedParams := &ast.List{Type: ast.AListType}
	for i, arg := range args {
		_, ok := arg.(*ast.VariadicType)
		if ok {
			restParams := &ast.List{Value: params.Value[i:], Type: ast.AListType}
			normalizedParams.Value = append(normalizedParams.Value, restParams)
			return normalizedParams
		}
		normalizedParams.Value = append(normalizedParams.Value, params.Value[i])
	}
	return normalizedParams
}

func normalizeParams(args *ast.Vector, params *ast.List) *ast.List {
	normalizedParams := &ast.List{Type: ast.AListType}
	for i, arg := range args.Value {
		switch arg.(type) {
		case *ast.Symbol:
			normalizedParams.Value = append(normalizedParams.Value, params.Value[i])
		case *ast.Spread:
			restParams := &ast.List{Value: params.Value[i:], Type: ast.AListType}
			normalizedParams.Value = append(normalizedParams.Value, restParams)
			return normalizedParams
		}
	}
	return normalizedParams
}

func normalizeArgs(args *ast.Vector) *ast.Vector {
	normalizedArgs := &ast.Vector{Type: ast.AVecType}
	for i, arg := range args.Value {
		switch arg.(type) {
		case *ast.Symbol:
			normalizedArgs.Value = append(normalizedArgs.Value, arg)
		case *ast.Spread:
			normalizedArgs.Value = append(normalizedArgs.Value, args.Value[i+1])
			return normalizedArgs
		}
	}
	return normalizedArgs
}

func assignArgs(args *ast.Vector, params *ast.List, env *ast.Environment) *ast.Environment {
	for i, arg := range args.Value {
		env.Set(arg.TokenLiteral(), params.Value[i])
	}
	return env
}

func evalList(l *ast.List, env *ast.Environment) (ast.Node, error) {
	list := ast.List{Type: ast.AListType}
	for _, node := range l.Value {
		val, err := Eval(node, env, nil)
		if err != nil {
			return nil, err
		}
		list.Value = append(list.Value, val)
	}
	return &list, nil
}

func evalSyntaxQuote(node ast.Node, env *ast.Environment) ast.Node {
	var l, _ = node.(*ast.List)
	var unquote = false
	var nextIsSpread = false
	spreads := []ast.Node{}
	newList := &ast.List{
		Token: tokens.Token{Type: tokens.LPAREN, Literal: tokens.LPAREN},
		Type:  ast.AListType,
	}
	var values []ast.Node
	for _, node := range l.Value {
		// fmt.Println(i, node.String())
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
				// TODO: fill in types here
				&ast.List{
					Value: []ast.Node{
						&ast.Quote{Token: &tokens.Token{Type: tokens.QUOTE, Literal: tokens.QUOTE}},
						node,
					},
					Type: ast.AListType,
				},
			)
		}
	}

	firstSymbol := "list"
	if len(spreads) > 0 {
		firstSymbol = "append"
	}
	newList.Value = append(
		newList.Value,
		&ast.Symbol{
			Token: &tokens.Token{Type: tokens.SYMBOL, Literal: firstSymbol},
			Value: firstSymbol,
			Type:  &ast.SymbolType{Token: &tokens.Token{Literal: "Symbol"}},
		})
	hasSpread := len(spreads) > 0
	for _, value := range values {
		// fmt.Println(i, spreads)
		if hasSpread {
			if len(spreads) > 0 && spreads[0] == value {
				newList.Value = append(newList.Value, value)
				spreads = spreads[1:]
			} else {
				newList.Value = append(
					newList.Value,
					&ast.List{
						Value: []ast.Node{
							&ast.Symbol{
								Token: &tokens.Token{Type: tokens.SYMBOL, Literal: "list"},
								Value: "list",
								Type:  &ast.SymbolType{Token: &tokens.Token{Literal: "Symbol"}},
							},
							value,
						},
						Type: ast.AListType,
					},
				)
			}
		} else {
			newList.Value = append(newList.Value, value)
		}
	}
	return newList
}

func evalVector(v *ast.Vector, env *ast.Environment) (ast.Node, error) {
	vector := &ast.Vector{
		Value: make([]ast.Node, 0, len(v.Value)),
		Type:  v.Type,
	}

	for _, node := range v.Value {
		val, err := Eval(node, env, nil)
		if err != nil {
			return nil, err
		}
		vector.Value = append(vector.Value, val)
	}

	return vector, nil
}

func evalMatch(l *ast.List, env *ast.Environment) (ast.Node, error) {
	if len(l.Value) < 2 {
		panic("match requires at least 2 arguments")
	}

	toMatchNode, err := Eval(ast.Car(l), env, nil)
	if err != nil {
		return nil, err
	}
	patternMatchers := ast.Cdr(l)

	for _, clause := range patternMatchers.Value {
		// fmt.Println("clause", clause.String())
		exps := clause.(*ast.List)
		switch pattern := ast.Car(exps).(type) {
		case *ast.Vector:
			// it is a vector
			patternKeyword, ok := pattern.Value[0].(*ast.Keyword)
			if !ok {
				return nil, &EvalError{
					Token:    &patternMatchers.Token,
					ErrorMsg: fmt.Sprintf("expected a keyword, got %T", pattern.Value[0]),
				}
			}
			toMatch, ok := toMatchNode.(*ast.Vector)
			if !ok {
				continue
			}
			toMatchKeyword, ok := toMatch.Value[0].(*ast.Keyword)
			if !ok {
				return nil, &EvalError{
					Token:    &patternMatchers.Token,
					ErrorMsg: fmt.Sprintf("expected a keyword, got %T", pattern.Value[0]),
				}
			}
			if patternKeyword.String() == toMatchKeyword.String() {
				// add variables to env
				// wrap the rest of the expressions in a do
				body := ast.Cons(
					&ast.Symbol{
						Value: "do",
						Token: &tokens.Token{Literal: "do"},
						Type:  &ast.SymbolType{Token: &tokens.Token{Literal: "Symbol"}},
					},
					ast.Cdr(exps))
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

// type MyInt Int
// let x (MyInt 10) ; type is stored in value)
// set x 1
// set x "b" // error ; type assertion is indirected to current value
// type +1 (Fn [Int] Int) ; type is stored in +1 symbol
// defn +1 [x] (+ x 1) ; function is stored in +1 symbol, type is stored in the function
// +1 x
func EvalBuiltInType(typeName ast.Node, node ast.Node, env *ast.Environment, module *ast.Module) (ast.TypeAsserter, error) {
	// fmt.Println("evaluating", node.String())
	form, ok := node.(*ast.List)
	if !ok {
		switch n := node.(type) {
		case *ast.Symbol:
			definition, err := evalSymbol(n, env) // do we separate node and typeasserter env?
			if err != nil {
				return nil, err
			}
			typeAsserter, ok := definition.(ast.TypeAsserter)
			if !ok {
				return nil, &EvalError{
					Token:    n.GetToken(),
					ErrorMsg: fmt.Sprintf("@evalBuiltInType: Expected a type asserter, got %T", definition),
				}
			}
			return typeAsserter, nil
		case *ast.Struct:
			structType := &ast.StructType{Entries: make(map[string]*ast.FieldType)}
			for name, kv := range n.Entries {
				typeVal, err := EvalBuiltInType(typeName, kv.Value, env, module)
				if err != nil {
					return nil, err
				}
				fieldType := &ast.FieldType{
					Field: kv.Key,
					Type:  typeVal,
				}
				structType.Entries[name] = fieldType
			}
			return structType, nil
		// Vector literals
		// type Tuple [Int Int]
		case *ast.Vector:
			elementTypes := []ast.TypeAsserter{}
			for _, elem := range n.Value {
				typeAsserter, err := EvalBuiltInType(typeName, elem, env, module)
				if err != nil {
					return nil, err
				}
				elementTypes = append(elementTypes, typeAsserter)
			}
			return &ast.VecLiteralType{
				Token:       n.GetToken(),
				ElementType: elementTypes,
			}, nil
		// // Struct
		// // type User {:name String, :age Int}
		// case *ast.StructType:
		// 	return evalStructTypeLiteral(n, env)
		// Int, Str, Bool, Nil, CustomType
		default:
			typeAsserter, ok := n.(ast.TypeAsserter)
			if !ok {
				return nil, &EvalError{
					Token:    n.GetToken(),
					ErrorMsg: fmt.Sprintf("@evalBuiltInType:default Expected a type asserter, got %T", n),
				}
			}
			return typeAsserter, nil
		}
	}

	first := ast.Car(form)
	rest := ast.Cdr(form)
	switch first.TokenLiteral() {
	case "List":
		node, err := EvalBuiltInType(typeName, ast.Car(rest), env, module)
		if err != nil {
			return nil, err
		}
		return &ast.ListType{
			Token:       first.GetToken(),
			ElementType: node,
		}, nil
	case "Vec":
		node, err := EvalBuiltInType(typeName, ast.Car(rest), env, module)
		if err != nil {
			return nil, err
		}
		return &ast.VecType{
			Token:       first.GetToken(),
			ElementType: node,
		}, nil
	// type do-sth (Fn [Int] Int)
	case "Fn":
		argsNode := ast.Car(rest)
		argsAsserters := []ast.TypeAsserter{}
		args, _ := argsNode.(*ast.Vector)
		for i, arg := range args.Value {
			if _, ok := arg.(*ast.Spread); ok {
				typeAsserter, err := EvalBuiltInType(typeName, args.Value[i+1], env, module)
				if err != nil {
					return nil, err
				}
				argsAsserters = append(argsAsserters, &ast.VariadicType{
					Token:       arg.GetToken(),
					ElementType: typeAsserter,
				})
				break
			}
			typeAsserter, err := EvalBuiltInType(typeName, arg, env, module)
			if err != nil {
				return nil, err
			}
			argsAsserters = append(argsAsserters, typeAsserter)
		}
		returnTypeNode := ast.Car(ast.Cdr(rest))
		if returnTypeNode == nil {
			return nil, &EvalError{
				Token:    first.GetToken(),
				ErrorMsg: "expected a return type.",
			}
		}
		returnType, err := EvalBuiltInType(typeName, returnTypeNode, env, module)
		if err != nil {
			return nil, err
		}
		return &ast.FnType{
			Token:      first.GetToken(),
			Args:       argsAsserters,
			ReturnType: returnType,
		}, nil
	case "Union":
		union := &ast.Union{
			Token:    first.GetToken(),
			Variants: []ast.TypeAsserter{},
		}
		env.Set(typeName.String(), union)
		// type Expr (Union Int Str (List Expr))
		for _, variant := range rest.Value {
			// TODO: support custom type creation shortcut
			// e.g. Union [InternalServerErr Int] [NotFoundErr Int]
			variantType, err := EvalBuiltInType(typeName, variant, env, module)
			if err != nil {
				return nil, err
			}
			union.Variants = append(union.Variants, variantType)
		}
		return union, nil
	default:
		return nil, &EvalError{
			Token:    first.GetToken(),
			ErrorMsg: fmt.Sprintf("Unknown type: %s", first.String()),
		}
	}
}

func evalType(node ast.Node, rest *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	if len(rest.Value) < 2 {
		return nil, &EvalError{
			Token:    node.GetToken(),
			ErrorMsg: "type requires at least 2 arguments",
		}
	}

	typeName := ast.Car(rest)
	typeNameSymbol, ok := typeName.(*ast.Symbol)
	if !ok {
		return nil, &EvalError{
			Token:    typeName.GetToken(),
			ErrorMsg: fmt.Sprintf("Expected a symbol for type name, got %T", typeName),
		}
	}
	typeDef, err := EvalBuiltInType(typeName, ast.Car(ast.Cdr(rest)), env, module)
	if err != nil {
		return nil, err
	}

	// TODO: better syntax for Fn and Struct
	// Fn and Struct are not CustomType
	var n ast.Node
	switch el := typeDef.(type) {
	case *ast.FnType:
		n = el
	case *ast.Union:
		return el, nil
	default:
		n = &ast.CustomType{
			Token: node.GetToken(),
			Name:  typeNameSymbol,
			Def:   typeDef,
		}
	}

	env.Set(typeName.String(), n)
	return n, nil
}

// func evalTypefn(rest *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
// }

func evalStruct(node *ast.Struct, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	for _, kv := range node.Entries {
		evaluatedVal, err := Eval(kv.Value, env, module)
		if err != nil {
			return nil, err
		}
		kv.Value = evaluatedVal
	}
	return node, nil
}
