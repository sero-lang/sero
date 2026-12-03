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

// Check is the Phase 2 entry point: it statically validates node in env without
// executing runtime side effects and returns its inferred TypeAsserter.
// Special forms are dispatched by head symbol (keep in sync with
// evaluator.evalRuntime and evaluator.macroExpandRec); all other lists delegate to checkCall.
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
		case ".":
			return c.checkDot(form, first, rest, env)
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
	case *ast.Unquote:
		return nil, typeErr(n.GetToken(), "unquote '~' can only be used inside quasiquote")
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
	env.MergeModuleProtocols(mod)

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
		var clonedProtos map[*ast.Protocol]*ast.Protocol
		if st := env.rootState(); st != nil {
			clonedProtos = st.clonedProtos
		}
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
	// concrete FnType / NominalType / VecType on values across REPL lines.
	if valType != nil && !ast.ContainsTypeVar(valType) {
		switch valType.(type) {
		case *ast.FnType, *ast.NominalType, *ast.VecType:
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
	switch template.(type) {
	case *ast.Vector:
		return ast.AVecType, nil
	case *ast.Struct:
		return ast.AAnyStructType, nil
	default:
		return ast.AListType, nil
	}
}

func (c *Checker) checkUnquotes(node ast.Node, env *TypeEnv) error {
	switch n := node.(type) {
	case *ast.Unquote:
		_, err := c.Check(n.Value, env)
		return err
	case *ast.List:
		return c.checkSeqUnquotes(n.Value, env)
	case *ast.Vector:
		return c.checkSeqUnquotes(n.Value, env)
	case *ast.Struct:
		for _, kv := range n.Entries {
			if err := c.checkUnquotes(kv.Value, env); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *Checker) checkSeqUnquotes(elems []ast.Node, env *TypeEnv) error {
	unquote := false
	for _, elem := range elems {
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
	case *ast.Symbol:
		return ast.ASymbolType
	case *ast.Keyword:
		return ast.AKeywordType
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
