// Lisp AST is combination of List, Symbol, Values. End of it. Lisp is a different language!
// Do not try to make it look like other langauges.
// How come macroexpand1 doesn't recurse
// there are 2 types of macro expanion
//   - 1. by eval during execution
//   - 2. by calling macroexpand form, it returns the expanded form but does not eval the final form
package evaluator

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/parser"
	"github.com/sero-lang/lm/tokens"
	"github.com/sero-lang/lm/typechecker"
)

type EvalError struct {
	//FilePath string
	Token    *tokens.Token
	ErrorMsg string
}

func (p *EvalError) Error() string {
	if p.Token != nil {
		return fmt.Sprintf("Eval: %d:%d: %s\n", p.Token.Line, p.Token.Col, p.ErrorMsg)
	}
	return fmt.Sprintf("Eval: %s\n", p.ErrorMsg)
}

// Eval runs the full 3-phase pipeline on node:
//  1. Macro expansion (MacroExpand)
//  2. Static type checking (typechecker.Checker on an isolated TypeEnv snapshot)
//  3. Lean runtime evaluation (evalRuntime)
func Eval(node ast.Node, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	expanded, err := MacroExpand(node, env, module)
	if err != nil {
		return nil, err
	}
	typeEnv := typechecker.FromEnv(env)
	if _, err := typechecker.New(LoadModule).Check(expanded, typeEnv); err != nil {
		return nil, err
	}
	return evalRuntime(expanded, env, module)
}

// EvalExpanded executes an AST node that has already passed macro expansion and static checking.
func EvalExpanded(node ast.Node, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	return evalRuntime(node, env, module)
}

// evalRuntime takes care of the forms during Phase 3 execution.
func evalRuntime(node ast.Node, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	form, ok := node.(*ast.List)
	if !ok {
		switch n := node.(type) {
		case *ast.Symbol:
			return evalSymbol(n, env)
		case *ast.Vector:
			return evalVector(n, env)
		case *ast.Struct:
			return evalStruct(n, env, module)
		default:
			return n, nil
		}
	}

	if len(form.Value) == 0 {
		return form, nil
	}

	first := ast.Car(form)
	rest := ast.Cdr(form)
	switch first.TokenLiteral() {
	case "type":
		return evalType(first, rest, env, module)
	case "anno":
		return evalAnno(first, rest, env)
	case "protocol":
		return evalProtocol(first, rest, env, module)
	case "impl":
		return evalImpl(first, rest, env)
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
		return evalRuntime(syntaxQuote, env, module)
	case "let":
		return evalLet(rest, env, module)
	case "defn":
		return evalDefn(first, rest, env, module)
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
		evaledArg, err := evalRuntime(arg, env, nil)
		if err != nil {
			return nil, err
		}
		return Eval(evaledArg, env, nil)
	default:
		isBareIndent := form.Token.Type == tokens.INDENT && len(rest.Value) == 0
		return applyForm(first, rest, env, module, isBareIndent)
	}
}

// Apply takes care of function calls.
func Apply(fn ast.Node, params *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	return applyForm(fn, params, env, module, false)
}

func applyForm(fn ast.Node, params *ast.List, env *ast.Environment, module *ast.Module, isBareIndent bool) (ast.Node, error) {
	switch el := fn.(type) {
	case *ast.Symbol:
		resolved, ok := env.Get(el.Value)
		if !ok {
			return nil, &EvalError{
				Token:    el.GetToken(),
				ErrorMsg: fmt.Sprintf("Undeclared function %s", el.Value),
			}
		}
		if isBareIndent {
			if fnVal, isFn := resolved.(*ast.Fn); isFn {
				if len(fnVal.NormArgs) == 0 && !fnVal.HasSpread {
					return applyFn(fnVal, nil, el.GetToken(), env)
				}
			}
			// Bare single-token indented value (including non-0-arg functions) evaluates to itself.
			return resolved, nil
		}
		return applyResolved(resolved, el.GetToken(), params, env, module)
	case *ast.List:
		callee, err := evalRuntime(el, env, module)
		if err != nil {
			return nil, err
		}
		if isBareIndent {
			return callee, nil
		}
		return applyResolved(callee, el.GetToken(), params, env, module)
	default:
		if isBareIndent {
			return evalRuntime(fn, env, module)
		}
		return applyResolved(fn, fn.GetToken(), params, env, module)
	}
}

func applyResolved(callee ast.Node, callTok *tokens.Token, params *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	switch el := callee.(type) {
	case *ast.Macro:
		expanded, err := expandMacroOnce(el, params, callTok, env)
		if err != nil {
			return nil, err
		}
		return evalRuntime(expanded, env, module)
	case *ast.Fn:
		evaledParams, err := evalParams(params, env)
		if err != nil {
			return nil, err
		}
		return applyFn(el, evaledParams.Value, callTok, env)
	case *ast.BuiltIn:
		evaledParams, err := evalParams(params, env)
		if err != nil {
			return nil, err
		}
		return applyBuiltIn(el, evaledParams.Value, callTok)
	case *ast.ProtocolFn:
		evaledParams, err := evalParams(params, env)
		if err != nil {
			return nil, err
		}
		return applyProtocolFn(el, evaledParams.Value, callTok, env)
	// values evaluates to themselves
	case *ast.Vector:
		return evalRuntime(el, env, nil)
	case *ast.Struct:
		numberOfArgs := len(params.Value)
		if numberOfArgs != 1 && numberOfArgs != 2 {
			return nil, &EvalError{Token: callTok, ErrorMsg: "A struct takes 1 or 2 arguments."}
		}
		arg1, err := evalRuntime(ast.Car(params), env, module)
		if err != nil {
			return nil, err
		}
		fieldName := arg1.String()
		keyVal, ok := el.Entries[fieldName]
		if !ok {
			fieldTok := arg1.GetToken()
			if fieldTok == nil || (fieldTok.Line == 0 && fieldTok.Col == 0) {
				fieldTok = callTok
			}
			return nil, &EvalError{Token: fieldTok, ErrorMsg: fmt.Sprintf("field %s does not exist", fieldName)}
		}
		// get
		if numberOfArgs == 1 {
			return keyVal.Value, nil
		}
		// set
		arg2 := ast.Car(ast.Cdr(params))
		val, err := evalRuntime(arg2, env, module)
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
			if len(params.Value) == 0 {
				return el, nil
			}
			val, err := evalRuntime(ast.Car(params), env, module)
			if err != nil {
				return nil, err
			}
			err = typeAsserter.ConstructType(val)
			if err != nil {
				return nil, &EvalError{Token: callTok, ErrorMsg: err.Error()}
			}
			return val, nil
		}

		// values evaluates to themselves
		if len(params.Value) != 0 {
			return nil, &EvalError{
				Token:    callTok,
				ErrorMsg: fmt.Sprintf("%s is not callable", el.String()),
			}
		}
		return el, nil
	}
}

// anno greet [Str] Str
// anno greet (Fn [Str] Str)
// anno my_exec Exec
func evalAnno(node ast.Node, rest *ast.List, env *ast.Environment) (ast.Node, error) {
	sigParts := rest.Value
	var whereList *ast.List
	if len(sigParts) >= 3 {
		if wl, ok := typechecker.IsWhereClause(sigParts[len(sigParts)-1]); ok {
			whereList = wl
			sigParts = sigParts[:len(sigParts)-1]
		}
	}

	if len(sigParts) < 2 || len(sigParts) > 3 {
		return nil, &EvalError{
			Token:    node.GetToken(),
			ErrorMsg: "anno requires 2 arguments (name TypeExpr) or 3 arguments (name [ArgTypes] ReturnType), with optional (where ...)",
		}
	}

	nameNode := sigParts[0]
	nameSym, ok := nameNode.(*ast.Symbol)
	if !ok {
		return nil, &EvalError{
			Token:    nameNode.GetToken(),
			ErrorMsg: fmt.Sprintf("Expected a symbol for function name, got %T", nameNode),
		}
	}

	var fnType *ast.FnType
	if len(sigParts) == 3 {
		argsNode := sigParts[1]
		if _, ok := argsNode.(*ast.Vector); !ok {
			return nil, &EvalError{
				Token:    argsNode.GetToken(),
				ErrorMsg: fmt.Sprintf("Expected a vector of argument types in anno, got %T", argsNode),
			}
		}
		var err error
		fnType, err = evalGenericFnType(node.GetToken(), nameSym, argsNode, sigParts[2], whereList, env, nil)
		if err != nil {
			return nil, err
		}
	} else {
		if fnList, ok := sigParts[1].(*ast.List); ok && len(fnList.Value) == 3 && ast.Car(fnList).TokenLiteral() == "Fn" {
			var err error
			fnType, err = evalGenericFnType(node.GetToken(), nameSym, fnList.Value[1], fnList.Value[2], whereList, env, nil)
			if err != nil {
				return nil, err
			}
		} else {
			if whereList != nil {
				return nil, &EvalError{
					Token:    whereList.GetToken(),
					ErrorMsg: "where clause requires an explicit function signature in anno",
				}
			}
			typeDef, err := EvalBuiltInType(nameSym, sigParts[1], env, nil)
			if err != nil {
				return nil, err
			}
			switch t := typeDef.(type) {
			case *ast.FnType:
				fnType = t
			case *ast.CustomType:
				innerFn, ok := t.Def.(*ast.FnType)
				if !ok {
					return nil, &EvalError{
						Token:    sigParts[1].GetToken(),
						ErrorMsg: fmt.Sprintf("anno requires a function type, got %s", t.String()),
					}
				}
				fnType = innerFn
			default:
				return nil, &EvalError{
					Token:    sigParts[1].GetToken(),
					ErrorMsg: fmt.Sprintf("anno requires a function type, got %T", typeDef),
				}
			}
		}
	}

	if err := env.SetAnno(nameSym.Value, fnType); err != nil {
		return nil, &EvalError{Token: nameSym.GetToken(), ErrorMsg: err.Error()}
	}
	return fnType, nil
}

func evalDefn(node ast.Node, l *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	name := ast.Car(l).String()
	typeAsserter, ok := env.PopAnno(name)
	if !ok {
		return nil, &EvalError{
			Token:    node.GetToken(),
			ErrorMsg: fmt.Sprintf("Undeclared function %s, define its type first using 'anno'", name),
		}
	}
	fnType, _ := typeAsserter.(*ast.FnType)
	argsNode := ast.Car(ast.Cdr(l))
	normArgs, hasSpread, err := ast.ParseDefnParams(argsNode, fnType)
	if err != nil {
		return nil, &EvalError{Token: argsNode.GetToken(), ErrorMsg: fmt.Sprintf("defn %s: %v", name, err)}
	}
	fnDef := &ast.Fn{
		Token:     node.GetToken(),
		Name:      name,
		Args:      argsNode,
		Body:      ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, ast.Cdr(ast.Cdr(l))),
		Type:      typeAsserter,
		NormArgs:  normArgs,
		HasSpread: hasSpread,
	}
	if _, err := env.Set(name, fnDef); err != nil {
		return nil, &EvalError{Token: node.GetToken(), ErrorMsg: err.Error()}
	}
	if module != nil {
		module.Exports[name] = fnDef
	}
	return fnDef, nil
}

var moduleRegistery map[string]*ast.Module

func init() {
	moduleRegistery = make(map[string]*ast.Module)
}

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
	if cached, ok := moduleRegistery[moduleName]; ok {
		return cached, nil
	}

	projectRoot, err := GetProjectRoot()
	if err != nil {
		return nil, err
	}

	module := ast.NewModule(moduleName)
	files, err := os.ReadDir(filepath.Join(projectRoot, moduleName))
	if err != nil {
		return nil, fmt.Errorf("cannot load module %s: %w", moduleName, err)
	}

	for _, file := range files {
		if !file.IsDir() && strings.HasSuffix(file.Name(), ".x") {
			env := ast.NewEnvironment()
			if moduleName != "core" && moduleName != "core/types" {
				if _, err := LoadBuiltins(env); err != nil {
					return nil, err
				}
			}
			filePath := filepath.Join(projectRoot, moduleName, file.Name())
			content, err := os.ReadFile(filePath)
			if err != nil {
				return nil, fmt.Errorf("error reading file %s: %w", file.Name(), err)
			}

			p := parser.NewParser(string(content))
			p.Parse()
			if len(p.Errors) != 0 {
				return nil, fmt.Errorf("couldn't parse %s: %s", filePath, p.Errors[0].String())
			}
			if _, err := Eval(p.Program, env, module); err != nil {
				return nil, fmt.Errorf("error loading module %s (%s): %w", moduleName, file.Name(), err)
			}
		}
	}

	moduleRegistery[moduleName] = module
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
	if alias == nil || len(alias.Value) == 0 {
		env.Unset(moduleName)
		env.Set(moduleName, module)
		return module, nil
	}

	switch aliasNode := ast.Car(alias).(type) {
	case *ast.Symbol:
		env.Unset(aliasNode.Value)
		env.Set(aliasNode.Value, module)
		return module, nil
	case *ast.Vector:
		// import module [export1 export2]
		if len(aliasNode.Value) == 0 {
			env.Unset(moduleName)
			env.Set(moduleName, module)
			return module, nil
		}

		for _, val := range aliasNode.Value {
			variableName := val.String()
			exported, exists := module.Exports[variableName]
			if !exists {
				return nil, &EvalError{
					Token:    val.GetToken(),
					ErrorMsg: fmt.Sprintf("module %s does not export '%s'", moduleName, variableName),
				}
			}
			env.Unset(variableName)
			env.Set(variableName, exported)
		}
	default:
		return nil, &EvalError{
			Token:    aliasNode.GetToken(),
			ErrorMsg: fmt.Sprintf("Expected a symbol or a vector of symbols, got %T", aliasNode),
		}
	}
	return module, nil
}

func evalDo(l *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	var val ast.Node
	for _, exp := range l.Value {
		evaluated, err := evalRuntime(exp, env, module)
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
	var falseClause ast.Node
	if len(l.Value) >= 3 {
		falseClause = ast.Car(ast.Cdr(ast.Cdr(l)))
	}
	val, err := evalRuntime(predicate, env, nil)
	if err != nil {
		return nil, err
	}
	if isTruthy(val) {
		return evalRuntime(trueClause, env, nil)
	}
	if falseClause != nil {
		return evalRuntime(falseClause, env, nil)
	}
	return &ast.Nil{Token: &tokens.Token{Type: tokens.NIL, Literal: tokens.NIL}, Type: ast.ANilType}, nil
}

func evalLet(node *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	symbol := ast.Car(node)
	value, err := evalRuntime(ast.Car(ast.Cdr(node)), env, nil)
	if err != nil {
		return nil, err
	}
	if _, err := env.Set(symbol.TokenLiteral(), value); err != nil {
		return nil, &EvalError{Token: symbol.GetToken(), ErrorMsg: err.Error()}
	}

	// only register top level defs
	if module != nil {
		module.Exports[symbol.TokenLiteral()] = value
	}
	// if token literal does not start with _ add it to exports
	return value, nil
}

func evalDefMacro(form *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	macro, err := buildMacroNode(form)
	if err != nil {
		return nil, err
	}
	env.Unset(macro.Name.String())
	env.Set(macro.Name.String(), macro)

	// only register top level defs
	if module != nil {
		module.Exports[macro.Name.TokenLiteral()] = macro
	}

	return macro, nil
}

func evalParams(params *ast.List, env *ast.Environment) (*ast.List, error) {
	evaledParams := &ast.List{
		Value: make([]ast.Node, 0, len(params.Value)),
		Type:  ast.AListType,
	}
	for _, toEvalVal := range params.Value {
		val, err := evalRuntime(toEvalVal, env, nil)
		if err != nil {
			return nil, err
		}
		evaledParams.Value = append(evaledParams.Value, val)
	}
	return evaledParams, nil
}

func evalList(l *ast.List, env *ast.Environment) (ast.Node, error) {
	list := &ast.List{
		Value: make([]ast.Node, 0, len(l.Value)),
		Type:  ast.AListType,
	}
	for _, node := range l.Value {
		val, err := evalRuntime(node, env, nil)
		if err != nil {
			return nil, err
		}
		list.Value = append(list.Value, val)
	}
	return list, nil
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
		Token: v.Token,
		Value: make([]ast.Node, 0, len(v.Value)),
		Type:  v.Type,
	}
	if vector.Type == nil {
		vector.Type = ast.AVecType
	}

	for _, node := range v.Value {
		val, err := evalRuntime(node, env, nil)
		if err != nil {
			return nil, err
		}
		vector.Value = append(vector.Value, val)
	}

	return vector, nil
}

// lookupType looks up a type by symbol name in the environment.
// Built-in types (Int, Str, Bool, Nil, Symbol, Keyword, Expr, List, Vec, Struct)
// and user-defined types all resolve uniformly from env.
func lookupType(sym *ast.Symbol, env *ast.Environment) (ast.TypeAsserter, error) {
	val, ok := env.Get(sym.String())
	if !ok {
		return nil, fmt.Errorf("type not found: %s", sym.String())
	}
	if ta, ok := val.(ast.TypeAsserter); ok {
		return ta, nil
	}
	return nil, fmt.Errorf("not a type: %s", sym.String())
}

// matchPattern attempts to match a value against a pattern
// Returns bindings map and success boolean
func matchPattern(value ast.Node, pattern ast.Node, env *ast.Environment) (map[string]ast.Node, bool) {
	switch p := pattern.(type) {

	// Wildcard `_`, lowercase catch-all binding `val`, or bare Capitalized type symbol (`Int`, `Str`, `Nil`, `MyType`, `Printable`)
	case *ast.Symbol:
		if p.Value == "_" {
			return map[string]ast.Node{}, true
		}
		if ast.IsLowercaseIdent(p.Value) {
			return map[string]ast.Node{p.Value: value}, true
		}
		typeAsserter, err := lookupType(p, env)
		if err != nil {
			return nil, false
		}
		if ast.MatchesValue(typeAsserter, value, false) {
			return map[string]ast.Node{}, true
		}
		return nil, false

	// Type + binding: (Int num), (HTTPError err), (User u), (Printable p)
	case *ast.List:
		if len(p.Value) < 1 {
			return nil, false
		}
		var typeAsserter ast.TypeAsserter
		switch firstElem := p.Value[0].(type) {
		case *ast.Symbol:
			var err error
			typeAsserter, err = lookupType(firstElem, env)
			if err != nil {
				return nil, false
			}
		case *ast.List:
			var err error
			typeAsserter, err = EvalBuiltInType(nil, firstElem, env, nil)
			if err != nil {
				return nil, false
			}
		case ast.TypeAsserter:
			typeAsserter = firstElem
		default:
			return nil, false
		}
		if ast.MatchesValue(typeAsserter, value, false) {
			bindings := map[string]ast.Node{}
			if len(p.Value) >= 2 {
				bindSym, ok := p.Value[1].(*ast.Symbol)
				if ok {
					bindings[bindSym.String()] = value
				}
			}
			return bindings, true
		}
		return nil, false

	// Vector destructure: [x y]
	case *ast.Vector:
		vec, ok := value.(*ast.Vector)
		if !ok || len(vec.Value) != len(p.Value) {
			return nil, false
		}
		bindings := map[string]ast.Node{}
		for i, elem := range p.Value {
			sym, ok := elem.(*ast.Symbol)
			if !ok {
				// Not a binding symbol, could be a literal - for now skip
				return nil, false
			}
			if sym.Value != "_" {
				bindings[sym.String()] = vec.Value[i]
			}
		}
		return bindings, true

	// Literal match: 1, "hello", :keyword, true/false
	case *ast.Number:
		if num, ok := value.(*ast.Number); ok {
			if num.Value == p.Value {
				return map[string]ast.Node{}, true
			}
		}
		return nil, false

	case *ast.String:
		if str, ok := value.(*ast.String); ok {
			if str.Value == p.Value {
				return map[string]ast.Node{}, true
			}
		}
		return nil, false

	case *ast.Keyword:
		if kw, ok := value.(*ast.Keyword); ok {
			if kw.Value == p.Value {
				return map[string]ast.Node{}, true
			}
		}
		return nil, false

	case *ast.Boolean:
		if b, ok := value.(*ast.Boolean); ok {
			if b.Value == p.Value {
				return map[string]ast.Node{}, true
			}
		}
		return nil, false

	case *ast.Nil:
		if _, ok := value.(*ast.Nil); ok {
			return map[string]ast.Node{}, true
		}
		return nil, false
	}

	return nil, false
}

func evalMatch(l *ast.List, env *ast.Environment) (ast.Node, error) {
	if len(l.Value) < 2 {
		panic("match requires at least 2 arguments")
	}

	toMatch, err := evalRuntime(ast.Car(l), env, nil)
	if err != nil {
		return nil, err
	}

	clauses := ast.Cdr(l)
	for _, clause := range clauses.Value {
		clauseList, ok := clause.(*ast.List)
		if !ok {
			continue
		}
		pattern := ast.Car(clauseList)
		body := ast.Cdr(clauseList)

		if bindings, ok := matchPattern(toMatch, pattern, env); ok {
			newEnv := ast.ExtendEnvironment(env)
			for k, v := range bindings {
				newEnv.Set(k, v)
			}
			// Wrap body in do block
			bodyWithDo := ast.Cons(
				&ast.Symbol{
					Value: "do",
					Token: &tokens.Token{Literal: "do"},
					Type:  ast.ASymbolType,
				},
				body)
			return evalRuntime(bodyWithDo, newEnv, nil)
		}
	}

	panic(fmt.Sprintf("No match found for %s", toMatch.String()))
}

// type MyInt Int
// let x (MyInt 10) ; type is stored in value)
// set x 1
// set x "b" // error ; type assertion is indirected to current value
// anno +1 [Int] Int ; pending function signature is stored in env annotations
// defn +1 [x] (+ x 1) ; function is stored in +1 symbol, type is stored in the function
// +1 x
func evalFnType(tok *tokens.Token, typeName ast.Node, argsNode ast.Node, returnTypeNode ast.Node, env *ast.Environment, module *ast.Module) (*ast.FnType, error) {
	args, ok := argsNode.(*ast.Vector)
	if !ok {
		return nil, &EvalError{
			Token:    tok,
			ErrorMsg: fmt.Sprintf("Expected a vector of argument types, got %T", argsNode),
		}
	}
	argsAsserters := []ast.TypeAsserter{}
	for i, arg := range args.Value {
		if _, ok := arg.(*ast.Spread); ok {
			if i+1 >= len(args.Value) {
				return nil, &EvalError{
					Token:    arg.GetToken(),
					ErrorMsg: "Expected a type after '..'",
				}
			}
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
	if returnTypeNode == nil {
		return nil, &EvalError{
			Token:    tok,
			ErrorMsg: "expected a return type.",
		}
	}
	returnType, err := EvalBuiltInType(typeName, returnTypeNode, env, module)
	if err != nil {
		return nil, err
	}
	return &ast.FnType{
		Token:      tok,
		Args:       argsAsserters,
		ReturnType: returnType,
	}, nil
}

func EvalBuiltInType(typeName ast.Node, node ast.Node, env *ast.Environment, module *ast.Module) (ast.TypeAsserter, error) {
	// fmt.Println("evaluating", node.String())
	form, ok := node.(*ast.List)
	if !ok {
		switch n := node.(type) {
		case *ast.Symbol:
			// Look up built-in and custom types uniformly in environment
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
	// type MyMap (Map Keyword Str)
	case "Map":
		keyType, err := EvalBuiltInType(typeName, ast.Car(rest), env, module)
		if err != nil {
			return nil, err
		}
		valueType, err := EvalBuiltInType(typeName, ast.Car(ast.Cdr(rest)), env, module)
		if err != nil {
			return nil, err
		}
		return &ast.MapType{
			Token:     first.GetToken(),
			KeyType:   keyType,
			ValueType: valueType,
		}, nil
	// type Callback (Fn [Int] Int)
	case "Fn":
		var returnTypeNode ast.Node
		if len(rest.Value) >= 2 {
			returnTypeNode = rest.Value[1]
		}
		return evalFnType(first.GetToken(), typeName, ast.Car(rest), returnTypeNode, env, module)
	case "Union":
		union := &ast.Union{
			Token:    first.GetToken(),
			Variants: []ast.TypeAsserter{},
		}
		// Bind recursive type name in a child scope so evalType's env.Set does not collide.
		unionEnv := env
		if typeName != nil {
			unionEnv = ast.ExtendEnvironment(env)
			unionEnv.Set(typeName.String(), union)
		}
		// type Expr (Union Int Str (List Expr))
		for _, variant := range rest.Value {
			// TODO: support custom type creation shortcut
			// e.g. Union [InternalServerErr Int] [NotFoundErr Int]
			variantType, err := EvalBuiltInType(typeName, variant, unionEnv, module)
			if err != nil {
				return nil, err
			}
			union.Variants = append(union.Variants, variantType)
		}
		return union, nil
	default:
		// Check if first is a symbol that resolves to a TypeFn
		// e.g., (Maybe Int) where Maybe is a typefn
		if sym, ok := first.(*ast.Symbol); ok {
			definition, err := evalSymbol(sym, env)
			if err == nil {
				if typeFn, ok := definition.(*ast.TypeFn); ok {
					// Create a new environment with type args bound
					typeEnv := ast.ExtendEnvironment(env)
					for i, arg := range typeFn.Args {
						if i < len(rest.Value) {
							argType, err := EvalBuiltInType(typeName, rest.Value[i], env, module)
							if err != nil {
								return nil, err
							}
							// TypeAsserter types implement Node interface
							argNode, ok := argType.(ast.Node)
							if !ok {
								return nil, &EvalError{
									Token:    rest.Value[i].GetToken(),
									ErrorMsg: fmt.Sprintf("Type arg is not a Node: %T", argType),
								}
							}
							typeEnv.Set(arg.String(), argNode)
						}
					}
					// Evaluate the body with the type args bound
					return EvalBuiltInType(typeName, typeFn.Body, typeEnv, module)
				}
			}
		}
		return nil, &EvalError{
			Token:    first.GetToken(),
			ErrorMsg: fmt.Sprintf("Unknown type: %s", first.String()),
		}
	}
}

func evalGenericFnType(tok *tokens.Token, nameSym *ast.Symbol, argsNode ast.Node, returnTypeNode ast.Node, whereList *ast.List, env *ast.Environment, outerTypeParams map[string]bool) (*ast.FnType, error) {
	seen := make(map[string]bool)
	var discovered []string
	collectRuntimeLowercaseVars(argsNode, seen, &discovered)
	collectRuntimeLowercaseVars(returnTypeNode, seen, &discovered)
	if whereList != nil {
		for _, item := range whereList.Value[1:] {
			if clause, ok := item.(*ast.List); ok && len(clause.Value) >= 2 {
				for _, arg := range clause.Value[1:] {
					collectRuntimeLowercaseVars(arg, seen, &discovered)
				}
			}
		}
	}

	var localTypeParams []string
	genEnv := env
	if len(discovered) > 0 {
		genEnv = ast.ExtendEnvironment(env)
		for _, name := range discovered {
			if outerTypeParams != nil && outerTypeParams[name] {
				continue
			}
			localTypeParams = append(localTypeParams, name)
			genEnv.Unset(name)
			genEnv.Set(name, &ast.TypeVar{Token: tok, Name: name})
		}
	}

	fnType, err := evalFnType(tok, nameSym, argsNode, returnTypeNode, genEnv, nil)
	if err != nil {
		return nil, err
	}
	fnType.TypeParams = localTypeParams

	if whereList != nil {
		constraints, err := parseRuntimeWhereClause(whereList, genEnv)
		if err != nil {
			return nil, err
		}
		fnType.Constraints = constraints
	}
	return fnType, nil
}

func collectRuntimeLowercaseVars(node ast.Node, seen map[string]bool, out *[]string) {
	if node == nil {
		return
	}
	switch n := node.(type) {
	case *ast.Symbol:
		if ast.IsLowercaseIdent(n.Value) && !seen[n.Value] {
			seen[n.Value] = true
			*out = append(*out, n.Value)
		}
	case *ast.Vector:
		for _, elem := range n.Value {
			if _, isSpread := elem.(*ast.Spread); isSpread {
				continue
			}
			collectRuntimeLowercaseVars(elem, seen, out)
		}
	case *ast.Struct:
		for _, kv := range n.Entries {
			collectRuntimeLowercaseVars(kv.Value, seen, out)
		}
	case *ast.List:
		if len(n.Value) <= 1 {
			return
		}
		for _, elem := range n.Value[1:] {
			collectRuntimeLowercaseVars(elem, seen, out)
		}
	}
}

func parseRuntimeWhereClause(whereList *ast.List, env *ast.Environment) ([]*ast.TypeConstraint, error) {
	if len(whereList.Value) < 2 {
		return nil, &EvalError{Token: whereList.GetToken(), ErrorMsg: "where requires at least one protocol constraint"}
	}
	constraints := make([]*ast.TypeConstraint, 0, len(whereList.Value)-1)
	for _, item := range whereList.Value[1:] {
		clause, ok := item.(*ast.List)
		if !ok || len(clause.Value) < 2 {
			return nil, &EvalError{Token: item.GetToken(), ErrorMsg: "where constraint must be (Protocol TypeArg...)"}
		}
		protoSym, ok := clause.Value[0].(*ast.Symbol)
		if !ok {
			return nil, &EvalError{Token: clause.Value[0].GetToken(), ErrorMsg: "expected protocol name in where constraint"}
		}
		val, found := env.Get(protoSym.Value)
		if !found {
			return nil, &EvalError{Token: protoSym.GetToken(), ErrorMsg: fmt.Sprintf("unknown protocol '%s' in where constraint", protoSym.Value)}
		}
		proto, ok := val.(*ast.Protocol)
		if !ok {
			return nil, &EvalError{Token: protoSym.GetToken(), ErrorMsg: fmt.Sprintf("'%s' is not a protocol", protoSym.Value)}
		}
		args := make([]ast.TypeAsserter, len(clause.Value)-1)
		for i, an := range clause.Value[1:] {
			ta, err := EvalBuiltInType(nil, an, env, nil)
			if err != nil {
				return nil, err
			}
			args[i] = ta
		}
		constraints = append(constraints, &ast.TypeConstraint{
			Token:        clause.GetToken(),
			ProtocolName: proto.Name.Value,
			Protocol:     proto,
			Args:         args,
		})
	}
	return constraints, nil
}

func evalType(node ast.Node, rest *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	if len(rest.Value) < 2 || len(rest.Value) > 3 {
		return nil, &EvalError{
			Token:    node.GetToken(),
			ErrorMsg: "type requires (type Name TypeExpr) or (type Name [TypeParams] TypeExpr)",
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
	if !ast.IsUppercaseIdent(typeNameSymbol.Value) {
		return nil, &EvalError{
			Token:    typeNameSymbol.GetToken(),
			ErrorMsg: fmt.Sprintf("type name '%s' must start with an uppercase letter", typeNameSymbol.Value),
		}
	}

	// Parameterized type: `type Maybe [t] (Union Nil t)`
	if len(rest.Value) == 3 {
		argsNode := rest.Value[1]
		argsVec, ok := argsNode.(*ast.Vector)
		if !ok || len(argsVec.Value) == 0 {
			return nil, &EvalError{
				Token:    argsNode.GetToken(),
				ErrorMsg: fmt.Sprintf("parameterized type %s requires a non-empty vector of lowercase type parameters", typeNameSymbol.Value),
			}
		}
		args := make([]*ast.Symbol, 0, len(argsVec.Value))
		for _, arg := range argsVec.Value {
			sym, ok := arg.(*ast.Symbol)
			if !ok {
				return nil, &EvalError{
					Token:    arg.GetToken(),
					ErrorMsg: fmt.Sprintf("Expected a symbol in type parameters, got %T", arg),
				}
			}
			if !ast.IsLowercaseIdent(sym.Value) {
				return nil, &EvalError{
					Token:    sym.GetToken(),
					ErrorMsg: fmt.Sprintf("type parameter '%s' must start with a lowercase letter", sym.Value),
				}
			}
			args = append(args, sym)
		}
		typeFn := &ast.TypeFn{
			Token: node.GetToken(),
			Name:  typeNameSymbol,
			Args:  args,
			Body:  rest.Value[2],
		}
		if _, err := env.Set(typeNameSymbol.Value, typeFn); err != nil {
			return nil, &EvalError{Token: typeNameSymbol.GetToken(), ErrorMsg: err.Error()}
		}
		if module != nil {
			module.Exports[typeNameSymbol.Value] = typeFn
		}
		return typeFn, nil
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
		// Wrap union in CustomType so it has a name
		n = &ast.CustomType{
			Token: node.GetToken(),
			Name:  typeNameSymbol,
			Def:   el,
		}
	default:
		n = &ast.CustomType{
			Token: node.GetToken(),
			Name:  typeNameSymbol,
			Def:   typeDef,
		}
	}

	if _, err := env.Set(typeName.String(), n); err != nil {
		return nil, &EvalError{Token: typeName.GetToken(), ErrorMsg: err.Error()}
	}
	// Export type to module
	if module != nil {
		module.Exports[typeName.String()] = n
	}
	return n, nil
}

func evalStruct(node *ast.Struct, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	entries := make(map[string]*ast.StructField, len(node.Entries))
	for k, kv := range node.Entries {
		evaluatedVal, err := evalRuntime(kv.Value, env, module)
		if err != nil {
			return nil, err
		}
		entries[k] = &ast.StructField{Key: kv.Key, Value: evaluatedVal}
	}
	t := node.Type
	if t == nil {
		t = ast.AAnyStructType
	}
	return &ast.Struct{
		Token:   node.Token,
		Entries: entries,
		Type:    t,
	}, nil
}
