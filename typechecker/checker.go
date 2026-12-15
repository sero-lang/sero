package typechecker

import (
	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

// Checker is the static evaluator (Phase 2) for sero.
// It maps expressions to static types without executing runtime side effects.
type Checker struct {
	LoadModule       ModuleLoader
	AllowTrailingDoc bool   // REPL sets true so standalone `;; ...` persists across prompts
	CurrentPackageID string // canonical package path owning the code being checked (e.g. "core", "github.com/org/pkg", or "")
	CurrentModuleKey string // canonical module cache key when checking a module (empty for top-level scripts/REPL)
	nextVarID        int
	checkDepth       int
	ambientFrames    []ambientUnifyFrame
	resolvedDots     *ast.DotResolutionTable
}

// ResolvedDots returns the Phase 2 static dot-selector resolution table recorded
// during Check, or nil if no dot selectors were resolved.
func (c *Checker) ResolvedDots() *ast.DotResolutionTable {
	return c.resolvedDots
}

func (c *Checker) recordDot(dotForm *ast.List, res *ast.DotResolution) {
	if dotForm == nil || res == nil {
		return
	}
	if c.resolvedDots == nil {
		c.resolvedDots = &ast.DotResolutionTable{}
	}
	c.resolvedDots.Set(dotForm, res)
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
func (c *Checker) Check(node ast.Node, env *TypeEnv) (retType ast.TypeAsserter, retErr error) {
	isTop := c.checkDepth == 0
	c.checkDepth++
	defer func() {
		c.checkDepth--
		if retErr == nil && isTop && !c.AllowTrailingDoc {
			if err := checkNoDanglingDoc(env, ""); err != nil {
				retType = nil
				retErr = err
			}
		}
	}()

	if node == nil {
		return ast.ANilType, nil
	}

	form, ok := node.(*ast.List)
	if !ok {
		if err := rejectPendingDoc(env); err != nil {
			return nil, err
		}
		return c.checkAtom(node, env)
	}

	if len(form.Value) == 0 {
		if err := rejectPendingDoc(env); err != nil {
			return nil, err
		}
		return ast.AEmptyListType, nil
	}

	first := ast.Car(form)
	rest := ast.Cdr(form)

	if _, isQuote := first.(*ast.Quote); isQuote {
		if err := rejectPendingDoc(env); err != nil {
			return nil, err
		}
		if len(rest.Value) == 0 {
			return ast.ANilType, nil
		}
		return quotedNodeType(ast.Car(rest)), nil
	}

	if sym, isSym := first.(*ast.Symbol); isSym {
		switch sym.TokenLiteral() {
		case "doc":
			return c.checkDoc(first, rest, env)
		case "struct":
			return c.checkStruct(first, rest, env)
		case "type":
			return c.checkType(first, rest, env)
		case "enum":
			return c.checkEnum(first, rest, env)
		case "alias":
			return c.checkAlias(first, rest, env)
		case "unwrap":
			if err := rejectPendingDoc(env); err != nil {
				return nil, err
			}
			return c.checkUnwrap(first, rest, env)
		case "anno":
			return c.checkAnno(first, rest, env)
		case "fn":
			if err := rejectPendingDoc(env); err != nil {
				return nil, err
			}
			return c.checkFn(form, first, rest, nil, nil, env)
		case "defn":
			return c.checkDefn(first, rest, env)
		case "protocol":
			return c.checkProtocol(first, rest, env)
		case "impl":
			if err := rejectPendingDoc(env); err != nil {
				return nil, err
			}
			return c.checkImpl(first, rest, env)
		case "import":
			if err := rejectPendingDoc(env); err != nil {
				return nil, err
			}
			return c.checkImport(first, rest, env)
		case "do":
			return c.checkDo(rest, env)
		case "let":
			return c.checkLet(first, rest, env)
		case "local":
			if err := rejectPendingDoc(env); err != nil {
				return nil, err
			}
			return c.checkLocal(first, rest, env)
		case ".":
			if err := rejectPendingDoc(env); err != nil {
				return nil, err
			}
			return c.checkDot(form, first, rest, env)
		case "if":
			if err := rejectPendingDoc(env); err != nil {
				return nil, err
			}
			return c.checkIf(first, rest, env)
		case "match":
			if err := rejectPendingDoc(env); err != nil {
				return nil, err
			}
			return c.checkMatch(first, rest, env)
		case "list":
			if err := rejectPendingDoc(env); err != nil {
				return nil, err
			}
			return c.checkList(rest, env)
		case "quote":
			if err := rejectPendingDoc(env); err != nil {
				return nil, err
			}
			if len(rest.Value) == 0 {
				return ast.ANilType, nil
			}
			return quotedNodeType(ast.Car(rest)), nil
		case "`":
			if err := rejectPendingDoc(env); err != nil {
				return nil, err
			}
			if len(rest.Value) == 0 {
				return ast.AListType, nil
			}
			return c.checkSyntaxQuote(ast.Car(rest), env)
		case "defmacro":
			return c.checkDefMacro(first, rest, env)
		}
	}
	if err := rejectPendingDoc(env); err != nil {
		return nil, err
	}
	return c.checkCall(form, first, rest, env)
}

func (c *Checker) checkAtom(node ast.Node, env *TypeEnv) (ast.TypeAsserter, error) {
	switch n := node.(type) {
	case *ast.Number:
		return ast.AIntType, nil
	case *ast.Float:
		return ast.AFloatType, nil
	case *ast.String:
		return ast.AStrType, nil
	case *ast.Boolean:
		return ast.ABoolType, nil
	case *ast.Nil:
		return ast.ANilType, nil
	case *ast.Keyword:
		return ast.AKeywordType, nil
	case *ast.Symbol:
		b, ok, err := resolveNamedBinding(n, env)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, typeErr(n.GetToken(), "Undeclared symbol %s", n.Value)
		}
		switch b.Kind {
		case BindValue, BindProtocol:
			return b.Type, nil
		case BindType:
			if tv, isTV := b.Type.(*ast.TypeVar); isTV {
				return nil, typeErr(n.GetToken(), "Undeclared symbol %s", tv.Name)
			}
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
		if err := rejectStructFieldDocs(n, "struct value literals"); err != nil {
			return nil, err
		}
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
	doc, _, _, err := consumePendingDoc(env, "struct", "")
	if err != nil {
		return nil, err
	}
	def, err := BuildStructDef(first, rest, env)
	if err != nil {
		return nil, err
	}
	def.Doc = doc
	def.PackageID = c.CurrentPackageID
	def.ModuleKey = c.CurrentModuleKey
	env.MarkLocalHost(def)
	if err := bindNominalToEnv(def, env); err != nil {
		return nil, typeErr(def.Name.GetToken(), "%v", err)
	}
	if def.ZeroType != nil {
		return def.ZeroType, nil
	}
	return ast.ANilType, nil
}

func (c *Checker) checkType(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	doc, _, _, err := consumePendingDoc(env, "type", "")
	if err != nil {
		return nil, err
	}
	def, err := BuildNominalTypeDef(first, rest, env)
	if err != nil {
		return nil, err
	}
	def.Doc = doc
	def.PackageID = c.CurrentPackageID
	def.ModuleKey = c.CurrentModuleKey
	env.MarkLocalHost(def)
	if err := bindNominalToEnv(def, env); err != nil {
		return nil, typeErr(def.Name.GetToken(), "%v", err)
	}
	if def.ZeroType != nil {
		return def.ZeroType, nil
	}
	return ast.ANilType, nil
}

func (c *Checker) checkAlias(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	doc, _, _, err := consumePendingDoc(env, "alias", "")
	if err != nil {
		return nil, err
	}
	al, err := BuildAliasDef(first, rest, env)
	if err != nil {
		return nil, err
	}
	al.Doc = doc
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
	if et, isEnum := argType.(*ast.EnumType); isEnum {
		return nil, typeErr(nodeToken(rest.Value[0], first.GetToken()), "unwrap cannot be used on enum %s; use match instead", ast.TypeName(et))
	}
	nt, ok := argType.(*ast.NominalType)
	if !ok {
		return nil, typeErr(nodeToken(rest.Value[0], first.GetToken()), "unwrap expects a nominal struct or type, got %s", ast.TypeName(argType))
	}
	return nt.InstantiatedBody(), nil
}

func (c *Checker) checkAnno(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	if pd := env.PendingDoc(); pd != nil && pd.TargetAnno != "" {
		return nil, typeErr(pd.Token, "doc comment before 'anno %s' must be followed by 'defn %s'", pd.TargetAnno, pd.TargetAnno)
	}
	nameSym, fnType, err := EvalAnnoFnType(first, rest, env)
	if err != nil {
		return nil, err
	}
	if err := env.SetAnno(nameSym.Value, fnType); err != nil {
		return nil, typeErr(nameSym.GetToken(), "%v", err)
	}
	if pd := env.PendingDoc(); pd != nil {
		pd.TargetAnno = nameSym.Value
	}
	return fnType, nil
}

func (c *Checker) checkDefMacro(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	if _, _, _, err := consumePendingDoc(env, "defmacro", ""); err != nil {
		return nil, err
	}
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

	if _, _, _, err := consumePendingDoc(env, "defn", name); err != nil {
		return nil, err
	}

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
	paramPats, _, _, err := ast.ParseParamPatterns(argsNode, fnType)
	if err != nil {
		return nil, typeErr(argsNode.GetToken(), "defn %s: %v", name, err)
	}

	// Bind function before checking body to allow recursive calls.
	if err := env.Set(name, Binding{Kind: BindValue, Type: fnType}); err != nil {
		return nil, typeErr(nameSym.GetToken(), "%v", err)
	}

	parentEnv := env
	if len(fnType.TypeParams) > 0 {
		typeParamEnv := env.Extend()
		for _, tp := range fnType.TypeParams {
			tv := &ast.TypeVar{Token: first.GetToken(), Name: tp}
			typeParamEnv.SetReplace(tp, Binding{Kind: BindType, Type: tv, Def: tv})
		}
		parentEnv = typeParamEnv
	}
	bodyEnv := parentEnv.Extend()
	if err := bindParamPatternsToTypeEnv(bodyEnv, paramPats, fnType, parentEnv); err != nil {
		env.Unset(name)
		return nil, err
	}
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
	if err := checkNoDanglingDoc(bodyEnv, "block"); err != nil {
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

func (c *Checker) checkImport(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	imp, errTok, err := ast.ParseImportForm(rest)
	if err != nil {
		if errTok == nil {
			errTok = first.GetToken()
		}
		return nil, typeErr(errTok, "%v", err)
	}
	if c.LoadModule == nil {
		return nil, typeErr(first.GetToken(), "import is not supported without a module loader")
	}
	mod, err := c.LoadModule(imp.RawPath)
	if err != nil {
		return nil, typeErr(first.GetToken(), "failed to import module %s: %v", imp.RawPath, err)
	}
	env.MergeModuleProtocols(mod)

	if bindName := imp.BindingName(); bindName != "" {
		if existing, exists := env.GetLocal(bindName); exists {
			if existing.Kind == BindModule {
				if existingMod, ok := existing.Def.(*ast.Module); ok && existingMod.SameAs(mod) {
					return ast.ANilType, nil
				}
				return nil, typeErr(nodeToken(imp.AliasNode, imp.PathNode.GetToken()),
					"module binding '%s' already refers to module '%s'; add an explicit alias (e.g. 'import %s <alias>')",
					bindName, existing.Def.String(), imp.RawPath)
			}
			return nil, typeErr(nodeToken(imp.AliasNode, imp.PathNode.GetToken()),
				"cannot bind imported module to '%s': already defined in this scope; add an explicit alias", bindName)
		}
		env.SetReplace(bindName, Binding{Kind: BindModule, Def: mod})
		return ast.ANilType, nil
	}

	st := env.rootState()
	for _, sym := range imp.Selective {
		varName := sym.Value
		exported, ok := mod.Exports[varName]
		if !ok {
			return nil, typeErr(sym.GetToken(), "module %s does not export '%s'", imp.RawPath, varName)
		}
		if p, isProto := exported.(*ast.Protocol); isProto {
			if merged := env.ProtocolByIdentity(p); merged != nil {
				env.SetReplace(varName, Binding{Kind: BindProtocol, Def: merged})
				continue
			}
		}
		if b, ok := bindingFromNodeWithState(exported, st); ok {
			env.SetReplace(varName, b)
		}
	}
	return ast.ANilType, nil
}

func (c *Checker) checkIf(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	return c.checkIfWithExpected(first, rest, nil, env)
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
	case *ast.Float:
		return ast.AFloatType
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
