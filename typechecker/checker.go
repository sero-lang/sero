package typechecker

import (
	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

// Checker is the static evaluator (Phase 2) for lm.
// It maps expressions to static types without executing runtime side effects.
type Checker struct {
	LoadModule ModuleLoader
	nextVarID  int
}

func (c *Checker) freshVarID() int {
	c.nextVarID++
	return c.nextVarID
}

// New creates a new Checker with an optional ModuleLoader for resolving `import`.
func New(loader ModuleLoader) *Checker {
	return &Checker{LoadModule: loader}
}

// Check statically evaluates node in env and returns its inferred static type.
func (c *Checker) Check(node ast.Node, env *TypeEnv) (ast.TypeAsserter, error) {
	if node == nil {
		return ast.ANilType, nil
	}

	form, ok := node.(*ast.List)
	if !ok {
		return c.checkAtom(node, env)
	}

	if len(form.Value) == 0 {
		return ast.AEmptyListType, nil
	}

	first := ast.Car(form)
	rest := ast.Cdr(form)

	switch first.TokenLiteral() {
	case "type":
		return c.checkType(first, rest, env)
	case "anno":
		return c.checkAnno(first, rest, env)
	case "defn":
		return c.checkDefn(first, rest, env)
	case "protocol":
		return c.checkProtocol(first, rest, env)
	case "impl":
		return c.checkImpl(first, rest, env)
	case "import":
		return c.checkImport(first, rest, env)
	case "do":
		return c.checkDo(rest, env)
	case "let":
		return c.checkLet(first, rest, env)
	case "if":
		return c.checkIf(first, rest, env)
	case "match":
		return c.checkMatch(first, rest, env)
	case "list":
		return c.checkList(rest, env)
	case "quote", "'":
		if len(rest.Value) == 0 {
			return ast.ANilType, nil
		}
		return quotedNodeType(ast.Car(rest)), nil
	case "`":
		if len(rest.Value) == 0 {
			return ast.AListType, nil
		}
		return c.checkSyntaxQuote(ast.Car(rest), env)
	case "defmacro":
		return c.checkDefMacro(first, rest)
	case "eval":
		if len(rest.Value) != 1 {
			return nil, typeErr(first.GetToken(), "eval requires 1 argument")
		}
		if _, err := c.Check(ast.Car(rest), env); err != nil {
			return nil, err
		}
		return ast.ExpType, nil
	default:
		return c.checkCall(form, first, rest, env)
	}
}

func (c *Checker) checkAtom(node ast.Node, env *TypeEnv) (ast.TypeAsserter, error) {
	switch n := node.(type) {
	case *ast.Number:
		return ast.AIntType, nil
	case *ast.String:
		return ast.AStrType, nil
	case *ast.Boolean:
		return ast.ABoolType, nil
	case *ast.Nil:
		return ast.ANilType, nil
	case *ast.Keyword:
		return ast.AKeywordType, nil
	case *ast.Symbol:
		b, ok := env.Get(n.Value)
		if !ok {
			return nil, typeErr(n.GetToken(), "Undeclared symbol %s", n.Value)
		}
		switch b.Kind {
		case BindValue, BindType, BindProtocol:
			return b.Type, nil
		default:
			return nil, typeErr(n.GetToken(), "'%s' cannot be used as a value", n.Value)
		}
	case *ast.Vector:
		elemTypes := make([]ast.TypeAsserter, len(n.Value))
		for i, elem := range n.Value {
			et, err := c.Check(elem, env)
			if err != nil {
				return nil, err
			}
			elemTypes[i] = et
		}
		return &ast.VecLiteralType{Token: n.GetToken(), ElementType: elemTypes}, nil
	case *ast.Struct:
		entries := make(map[string]*ast.FieldType, len(n.Entries))
		for k, kv := range n.Entries {
			vt, err := c.Check(kv.Value, env)
			if err != nil {
				return nil, err
			}
			entries[k] = &ast.FieldType{Field: kv.Key, Type: vt}
		}
		return &ast.StructType{Token: n.GetToken(), Entries: entries}, nil
	default:
		if ta, ok := node.(ast.TypeAsserter); ok {
			return ta, nil
		}
		if t := node.GetType(); t != nil {
			return t, nil
		}
		return ast.ExpType, nil
	}
}

func (c *Checker) checkDo(rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	var last ast.TypeAsserter = ast.ANilType
	for _, exp := range rest.Value {
		t, err := c.Check(exp, env)
		if err != nil {
			return nil, err
		}
		last = t
	}
	return last, nil
}

func (c *Checker) checkType(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	if len(rest.Value) < 2 || len(rest.Value) > 3 {
		return nil, typeErr(first.GetToken(), "type requires (type Name TypeExpr) or (type Name [TypeParams] TypeExpr)")
	}
	nameSym, ok := rest.Value[0].(*ast.Symbol)
	if !ok {
		return nil, typeErr(rest.Value[0].GetToken(), "Expected a symbol for type name, got %T", rest.Value[0])
	}
	if !ast.IsUppercaseIdent(nameSym.Value) {
		return nil, typeErr(nameSym.GetToken(), "type name '%s' must start with an uppercase letter", nameSym.Value)
	}
	if _, exists := env.GetLocal(nameSym.Value); exists {
		return nil, typeErr(nameSym.GetToken(), "redefinition of '%s'", nameSym.Value)
	}

	// Parameterized type: `type Maybe [t] (Union Nil t)`
	if len(rest.Value) == 3 {
		argsVec, ok := rest.Value[1].(*ast.Vector)
		if !ok || len(argsVec.Value) == 0 {
			return nil, typeErr(rest.Value[1].GetToken(), "parameterized type %s requires a non-empty vector of lowercase type parameters", nameSym.Value)
		}
		args := make([]*ast.Symbol, 0, len(argsVec.Value))
		seen := make(map[string]bool, len(argsVec.Value))
		for _, a := range argsVec.Value {
			sym, ok := a.(*ast.Symbol)
			if !ok {
				return nil, typeErr(a.GetToken(), "Expected a symbol in type parameters, got %T", a)
			}
			if !ast.IsLowercaseIdent(sym.Value) {
				return nil, typeErr(sym.GetToken(), "type parameter '%s' must start with a lowercase letter", sym.Value)
			}
			if seen[sym.Value] {
				return nil, typeErr(sym.GetToken(), "duplicate type parameter '%s' in type %s", sym.Value, nameSym.Value)
			}
			seen[sym.Value] = true
			args = append(args, sym)
		}
		tf := &ast.TypeFn{
			Token: first.GetToken(),
			Name:  nameSym,
			Args:  args,
			Body:  rest.Value[2],
		}
		if err := env.Set(nameSym.Value, Binding{Kind: BindTypeFn, Def: tf}); err != nil {
			return nil, typeErr(nameSym.GetToken(), "%v", err)
		}
		return ast.ANilType, nil
	}

	typeDef, err := EvalTypeExpr(nameSym, rest.Value[1], env)
	if err != nil {
		return nil, err
	}

	var result ast.TypeAsserter
	switch el := typeDef.(type) {
	case *ast.FnType:
		result = el
	default:
		result = &ast.CustomType{
			Token: first.GetToken(),
			Name:  nameSym,
			Def:   typeDef,
		}
	}
	resultNode, _ := result.(ast.Node)
	if err := env.Set(nameSym.Value, Binding{Kind: BindType, Type: result, Def: resultNode}); err != nil {
		return nil, typeErr(nameSym.GetToken(), "%v", err)
	}
	return result, nil
}

func (c *Checker) checkAnno(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	sigParts := rest.Value
	var whereList *ast.List
	if len(sigParts) >= 3 {
		if wl, ok := IsWhereClause(sigParts[len(sigParts)-1]); ok {
			whereList = wl
			sigParts = sigParts[:len(sigParts)-1]
		}
	}

	if len(sigParts) < 2 || len(sigParts) > 3 {
		return nil, typeErr(first.GetToken(), "anno requires 2 arguments (name TypeExpr) or 3 arguments (name [ArgTypes] ReturnType), with optional (where ...)")
	}
	nameSym, ok := sigParts[0].(*ast.Symbol)
	if !ok {
		return nil, typeErr(sigParts[0].GetToken(), "Expected a symbol for function name, got %T", sigParts[0])
	}

	var fnType *ast.FnType
	if len(sigParts) == 3 {
		if _, ok := sigParts[1].(*ast.Vector); !ok {
			return nil, typeErr(sigParts[1].GetToken(), "Expected a vector of argument types in anno, got %T", sigParts[1])
		}
		var err error
		fnType, err = EvalGenericFnType(first.GetToken(), nameSym, sigParts[1], sigParts[2], whereList, env, nil)
		if err != nil {
			return nil, err
		}
	} else {
		if fnList, ok := sigParts[1].(*ast.List); ok && len(fnList.Value) == 3 && ast.Car(fnList).TokenLiteral() == "Fn" {
			var err error
			fnType, err = EvalGenericFnType(first.GetToken(), nameSym, fnList.Value[1], fnList.Value[2], whereList, env, nil)
			if err != nil {
				return nil, err
			}
		} else {
			if whereList != nil {
				return nil, typeErr(whereList.GetToken(), "where clause requires an explicit function signature in anno")
			}
			typeDef, err := EvalTypeExpr(nameSym, sigParts[1], env)
			if err != nil {
				return nil, err
			}
			switch t := typeDef.(type) {
			case *ast.FnType:
				fnType = t
			case *ast.CustomType:
				innerFn, ok := t.Def.(*ast.FnType)
				if !ok {
					return nil, typeErr(sigParts[1].GetToken(), "anno requires a function type, got %s", t.String())
				}
				fnType = innerFn
			default:
				return nil, typeErr(sigParts[1].GetToken(), "anno requires a function type, got %T", typeDef)
			}
		}
	}

	if err := env.SetAnno(nameSym.Value, fnType); err != nil {
		return nil, typeErr(nameSym.GetToken(), "%v", err)
	}
	return fnType, nil
}

func (c *Checker) checkDefMacro(first ast.Node, rest *ast.List) (ast.TypeAsserter, error) {
	if len(rest.Value) >= 1 {
		if _, ok := rest.Value[0].(*ast.Symbol); !ok {
			return nil, typeErr(nodeToken(rest.Value[0], first.GetToken()), "Expected a symbol for defmacro name, got %T", rest.Value[0])
		}
	}
	if len(rest.Value) < 3 {
		return nil, typeErr(first.GetToken(), "defmacro requires a name, parameter vector, and body")
	}
	nameSym := rest.Value[0].(*ast.Symbol)
	argsNode := rest.Value[1]
	if _, _, err := ast.ParseDefnParams(argsNode, nil); err != nil {
		return nil, typeErr(nodeToken(argsNode, first.GetToken()), "defmacro %s: %v", nameSym.Value, err)
	}
	return ast.ANilType, nil
}

func (c *Checker) checkDefn(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	if len(rest.Value) >= 1 {
		if _, ok := rest.Value[0].(*ast.Symbol); !ok {
			return nil, typeErr(nodeToken(rest.Value[0], first.GetToken()), "Expected a symbol for defn name, got %T", rest.Value[0])
		}
	}
	if len(rest.Value) < 3 {
		return nil, typeErr(first.GetToken(), "defn requires a name, parameter vector, and body")
	}
	nameSym := rest.Value[0].(*ast.Symbol)
	name := nameSym.Value

	annoType, ok := env.PopAnno(name)
	if !ok {
		return nil, typeErr(nameSym.GetToken(), "Undeclared function %s, define its type first using 'anno'", name)
	}
	fnType, ok := annoType.(*ast.FnType)
	if !ok {
		return nil, typeErr(nameSym.GetToken(), "Expected a function type asserter for %s, got %T", name, annoType)
	}
	if _, exists := env.GetLocal(name); exists {
		return nil, typeErr(nameSym.GetToken(), "redefinition of '%s' (plain defn is single-definition; use protocol/impl for polymorphism)", name)
	}

	argsNode := rest.Value[1]
	normArgs, _, err := ast.ParseDefnParams(argsNode, fnType)
	if err != nil {
		return nil, typeErr(argsNode.GetToken(), "defn %s: %v", name, err)
	}

	// Bind function before checking body to allow recursive calls.
	if err := env.Set(name, Binding{Kind: BindValue, Type: fnType}); err != nil {
		return nil, typeErr(nameSym.GetToken(), "%v", err)
	}

	bodyEnv := env.Extend()
	bindParamsToTypeEnv(bodyEnv, normArgs, fnType)
	if len(fnType.Constraints) > 0 {
		bodyEnv.AddConstraints(fnType.Constraints...)
	}

	bodyExprs := ast.Cdr(ast.Cdr(rest))
	body := ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, bodyExprs)
	bodyType, err := c.Check(body, bodyEnv)
	if err != nil {
		env.Unset(name)
		return nil, err
	}
	if !isAssignableInEnv(bodyType, fnType.ReturnType, false, bodyEnv) {
		env.Unset(name)
		retTok := first.GetToken()
		if len(bodyExprs.Value) > 0 {
			retTok = nodeToken(bodyExprs.Value[len(bodyExprs.Value)-1], retTok)
		}
		return nil, typeErr(retTok, "defn %s: return type mismatch: expected %s, got %s",
			name, ast.TypeName(fnType.ReturnType), ast.TypeName(bodyType))
	}
	return fnType, nil
}

func bindParamsToTypeEnv(bodyEnv *TypeEnv, normArgs []string, fnType *ast.FnType) {
	for i, paramName := range normArgs {
		var paramType ast.TypeAsserter
		if vt, isVar := fnType.Args[i].(*ast.VariadicType); isVar {
			paramType = &ast.ListType{Token: vt.Token, ElementType: vt.ElementType}
		} else {
			paramType = fnType.Args[i]
		}
		bodyEnv.SetReplace(paramName, Binding{Kind: BindValue, Type: paramType})
	}
}

func (c *Checker) checkImport(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	if len(rest.Value) < 1 {
		return nil, typeErr(first.GetToken(), "import requires a module name")
	}
	if c.LoadModule == nil {
		return nil, typeErr(first.GetToken(), "import is not supported without a module loader")
	}
	moduleName := ast.Car(rest).String()
	mod, err := c.LoadModule(moduleName)
	if err != nil {
		return nil, typeErr(first.GetToken(), "failed to import module %s: %v", moduleName, err)
	}

	alias := ast.Cdr(rest)
	if alias == nil || len(alias.Value) == 0 {
		env.SetReplace(moduleName, Binding{Kind: BindModule, Def: mod})
		return ast.ANilType, nil
	}

	switch aliasNode := ast.Car(alias).(type) {
	case *ast.Symbol:
		env.SetReplace(aliasNode.Value, Binding{Kind: BindModule, Def: mod})
	case *ast.Vector:
		if len(aliasNode.Value) == 0 {
			env.SetReplace(moduleName, Binding{Kind: BindModule, Def: mod})
			return ast.ANilType, nil
		}
		clonedProtos := make(map[*ast.Protocol]*ast.Protocol)
		for _, val := range aliasNode.Value {
			varName := val.String()
			exported, ok := mod.Exports[varName]
			if !ok {
				return nil, typeErr(val.GetToken(), "module %s does not export '%s'", moduleName, varName)
			}
			if b, ok := BindingFromNode(exported, clonedProtos); ok {
				env.SetReplace(varName, b)
			}
		}
	default:
		return nil, typeErr(aliasNode.GetToken(), "Expected a symbol or a vector of symbols, got %T", aliasNode)
	}
	return ast.ANilType, nil
}

func (c *Checker) checkLet(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	if len(rest.Value) < 2 {
		return nil, typeErr(first.GetToken(), "let requires a symbol and a value expression")
	}
	sym, ok := rest.Value[0].(*ast.Symbol)
	if !ok {
		return nil, typeErr(rest.Value[0].GetToken(), "Expected a symbol in let, got %T", rest.Value[0])
	}
	valType, err := c.Check(rest.Value[1], env)
	if err != nil {
		return nil, err
	}
	if err := env.Set(sym.Value, Binding{Kind: BindValue, Type: valType}); err != nil {
		return nil, typeErr(sym.GetToken(), "%v", err)
	}
	return valType, nil
}

func (c *Checker) checkIf(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	if len(rest.Value) < 2 || len(rest.Value) > 3 {
		return nil, typeErr(first.GetToken(), "if requires 2 or 3 arguments")
	}
	if _, err := c.Check(rest.Value[0], env); err != nil {
		return nil, err
	}
	trueType, err := c.Check(rest.Value[1], env)
	if err != nil {
		return nil, err
	}
	var falseType ast.TypeAsserter = ast.ANilType
	if len(rest.Value) == 3 && rest.Value[2] != nil {
		falseType, err = c.Check(rest.Value[2], env)
		if err != nil {
			return nil, err
		}
	}
	return ast.CombineTypes(trueType, falseType), nil
}

func (c *Checker) checkList(rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	if len(rest.Value) == 0 {
		return ast.AEmptyListType, nil
	}
	elemTypes := make([]ast.TypeAsserter, len(rest.Value))
	for i, elem := range rest.Value {
		et, err := c.Check(elem, env)
		if err != nil {
			return nil, err
		}
		elemTypes[i] = et
	}
	return &ast.ListType{
		Token:       &tokens.Token{Literal: "List"},
		ElementType: ast.CombineTypes(elemTypes...),
	}, nil
}

func (c *Checker) checkSyntaxQuote(template ast.Node, env *TypeEnv) (ast.TypeAsserter, error) {
	if err := c.checkUnquotes(template, env); err != nil {
		return nil, err
	}
	return ast.AListType, nil
}

func (c *Checker) checkUnquotes(node ast.Node, env *TypeEnv) error {
	switch n := node.(type) {
	case *ast.List:
		unquote := false
		for _, elem := range n.Value {
			if elem.TokenLiteral() == "~" {
				unquote = true
				continue
			}
			if unquote {
				if elem.TokenLiteral() == ".." {
					continue
				}
				if _, err := c.Check(elem, env); err != nil {
					return err
				}
				unquote = false
				continue
			}
			if err := c.checkUnquotes(elem, env); err != nil {
				return err
			}
		}
	case *ast.Vector:
		for _, elem := range n.Value {
			if err := c.checkUnquotes(elem, env); err != nil {
				return err
			}
		}
	case *ast.Struct:
		for _, kv := range n.Entries {
			if err := c.checkUnquotes(kv.Value, env); err != nil {
				return err
			}
		}
	}
	return nil
}

func quotedNodeType(n ast.Node) ast.TypeAsserter {
	switch n := n.(type) {
	case *ast.Number:
		return ast.AIntType
	case *ast.String:
		return ast.AStrType
	case *ast.Boolean:
		return ast.ABoolType
	case *ast.Nil:
		return ast.ANilType
	case *ast.Keyword:
		return ast.AKeywordType
	case *ast.Symbol:
		return ast.ASymbolType
	case *ast.List:
		if len(n.Value) == 0 {
			return ast.AEmptyListType
		}
		return ast.AListType
	case *ast.Vector:
		return ast.AVecType
	case *ast.Struct:
		return ast.AAnyStructType
	default:
		return ast.ExpType
	}
}

func (c *Checker) checkCall(form *ast.List, first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	isBareIndent := form.Token.Type == tokens.INDENT && len(rest.Value) == 0

	// Bare single-element indented line (e.g. `u` in `defn id [u]\n\tu`, or 0-arg `answer`, or `42`):
	if isBareIndent {
		if sym, ok := first.(*ast.Symbol); ok {
			b, found := env.Get(sym.Value)
			if !found {
				return nil, typeErr(sym.GetToken(), "Undeclared symbol %s", sym.Value)
			}
			if b.Kind == BindValue {
				// 0-arg non-variadic function on a bare line calls it (e.g. `answer` -> 42).
				if fnType, ok := b.Type.(*ast.FnType); ok && len(fnType.Args) == 0 {
					return fnType.ReturnType, nil
				}
				// Otherwise a single value / non-0-arg function evaluates to itself.
				return b.Type, nil
			}
			return b.Type, nil
		}
		return c.Check(first, env)
	}

	// Explicit call or call with >= 1 argument.
	callName := first.String()
	callTok := nodeToken(first, form.GetToken())

	// Check if callee is a type or protocol symbol (type construction).
	if sym, ok := first.(*ast.Symbol); ok {
		b, found := env.Get(sym.Value)
		if !found {
			return nil, typeErr(sym.GetToken(), "Undeclared function %s", sym.Value)
		}
		switch b.Kind {
		case BindType:
			return c.checkTypeConstruction(sym, b.Type, rest, env)
		case BindProtocol:
			return nil, typeErr(sym.GetToken(), "cannot construct protocol %s directly", sym.Value)
		case BindTypeFn:
			return nil, typeErr(sym.GetToken(), "parameterized type %s cannot be called as a value function", sym.Value)
		case BindModule:
			return nil, typeErr(sym.GetToken(), "module %s is not callable", sym.Value)
		}
	}

	calleeType, err := c.Check(first, env)
	if err != nil {
		return nil, err
	}

	argTypes := make([]ast.TypeAsserter, len(rest.Value))
	for i, arg := range rest.Value {
		at, err := c.Check(arg, env)
		if err != nil {
			return nil, err
		}
		argTypes[i] = at
	}

	switch ct := calleeType.(type) {
	case *ast.FnType:
		if ct.IsGeneric() {
			return c.checkGenericCall(callTok, callName, ct, rest.Value, argTypes, env)
		}
		if err := checkCallArgs(callTok, callName, ct, rest.Value, argTypes, env); err != nil {
			return nil, err
		}
		return ct.ReturnType, nil

	case *ast.ProtocolMethodType:
		return c.checkProtocolCall(callTok, ct.Fn, rest.Value, argTypes, env)

	case *ast.StructType:
		return checkStructAccess(callTok, calleeType, ct, rest.Value, argTypes)

	case *ast.CustomType:
		if st, ok := ct.Def.(*ast.StructType); ok {
			return checkStructAccess(callTok, calleeType, st, rest.Value, argTypes)
		}
		return nil, typeErr(callTok, "%s is not callable", callName)

	default:
		return nil, typeErr(callTok, "%s is not callable", callName)
	}
}

func (c *Checker) checkTypeConstruction(sym *ast.Symbol, targetType ast.TypeAsserter, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	if len(rest.Value) != 1 {
		return nil, typeErr(sym.GetToken(), "%s: type constructor expects 1 argument, got %d", sym.Value, len(rest.Value))
	}
	argType, err := c.Check(rest.Value[0], env)
	if err != nil {
		return nil, err
	}
	expected := targetType
	if ct, ok := targetType.(*ast.CustomType); ok {
		expected = ct.Def
	}
	if !ast.IsAssignableTo(argType, expected, false) {
		return nil, typeErr(nodeToken(rest.Value[0], sym.GetToken()), "%s: cannot construct %s from %s (expected %s)",
			sym.Value, ast.TypeName(targetType), ast.TypeName(argType), ast.TypeName(expected))
	}
	return targetType, nil
}

func checkCallArgs(callTok *tokens.Token, fnName string, fnType *ast.FnType, argNodes []ast.Node, argTypes []ast.TypeAsserter, env *TypeEnv) error {
	minArity, isVariadic := ast.FnArity(fnType)
	if isVariadic {
		if len(argTypes) < minArity {
			return typeErr(callTok, "%s: expected at least %d arguments, got %d", fnName, minArity, len(argTypes))
		}
	} else {
		if len(argTypes) != minArity {
			return typeErr(callTok, "%s: expected %d arguments, got %d", fnName, minArity, len(argTypes))
		}
	}

	var varElem ast.TypeAsserter
	if isVariadic {
		varElem = fnType.Args[minArity].(*ast.VariadicType).ElementType
	}
	for i, argType := range argTypes {
		expected := varElem
		if i < minArity {
			expected = fnType.Args[i]
		}
		if !isAssignableInEnv(argType, expected, false, env) {
			return typeErr(argToken(argNodes, i, callTok), "%s: argument %d: expected %s, got %s",
				fnName, i+1, ast.TypeName(expected), ast.TypeName(argType))
		}
	}
	return nil
}

func checkStructAccess(callTok *tokens.Token, structOwnerType ast.TypeAsserter, st *ast.StructType, argNodes []ast.Node, argTypes []ast.TypeAsserter) (ast.TypeAsserter, error) {
	if len(argNodes) != 1 && len(argNodes) != 2 {
		return nil, typeErr(callTok, "A struct takes 1 or 2 arguments.")
	}
	if !ast.IsAssignableTo(argTypes[0], ast.AKeywordType, false) {
		return nil, typeErr(nodeToken(argNodes[0], callTok), "struct field key must be a Keyword, got %s", ast.TypeName(argTypes[0]))
	}
	if st.Entries != nil {
		if kw, ok := argNodes[0].(*ast.Keyword); ok {
			field, exists := st.Entries[kw.String()]
			if !exists {
				return nil, typeErr(kw.GetToken(), "field %s does not exist on %s", kw.String(), ast.TypeName(structOwnerType))
			}
			if len(argNodes) == 1 {
				return field.Type, nil
			}
			if !ast.IsAssignableTo(argTypes[1], field.Type, false) {
				return nil, typeErr(nodeToken(argNodes[1], callTok), "field %s: expected %s, got %s",
					kw.String(), ast.TypeName(field.Type), ast.TypeName(argTypes[1]))
			}
			return structOwnerType, nil
		}
	}
	if len(argNodes) == 1 {
		return ast.ExpType, nil
	}
	return structOwnerType, nil
}
