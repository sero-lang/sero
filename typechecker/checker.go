package typechecker

import (
	"fmt"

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

	if _, isQuote := first.(*ast.Quote); isQuote {
		if len(rest.Value) == 0 {
			return ast.ANilType, nil
		}
		return quotedNodeType(ast.Car(rest)), nil
	}

	if sym, isSym := first.(*ast.Symbol); isSym {
		switch sym.TokenLiteral() {
		case "struct":
			return c.checkStruct(first, rest, env)
		case "type":
			return c.checkType(first, rest, env)
		case "alias":
			return c.checkAlias(first, rest, env)
		case "unwrap":
			return c.checkUnwrap(first, rest, env)
		case "anno":
			return c.checkAnno(first, rest, env)
		case "fn":
			return c.checkFn(form, first, rest, nil, nil, env)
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
		case "quote":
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
			argType, err := c.Check(ast.Car(rest), env)
			if err != nil {
				return nil, err
			}
			if !isAssignableInEnv(argType, ast.ExpType, env) {
				return nil, typeErr(nodeToken(ast.Car(rest), first.GetToken()), "eval: expected Expr, got %s", ast.TypeName(argType))
			}
			return ast.AAnyType, nil
		}
	}
	return c.checkCall(form, first, rest, env)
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
		case BindAlias:
			if b.Type != nil {
				return b.Type, nil
			}
			return nil, typeErr(n.GetToken(), "'%s' cannot be used as a value", n.Value)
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

func (c *Checker) checkStruct(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	def, err := BuildStructDef(first, rest, env)
	if err != nil {
		return nil, err
	}
	if err := bindNominalToEnv(def, env); err != nil {
		return nil, typeErr(def.Name.GetToken(), "%v", err)
	}
	if def.ZeroType != nil {
		return def.ZeroType, nil
	}
	return ast.ANilType, nil
}

func (c *Checker) checkType(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	def, err := BuildNominalTypeDef(first, rest, env)
	if err != nil {
		return nil, err
	}
	if err := bindNominalToEnv(def, env); err != nil {
		return nil, typeErr(def.Name.GetToken(), "%v", err)
	}
	if def.ZeroType != nil {
		return def.ZeroType, nil
	}
	return ast.ANilType, nil
}

func (c *Checker) checkAlias(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	al, err := BuildAliasDef(first, rest, env)
	if err != nil {
		return nil, err
	}
	if err := bindAliasToEnv(al, env); err != nil {
		return nil, typeErr(al.Name.GetToken(), "%v", err)
	}
	if len(al.TypeParams) == 0 {
		return al.Resolved, nil
	}
	return ast.ANilType, nil
}

func (c *Checker) checkUnwrap(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	if len(rest.Value) != 1 {
		return nil, typeErr(first.GetToken(), "unwrap requires 1 argument")
	}
	argType, err := c.Check(rest.Value[0], env)
	if err != nil {
		return nil, err
	}
	nt, ok := argType.(*ast.NominalType)
	if !ok {
		return nil, typeErr(nodeToken(rest.Value[0], first.GetToken()), "unwrap expects a nominal wrapper type, got %s", ast.TypeName(argType))
	}
	if nt.Def.IsStruct {
		return nil, typeErr(nodeToken(rest.Value[0], first.GetToken()), "unwrap cannot be used on struct type %s; access fields with :field instead", ast.TypeName(nt))
	}
	return nt.InstantiatedBody(), nil
}

func (c *Checker) checkAnno(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	nameSym, fnType, err := EvalAnnoFnType(first, rest, env)
	if err != nil {
		return nil, err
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
	bodyType, err := c.checkExprWithExpected(body, fnType.ReturnType, bodyEnv)
	if err != nil {
		env.Unset(name)
		return nil, err
	}
	if !isAssignableInEnv(bodyType, fnType.ReturnType, bodyEnv) {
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
	// Record concrete inferred type on the binding symbol so Phase 3 can preserve
	// concrete FnType / NominalType on values returned from generic functions across REPL lines.
	if valType != nil && !ast.ContainsTypeVar(valType) {
		switch valType.(type) {
		case *ast.FnType, *ast.NominalType:
			sym.SetType(valType)
		}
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

	// Check if callee is a type, generic nominal def, alias, or protocol symbol.
	if sym, ok := first.(*ast.Symbol); ok {
		b, found := env.Get(sym.Value)
		if !found {
			return nil, typeErr(sym.GetToken(), "Undeclared function %s", sym.Value)
		}
		switch b.Kind {
		case BindType:
			return c.checkTypeConstruction(sym.GetToken(), sym.Value, b.Type, rest, env)
		case BindNominalDef:
			return c.checkGenericNominalConstruction(sym, b.Def.(*ast.NominalDef), rest, env)
		case BindAlias:
			al := b.Def.(*ast.TypeAlias)
			if len(al.TypeParams) > 0 {
				return nil, typeErr(sym.GetToken(), "parameterized alias %s cannot be called as a value constructor", sym.Value)
			}
			return c.checkTypeConstruction(sym.GetToken(), sym.Value, al.Resolved, rest, env)
		case BindProtocol:
			return nil, typeErr(sym.GetToken(), "cannot construct protocol %s directly", sym.Value)
		case BindModule:
			return nil, typeErr(sym.GetToken(), "module %s is not callable", sym.Value)
		}
	}

	// Explicit parameterized type constructor application, e.g. `((Box Int) {:value 42})` or `((Ok Int) 1)`.
	if firstList, ok := first.(*ast.List); ok && len(firstList.Value) >= 2 {
		if headSym, isSym := firstList.Value[0].(*ast.Symbol); isSym {
			if b, found := env.Get(headSym.Value); found && (b.Kind == BindNominalDef || b.Kind == BindAlias) {
				targetType, err := EvalTypeExpr(nil, firstList, env)
				if err != nil {
					return nil, err
				}
				return c.checkTypeConstruction(callTok, ast.TypeName(targetType), targetType, rest, env)
			}
		}
	}

	calleeType, err := c.Check(first, env)
	if err != nil {
		return nil, err
	}

	switch ct := calleeType.(type) {
	case *ast.FnType:
		if ct.IsGeneric() {
			argTypes, err := c.checkCallArgsDeferringUnannotatedFns(rest.Value, env)
			if err != nil {
				return nil, err
			}
			return c.checkGenericCall(callTok, callName, ct, rest.Value, argTypes, env)
		}
		argTypes, err := c.checkCallArgsWithExpected(ct, rest.Value, env)
		if err != nil {
			return nil, err
		}
		if err := checkCallArgs(callTok, callName, ct, rest.Value, argTypes, env); err != nil {
			return nil, err
		}
		return ct.ReturnType, nil

	case *ast.ProtocolMethodType:
		argTypes, err := c.checkCallArgsDeferringUnannotatedFns(rest.Value, env)
		if err != nil {
			return nil, err
		}
		return c.checkProtocolCall(callTok, ct.Fn, rest.Value, argTypes, env)

	case *ast.StructType:
		argTypes, err := c.checkCallArgsEager(rest.Value, env)
		if err != nil {
			return nil, err
		}
		return checkStructAccess(callTok, calleeType, ct, rest.Value, argTypes, env)

	case *ast.NominalType:
		if ct.Def.IsStruct {
			if st, ok := ct.InstantiatedBody().(*ast.StructType); ok {
				argTypes, err := c.checkCallArgsEager(rest.Value, env)
				if err != nil {
					return nil, err
				}
				return checkStructAccess(callTok, calleeType, st, rest.Value, argTypes, env)
			}
		}
		return nil, typeErr(callTok, "%s is not callable", callName)

	default:
		return nil, typeErr(callTok, "%s is not callable", callName)
	}
}

func (c *Checker) checkCallArgsEager(argNodes []ast.Node, env *TypeEnv) ([]ast.TypeAsserter, error) {
	argTypes := make([]ast.TypeAsserter, len(argNodes))
	for i, arg := range argNodes {
		at, err := c.Check(arg, env)
		if err != nil {
			return nil, err
		}
		argTypes[i] = at
	}
	return argTypes, nil
}

func (c *Checker) checkCallArgsWithExpected(fnType *ast.FnType, argNodes []ast.Node, env *TypeEnv) ([]ast.TypeAsserter, error) {
	minArity, isVariadic := ast.FnArity(fnType)
	var varElem ast.TypeAsserter
	if isVariadic {
		varElem = fnType.Args[minArity].(*ast.VariadicType).ElementType
	}
	argTypes := make([]ast.TypeAsserter, len(argNodes))
	for i, arg := range argNodes {
		var expected ast.TypeAsserter
		if i < minArity {
			expected = fnType.Args[i]
		} else if isVariadic {
			expected = varElem
		}
		at, err := c.checkExprWithExpected(arg, expected, env)
		if err != nil {
			return nil, err
		}
		argTypes[i] = at
	}
	return argTypes, nil
}

func (c *Checker) checkCallArgsDeferringUnannotatedFns(argNodes []ast.Node, env *TypeEnv) ([]ast.TypeAsserter, error) {
	argTypes := make([]ast.TypeAsserter, len(argNodes))
	for i, arg := range argNodes {
		if fnForm, isFn := isAnonymousFnNode(arg); isFn && hasUnannotatedFnParam(fnForm) {
			argTypes[i] = nil // deferred until Pass 2 / signature resolution
			continue
		}
		at, err := c.Check(arg, env)
		if err != nil {
			return nil, err
		}
		argTypes[i] = at
	}
	return argTypes, nil
}

func (c *Checker) checkTypeConstruction(tok *tokens.Token, name string, targetType ast.TypeAsserter, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	if len(rest.Value) != 1 {
		return nil, typeErr(tok, "%s: type constructor expects 1 argument, got %d", name, len(rest.Value))
	}
	var expectedArg ast.TypeAsserter = targetType
	if nt, ok := targetType.(*ast.NominalType); ok {
		expectedArg = nt.InstantiatedBody()
	}
	argType, err := c.checkExprWithExpected(rest.Value[0], expectedArg, env)
	if err != nil {
		return nil, err
	}

	if nt, ok := targetType.(*ast.NominalType); ok {
		body := nt.InstantiatedBody()
		if nt.Def.IsStruct {
			st, ok := body.(*ast.StructType)
			if !ok {
				return nil, typeErr(tok, "internal error: struct %s has non-struct body", nt.Def.Name.Value)
			}
			actStruct, ok := argType.(*ast.StructType)
			if !ok || actStruct.Entries == nil {
				return nil, typeErr(nodeToken(rest.Value[0], tok), "%s: cannot construct %s from %s (expected %s)",
					name, ast.TypeName(targetType), ast.TypeName(argType), ast.TypeName(st))
			}
			for fieldName, actField := range actStruct.Entries {
				expField, exists := st.Entries[fieldName]
				if !exists {
					return nil, typeErr(nodeToken(rest.Value[0], tok), "%s: unknown field %s on %s", name, fieldName, ast.TypeName(targetType))
				}
				if !isAssignableInEnv(actField.Type, expField.Type, env) {
					return nil, typeErr(nodeToken(rest.Value[0], tok), "%s: field %s: expected %s, got %s",
						name, fieldName, ast.TypeName(expField.Type), ast.TypeName(actField.Type))
				}
			}
			return targetType, nil
		}
		if !isAssignableInEnv(argType, body, env) {
			return nil, typeErr(nodeToken(rest.Value[0], tok), "%s: cannot construct %s from %s (expected %s)",
				name, ast.TypeName(targetType), ast.TypeName(argType), ast.TypeName(body))
		}
		return targetType, nil
	}

	if !isAssignableInEnv(argType, targetType, env) {
		return nil, typeErr(nodeToken(rest.Value[0], tok), "%s: cannot construct %s from %s (expected %s)",
			name, ast.TypeName(targetType), ast.TypeName(argType), ast.TypeName(targetType))
	}
	return targetType, nil
}

func (c *Checker) checkGenericNominalConstruction(sym *ast.Symbol, def *ast.NominalDef, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	if len(rest.Value) != 1 {
		return nil, typeErr(sym.GetToken(), "%s: type constructor expects 1 argument, got %d", sym.Value, len(rest.Value))
	}
	argType, err := c.Check(rest.Value[0], env)
	if err != nil {
		return nil, err
	}

	subst := make(map[string]ast.TypeAsserter, len(def.TypeParams))
	freshVars := make(map[string]bool, len(def.TypeParams))
	freshNames := make([]string, len(def.TypeParams))
	paramSubst := make(map[string]ast.TypeAsserter, len(def.TypeParams))
	for i, tp := range def.TypeParams {
		fn := fmt.Sprintf("$%s#%d", tp, c.freshVarID())
		freshNames[i] = fn
		freshVars[fn] = true
		paramSubst[tp] = &ast.TypeVar{Name: fn}
	}
	instBody := ast.SubstituteType(def.Body, paramSubst)
	emptyVars := make(map[string]bool)

	if def.IsStruct {
		patStruct, ok := instBody.(*ast.StructType)
		if !ok {
			return nil, typeErr(sym.GetToken(), "internal error: struct %s has non-struct body", def.Name.Value)
		}
		actStruct, ok := argType.(*ast.StructType)
		if !ok || actStruct.Entries == nil {
			return nil, typeErr(nodeToken(rest.Value[0], sym.GetToken()), "%s: expected a struct literal, got %s", sym.Value, ast.TypeName(argType))
		}
		rawStruct := def.Body.(*ast.StructType)
		for fieldName, actField := range actStruct.Entries {
			patField, exists := patStruct.Entries[fieldName]
			if !exists {
				return nil, typeErr(nodeToken(rest.Value[0], sym.GetToken()), "%s: unknown field %s", sym.Value, fieldName)
			}
			if err := c.unify(patField.Type, actField.Type, subst, freshVars, emptyVars, env); err != nil {
				return nil, typeErr(nodeToken(rest.Value[0], sym.GetToken()), "%s: field %s: %v", sym.Value, fieldName, err)
			}
		}
		for fieldName, rawField := range rawStruct.Entries {
			if _, provided := actStruct.Entries[fieldName]; !provided {
				if ast.HasErasedTypeVarZeroDependency(rawField.Type) {
					return nil, typeErr(nodeToken(rest.Value[0], sym.GetToken()),
						"%s: omitted field %s depends on a generic type parameter; provide %s or specify explicit type arguments, e.g. ((%s ...) {...})",
						sym.Value, fieldName, fieldName, sym.Value)
				}
			}
		}
	} else {
		if err := c.unify(instBody, argType, subst, freshVars, emptyVars, env); err != nil {
			return nil, typeErr(nodeToken(rest.Value[0], sym.GetToken()), "%s: cannot construct %s from %s: %v",
				sym.Value, def.Name.Value, ast.TypeName(argType), err)
		}
	}

	resolveSubstTransitive(subst)
	inferredArgs := make([]ast.TypeAsserter, len(def.TypeParams))
	for i, fn := range freshNames {
		bound, ok := subst[fn]
		if !ok || containsAnyFreshVar(bound, freshVars) {
			return nil, typeErr(sym.GetToken(),
				"%s: cannot infer type parameter '%s'; specify type arguments explicitly, e.g. ((%s ...) ...)",
				sym.Value, def.TypeParams[i], sym.Value)
		}
		inferredArgs[i] = bound
	}
	return &ast.NominalType{
		Token:    sym.GetToken(),
		Def:      def,
		TypeArgs: inferredArgs,
	}, nil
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
		if !isAssignableInEnv(argType, expected, env) {
			return typeErr(argToken(argNodes, i, callTok), "%s: argument %d: expected %s, got %s",
				fnName, i+1, ast.TypeName(expected), ast.TypeName(argType))
		}
	}
	return nil
}

func checkStructAccess(callTok *tokens.Token, structOwnerType ast.TypeAsserter, st *ast.StructType, argNodes []ast.Node, argTypes []ast.TypeAsserter, env *TypeEnv) (ast.TypeAsserter, error) {
	if len(argNodes) != 1 && len(argNodes) != 2 {
		return nil, typeErr(callTok, "A struct takes 1 or 2 arguments.")
	}
	if !isAssignableInEnv(argTypes[0], ast.AKeywordType, env) {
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
			if !isAssignableInEnv(argTypes[1], field.Type, env) {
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
