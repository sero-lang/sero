package typechecker

import (
	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

// Checker is the static evaluator and AST lowerer (Phase 2) for sero.
// It maps expressions to static types without executing runtime side effects
// and lowers dot selectors and immutable module references into *ast.ResolvedRef
// and *ast.PartialExpr nodes via single-pass copy-on-write.
type Checker struct {
	LoadModule       ModuleLoader
	AllowTrailingDoc bool          // REPL sets true so standalone `;; ...` persists across prompts
	CurrentPackageID string        // canonical package path owning the code being checked (e.g. "core", "github.com/org/pkg", or "")
	CurrentModuleKey string        // canonical module cache key when checking a module (empty for top-level scripts/REPL)
	CollectErrors    bool          // when true (LSP mode), record errors into Errors and recover instead of aborting on first TypeError
	Errors           []*TypeError  // populated when CollectErrors == true
	Observer         CheckObserver // optional LSP semantic recorder (nil in CLI/REPL/tests)
	nextVarID        int
	nextScope        int
	checkDepth       int
	ambientFrames    []ambientUnifyFrame
	unifySeen        map[unifyUnionPair]bool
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
// executing runtime side effects and returns the lowered AST node and its inferred TypeAsserter.
// Special forms are dispatched by head symbol (keep in sync with
// evaluator.evalRuntime and evaluator.macroExpandRec); all other lists delegate to checkCall.
func (c *Checker) Check(node ast.Node, env *TypeEnv) (lowered ast.Node, retType ast.TypeAsserter, retErr error) {
	isTop := c.checkDepth == 0
	c.checkDepth++
	defer func() {
		c.checkDepth--
		if retErr == nil && isTop && !c.AllowTrailingDoc {
			if err := checkNoDanglingDoc(env, ""); err != nil {
				if c.CollectErrors {
					c.recordError(err)
					env.ClearPendingDoc()
				} else {
					lowered = nil
					retType = nil
					retErr = err
				}
			}
		}
		if retErr == nil && c.Observer != nil && retType != nil {
			c.observeExpr(node, retType)
		}
	}()

	if node == nil {
		return nil, ast.ANilType, nil
	}

	form, ok := node.(*ast.List)
	if !ok {
		if err := rejectPendingDoc(env); err != nil {
			return nil, nil, err
		}
		return c.checkAtom(node, env)
	}
	if form == nil {
		return nil, ast.AErrorType, nil
	}

	if len(form.Value) == 0 {
		if err := rejectPendingDoc(env); err != nil {
			return nil, nil, err
		}
		return node, ast.AEmptyListType, nil
	}

	first := ast.Car(form)
	rest := ast.Cdr(form)

	if _, isQuote := first.(*ast.Quote); isQuote {
		if err := rejectPendingDoc(env); err != nil {
			return nil, nil, err
		}
		if len(rest.Value) == 0 {
			return node, ast.ANilType, nil
		}
		return node, quotedNodeType(ast.Car(rest)), nil
	}

	if sym, isSym := first.(*ast.Symbol); isSym {
		switch sym.TokenLiteral() {
		case "doc":
			t, err := c.checkDoc(first, rest, env)
			return node, t, err
		case "struct":
			t, err := c.checkStruct(first, rest, env)
			return node, t, err
		case "type":
			t, err := c.checkType(first, rest, env)
			return node, t, err
		case "enum":
			t, err := c.checkEnum(first, rest, env)
			return node, t, err
		case "alias":
			t, err := c.checkAlias(first, rest, env)
			return node, t, err
		case "unwrap":
			if err := rejectPendingDoc(env); err != nil {
				return nil, nil, err
			}
			return c.checkUnwrap(form, first, rest, env)
		case "anno":
			t, err := c.checkAnno(first, rest, env)
			return node, t, err
		case "fn":
			if err := rejectPendingDoc(env); err != nil {
				return nil, nil, err
			}
			return c.checkFn(form, first, rest, nil, nil, env)
		case "defn":
			return c.checkDefn(form, first, rest, env)
		case "protocol":
			return c.checkProtocol(form, first, rest, env)
		case "impl":
			if err := rejectPendingDoc(env); err != nil {
				return nil, nil, err
			}
			return c.checkImpl(form, first, rest, env)
		case "import":
			if err := rejectPendingDoc(env); err != nil {
				return nil, nil, err
			}
			t, err := c.checkImport(first, rest, env)
			return node, t, err
		case "do":
			return c.checkDo(form, first, rest, env)
		case "def":
			return c.checkDef(form, first, rest, env)
		case "let":
			if err := rejectPendingDoc(env); err != nil {
				return nil, nil, err
			}
			return c.checkLet(form, first, rest, env)
		case ".":
			if err := rejectPendingDoc(env); err != nil {
				return nil, nil, err
			}
			return c.checkDot(form, first, rest, env)
		case "if":
			if err := rejectPendingDoc(env); err != nil {
				return nil, nil, err
			}
			return c.checkIf(form, first, rest, env)
		case "match":
			if err := rejectPendingDoc(env); err != nil {
				return nil, nil, err
			}
			return c.checkMatch(form, first, rest, env)
		case "list":
			if err := rejectPendingDoc(env); err != nil {
				return nil, nil, err
			}
			return c.checkList(form, first, rest, env)
		case "quote":
			if err := rejectPendingDoc(env); err != nil {
				return nil, nil, err
			}
			if len(rest.Value) == 0 {
				return node, ast.ANilType, nil
			}
			return node, quotedNodeType(ast.Car(rest)), nil
		case "`":
			if err := rejectPendingDoc(env); err != nil {
				return nil, nil, err
			}
			if len(rest.Value) == 0 {
				return node, ast.AListType, nil
			}
			return c.checkSyntaxQuote(form, first, ast.Car(rest), env)
		case "defmacro":
			return c.checkDefMacro(form, first, rest, env)
		}
	}
	if err := rejectPendingDoc(env); err != nil {
		return nil, nil, err
	}
	return c.checkCall(form, first, rest, env)
}

func (c *Checker) checkAtom(node ast.Node, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	switch n := node.(type) {
	case *ast.Number:
		return node, ast.AIntType, nil
	case *ast.Float:
		return node, ast.AFloatType, nil
	case *ast.String:
		return node, ast.AStrType, nil
	case *ast.Boolean:
		return node, ast.ABoolType, nil
	case *ast.Nil:
		return node, ast.ANilType, nil
	case *ast.Keyword:
		return node, ast.AKeywordType, nil
	case *ast.ResolvedRef:
		if n.Type != nil {
			return node, n.Type, nil
		}
		return node, ast.ExpType, nil
	case *ast.PartialExpr:
		if n.Type != nil {
			return node, n.Type, nil
		}
		return node, ast.ExpType, nil
	case *ast.Symbol:
		if b, mod, memberName, exported, isMod, err := resolveModuleMemberDetail(n, env); isMod {
			if err != nil {
				if c.Observer != nil && mod != nil {
					c.observeRef(RefEvent{
						Kind:         RefModuleMember,
						Token:        n.GetToken(),
						Name:         n.Value,
						TargetModKey: mod.ModuleKey,
						TargetName:   memberName,
						TargetNode:   mod,
					})
				}
				return nil, nil, err
			}
			c.observeSymbolRef(n, b, mod, memberName, env)
			switch b.Kind {
			case BindValue:
				if exported != nil {
					ref := buildModuleMemberResolvedRef(n.GetToken(), mod, memberName, exported, b.Type)
					return ref, b.Type, nil
				}
				return node, b.Type, nil
			case BindProtocol:
				return node, b.Type, nil
			case BindType:
				if tv, isTV := b.Type.(*ast.TypeVar); isTV {
					return nil, nil, typeErr(n.GetToken(), "Undeclared symbol %s", tv.Name)
				}
				return node, b.Type, nil
			case BindAlias:
				if b.Type != nil {
					return node, b.Type, nil
				}
				return nil, nil, typeErr(n.GetToken(), "'%s' cannot be used as a value", n.Value)
			default:
				return nil, nil, typeErr(n.GetToken(), "'%s' cannot be used as a value", n.Value)
			}
		}
		b, ok := env.Get(n.Value)
		if !ok {
			return nil, nil, typeErr(n.GetToken(), "Undeclared symbol %s", n.Value)
		}
		c.observeSymbolRef(n, b, nil, "", env)
		switch b.Kind {
		case BindValue, BindProtocol:
			return node, b.Type, nil
		case BindType:
			if tv, isTV := b.Type.(*ast.TypeVar); isTV {
				return nil, nil, typeErr(n.GetToken(), "Undeclared symbol %s", tv.Name)
			}
			return node, b.Type, nil
		case BindAlias:
			if b.Type != nil {
				return node, b.Type, nil
			}
			return nil, nil, typeErr(n.GetToken(), "'%s' cannot be used as a value", n.Value)
		default:
			return nil, nil, typeErr(n.GetToken(), "'%s' cannot be used as a value", n.Value)
		}
	case *ast.Unquote:
		return nil, nil, typeErr(n.GetToken(), "unquote '~' can only be used inside quasiquote")
	case *ast.Vector:
		if n == nil {
			return nil, ast.AErrorType, nil
		}
		elemTypes := make([]ast.TypeAsserter, len(n.Value))
		loweredElems := make([]ast.Node, len(n.Value))
		changed := false
		for i, elem := range n.Value {
			le, et, err := c.Check(elem, env)
			if err != nil {
				return nil, nil, err
			}
			loweredElems[i] = le
			if le != elem {
				changed = true
			}
			elemTypes[i] = et
		}
		outNode := ast.Node(n)
		if changed {
			outNode = &ast.Vector{Token: n.Token, Value: loweredElems, Type: n.Type}
		}
		return outNode, &ast.VecLiteralType{Token: n.GetToken(), ElementType: elemTypes}, nil
	case *ast.Struct:
		if n == nil {
			return nil, ast.AErrorType, nil
		}
		if err := rejectStructFieldDocs(n, "struct value literals"); err != nil {
			return nil, nil, err
		}
		entries := make(map[string]*ast.FieldType, len(n.Entries))
		var loweredEntries map[string]*ast.StructField
		for _, k := range sortedStructKeys(n) {
			kv := n.Entries[k]
			lv, vt, err := c.Check(kv.Value, env)
			if err != nil {
				return nil, nil, err
			}
			if lv != kv.Value {
				if loweredEntries == nil {
					loweredEntries = make(map[string]*ast.StructField, len(n.Entries))
					for okKey, okVal := range n.Entries {
						loweredEntries[okKey] = okVal
					}
				}
				cp := *kv
				cp.Value = lv
				loweredEntries[k] = &cp
			}
			entries[k] = &ast.FieldType{Field: kv.Key, Type: vt}
		}
		outNode := ast.Node(n)
		if loweredEntries != nil {
			outNode = &ast.Struct{Token: n.Token, Entries: loweredEntries, Type: n.Type}
		}
		return outNode, &ast.StructType{Token: n.GetToken(), Entries: entries}, nil
	default:
		if ta, ok := node.(ast.TypeAsserter); ok {
			return node, ta, nil
		}
		if t := node.GetType(); t != nil {
			return node, t, nil
		}
		return node, ast.ExpType, nil
	}
}

func (c *Checker) checkDo(form *ast.List, first ast.Node, rest *ast.List, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	var last ast.TypeAsserter = ast.ANilType
	loweredExprs := make([]ast.Node, len(rest.Value))
	for i, exp := range rest.Value {
		le, t, err := c.Check(exp, env)
		if err != nil {
			if c.CollectErrors {
				c.recordError(err)
				env.ClearPendingDoc()
				loweredExprs[i] = exp
				last = ast.AErrorType
				continue
			}
			return nil, nil, err
		}
		loweredExprs[i] = le
		last = t
	}
	return rebuildListWithHead(form, first, loweredExprs), last, nil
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
	if c.Observer != nil {
		var retType ast.TypeAsserter = def.ZeroType
		if retType == nil {
			retType = def.Body
		}
		c.observeDef(DefEvent{
			Kind:      DefStruct,
			Name:      def.Name.Value,
			Token:     def.Name.GetToken(),
			FormToken: first.GetToken(),
			EndToken:  formLastToken(rest),
			Type:      retType,
			Doc:       doc,
			OwnerKey:  c.CurrentModuleKey,
			ScopeID:   env.ScopeID(),
			DefNode:   def,
		})
		bodyEnv := env.Extend()
		if len(rest.Value) >= 2 {
			if vec, ok := rest.Value[1].(*ast.Vector); ok {
				for _, tpNode := range vec.Value {
					if tpSym, ok := tpNode.(*ast.Symbol); ok {
						tv := &ast.TypeVar{Token: tpSym.GetToken(), Name: tpSym.Value}
						bodyEnv.SetReplace(tpSym.Value, Binding{Kind: BindType, Type: tv, Def: tv, DefTok: tpSym.GetToken()})
						c.observeDef(DefEvent{
							Kind:      DefTypeParam,
							Name:      tpSym.Value,
							Token:     tpSym.GetToken(),
							OwnerKey:  c.CurrentModuleKey,
							OwnerName: def.Name.Value,
							ScopeID:   env.ScopeID(),
						})
					}
				}
			}
			bodyNode := rest.Value[len(rest.Value)-1]
			if sNode, ok := bodyNode.(*ast.Struct); ok {
				st, _ := def.Body.(*ast.StructType)
				for _, k := range sortedStructKeys(sNode) {
					sf := sNode.Entries[k]
					var ftType ast.TypeAsserter
					var ftDoc string
					if st != nil {
						if ft, ok := st.Entries[k]; ok {
							ftType = ft.Type
							ftDoc = ft.Doc
						}
					}
					c.observeDef(DefEvent{
						Kind:      DefStructField,
						Name:      k,
						Token:     sf.Key.GetToken(),
						FormToken: sf.Key.GetToken(),
						EndToken:  formLastToken(sf.Value),
						Type:      ftType,
						Doc:       ftDoc,
						OwnerKey:  c.CurrentModuleKey,
						OwnerName: def.Name.Value,
						ScopeID:   env.ScopeID(),
						DefNode:   def,
					})
					c.observeTypeExpr(sf.Value, bodyEnv)
				}
			}
		}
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
	if c.Observer != nil {
		var retType ast.TypeAsserter = def.ZeroType
		if retType == nil {
			retType = def.Body
		}
		c.observeDef(DefEvent{
			Kind:      DefType,
			Name:      def.Name.Value,
			Token:     def.Name.GetToken(),
			FormToken: first.GetToken(),
			EndToken:  formLastToken(rest),
			Type:      retType,
			Doc:       doc,
			OwnerKey:  c.CurrentModuleKey,
			ScopeID:   env.ScopeID(),
			DefNode:   def,
		})
		bodyEnv := env.Extend()
		if len(rest.Value) >= 2 {
			if vec, ok := rest.Value[1].(*ast.Vector); ok {
				for _, tpNode := range vec.Value {
					if tpSym, ok := tpNode.(*ast.Symbol); ok {
						tv := &ast.TypeVar{Token: tpSym.GetToken(), Name: tpSym.Value}
						bodyEnv.SetReplace(tpSym.Value, Binding{Kind: BindType, Type: tv, Def: tv, DefTok: tpSym.GetToken()})
						c.observeDef(DefEvent{
							Kind:      DefTypeParam,
							Name:      tpSym.Value,
							Token:     tpSym.GetToken(),
							OwnerKey:  c.CurrentModuleKey,
							OwnerName: def.Name.Value,
							ScopeID:   env.ScopeID(),
						})
					}
				}
			}
			c.observeTypeExpr(rest.Value[len(rest.Value)-1], bodyEnv)
		}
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
	al.ModuleKey = c.CurrentModuleKey
	if err := bindAliasToEnv(al, env); err != nil {
		return nil, typeErr(al.Name.GetToken(), "%v", err)
	}
	if c.Observer != nil {
		c.observeDef(DefEvent{
			Kind:      DefAlias,
			Name:      al.Name.Value,
			Token:     al.Name.GetToken(),
			FormToken: first.GetToken(),
			EndToken:  formLastToken(rest),
			Type:      al.Resolved,
			Doc:       doc,
			OwnerKey:  c.CurrentModuleKey,
			ScopeID:   env.ScopeID(),
			DefNode:   al,
		})
		bodyEnv := env.Extend()
		if len(rest.Value) >= 2 {
			if vec, ok := rest.Value[1].(*ast.Vector); ok {
				for _, tpNode := range vec.Value {
					if tpSym, ok := tpNode.(*ast.Symbol); ok {
						tv := &ast.TypeVar{Token: tpSym.GetToken(), Name: tpSym.Value}
						bodyEnv.SetReplace(tpSym.Value, Binding{Kind: BindType, Type: tv, Def: tv, DefTok: tpSym.GetToken()})
						c.observeDef(DefEvent{
							Kind:      DefTypeParam,
							Name:      tpSym.Value,
							Token:     tpSym.GetToken(),
							OwnerKey:  c.CurrentModuleKey,
							OwnerName: al.Name.Value,
							ScopeID:   env.ScopeID(),
						})
					}
				}
			}
			c.observeTypeExpr(rest.Value[len(rest.Value)-1], bodyEnv)
		}
	}
	if len(al.TypeParams) == 0 {
		return al.Resolved, nil
	}
	return ast.ANilType, nil
}

func (c *Checker) checkUnwrap(form *ast.List, first ast.Node, rest *ast.List, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	if len(rest.Value) != 1 {
		return nil, nil, typeErr(first.GetToken(), "unwrap requires 1 argument")
	}
	loweredArg, argType, err := c.Check(rest.Value[0], env)
	if err != nil {
		return nil, nil, err
	}
	if et, isEnum := argType.(*ast.EnumType); isEnum {
		return nil, nil, typeErr(nodeToken(rest.Value[0], first.GetToken()), "unwrap cannot be used on enum %s; use match instead", ast.TypeName(et))
	}
	nt, ok := argType.(*ast.NominalType)
	if !ok {
		return nil, nil, typeErr(nodeToken(rest.Value[0], first.GetToken()), "unwrap expects a nominal struct or type, got %s", ast.TypeName(argType))
	}
	return rebuildListWithHead(form, first, []ast.Node{loweredArg}), nt.InstantiatedBody(), nil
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
	var doc string
	if pd := env.PendingDoc(); pd != nil {
		pd.TargetAnno = nameSym.Value
		doc = pd.Text
	}
	if c.Observer != nil {
		c.observeDef(DefEvent{
			Kind:      DefAnno,
			Name:      nameSym.Value,
			Token:     nameSym.GetToken(),
			FormToken: first.GetToken(),
			EndToken:  formLastToken(rest),
			Type:      fnType,
			Doc:       doc,
			OwnerKey:  c.CurrentModuleKey,
			ScopeID:   env.ScopeID(),
		})
		for i := 1; i < len(rest.Value); i++ {
			c.observeTypeExpr(rest.Value[i], env)
		}
	}
	return fnType, nil
}

// CheckMacroBody statically type-checks and lowers a defmacro body with implicit
// macro parameter types (`Expr` per normal parameter, `(List Expr)` for trailing
// variadic `..rest` and implicit `&form`, `(Option Str)` for implicit `&doc`),
// requiring a return type assignable to either `Expr` or `(Result Expr (Vec MacroError))`.
func (c *Checker) CheckMacroBody(tok *tokens.Token, name string, argsNode ast.Node, body *ast.List, env *TypeEnv) (*ast.List, error) {
	normArgs, hasSpread, err := ast.ParseDefnParams(argsNode, nil)
	if err != nil {
		return nil, typeErr(nodeToken(argsNode, tok), "defmacro %s: %v", name, err)
	}
	listExprType := &ast.ListType{Token: tok, ElementType: ast.ExpType}
	bodyEnv := env.Extend()
	bodyEnv.SetScopeID(c.nextScopeID())
	hasFormParam := false
	hasDocParam := false
	paramVec, _ := argsNode.(*ast.Vector)
	for i, paramName := range normArgs {
		if paramName == "&form" {
			hasFormParam = true
		}
		if paramName == "&doc" {
			hasDocParam = true
		}
		var pType ast.TypeAsserter = ast.ExpType
		if hasSpread && i == len(normArgs)-1 {
			pType = listExprType
		}
		var pTok *tokens.Token
		if paramVec != nil {
			for _, el := range paramVec.Value {
				if sym, ok := el.(*ast.Symbol); ok && sym.Value == paramName {
					pTok = sym.GetToken()
					break
				}
			}
		}
		bodyEnv.SetReplace(paramName, Binding{Kind: BindValue, Type: pType, DefTok: pTok, ScopeID: bodyEnv.ScopeID()})
		if c.Observer != nil && pTok != nil {
			c.observeDef(DefEvent{
				Kind:    DefParam,
				Name:    paramName,
				Token:   pTok,
				Type:    pType,
				ScopeID: bodyEnv.ScopeID(),
			})
		}
	}
	if !hasFormParam {
		bodyEnv.SetReplace("&form", Binding{Kind: BindValue, Type: listExprType, ScopeID: bodyEnv.ScopeID()})
	}
	if !hasDocParam {
		bodyEnv.SetReplace("&doc", Binding{Kind: BindValue, Type: ast.OptionOf(ast.AStrType), ScopeID: bodyEnv.ScopeID()})
	}

	loweredBody, bodyType, err := c.checkExprWithExpected(body, nil, bodyEnv)
	c.observeScope(tok, formLastToken(body), bodyEnv.ScopeID(), bodyEnv)
	if err != nil {
		if c.CollectErrors {
			c.recordError(err)
			return body, nil
		}
		return nil, err
	}
	if err := checkNoDanglingDoc(bodyEnv, "block"); err != nil {
		return nil, err
	}
	macroResultType := ast.ResultOf(ast.ExpType, &ast.VecType{
		Token:       &tokens.Token{Type: "builtin", Literal: "Vec"},
		ElementType: ast.MacroErrorType(),
	})
	if !isAssignableInEnv(bodyType, ast.ExpType, bodyEnv) &&
		!isAssignableInEnv(bodyType, macroResultType, bodyEnv) {
		retTok := tok
		if len(body.Value) > 1 {
			retTok = nodeToken(body.Value[len(body.Value)-1], tok)
		}
		return nil, typeErr(retTok, "defmacro %s: return type mismatch: expected Expr or (Result Expr (Vec MacroError)), got %s",
			name, ast.TypeName(bodyType))
	}
	if l, ok := loweredBody.(*ast.List); ok {
		return l, nil
	}
	return body, nil
}

func (c *Checker) checkDefMacro(form *ast.List, first ast.Node, rest *ast.List, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	doc, _, _, err := consumePendingDoc(env, "defmacro", "")
	if err != nil {
		return nil, nil, err
	}
	if len(rest.Value) >= 1 {
		if _, ok := rest.Value[0].(*ast.Symbol); !ok {
			return nil, nil, typeErr(nodeToken(rest.Value[0], first.GetToken()), "Expected a symbol for defmacro name, got %T", rest.Value[0])
		}
	}
	if len(rest.Value) < 3 {
		return nil, nil, typeErr(first.GetToken(), "defmacro requires a name, parameter vector, and body")
	}
	nameSym := rest.Value[0].(*ast.Symbol)
	argsNode := rest.Value[1]
	bodyExprs := ast.Cdr(ast.Cdr(rest))
	body := ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, bodyExprs)
	if c.Observer != nil {
		c.observeDef(DefEvent{
			Kind:      DefMacro,
			Name:      nameSym.Value,
			Token:     nameSym.GetToken(),
			FormToken: first.GetToken(),
			EndToken:  formLastToken(rest),
			Doc:       doc,
			OwnerKey:  c.CurrentModuleKey,
			ScopeID:   env.ScopeID(),
		})
	}

	loweredBody, err := c.CheckMacroBody(first.GetToken(), nameSym.Value, argsNode, body, env)
	if err != nil {
		if c.CollectErrors {
			c.recordError(err)
			return form, ast.ANilType, nil
		}
		return nil, nil, err
	}
	loweredBodyExprs := unwrapDoBody(loweredBody, bodyExprs)
	tail := make([]ast.Node, 2+len(loweredBodyExprs))
	tail[0] = nameSym
	tail[1] = argsNode
	copy(tail[2:], loweredBodyExprs)
	return rebuildListWithHead(form, first, tail), ast.ANilType, nil
}

func (c *Checker) checkDefn(form *ast.List, first ast.Node, rest *ast.List, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	if len(rest.Value) >= 1 {
		if _, ok := rest.Value[0].(*ast.Symbol); !ok {
			return nil, nil, typeErr(nodeToken(rest.Value[0], first.GetToken()), "Expected a symbol for defn name, got %T", rest.Value[0])
		}
	}
	if len(rest.Value) < 3 {
		return nil, nil, typeErr(first.GetToken(), "defn requires a name, parameter vector, and body")
	}
	nameSym := rest.Value[0].(*ast.Symbol)
	name := nameSym.Value

	doc, _, _, err := consumePendingDoc(env, "defn", name)
	if err != nil {
		return nil, nil, err
	}

	annoType, ok := env.PopAnno(name)
	if !ok {
		return nil, nil, typeErr(nameSym.GetToken(), "Undeclared function %s, define its type first using 'anno'", name)
	}
	fnType, ok := annoType.(*ast.FnType)
	if !ok {
		return nil, nil, typeErr(nameSym.GetToken(), "Expected a function type asserter for %s, got %T", name, annoType)
	}
	if _, exists := env.GetLocal(name); exists {
		return nil, nil, typeErr(nameSym.GetToken(), "redefinition of '%s' (plain defn is single-definition; use protocol/impl for polymorphism)", name)
	}

	argsNode := rest.Value[1]
	paramPats, _, _, err := ast.ParseParamPatterns(argsNode, fnType)
	if err != nil {
		return nil, nil, typeErr(argsNode.GetToken(), "defn %s: %v", name, err)
	}

	// Bind function before checking body to allow recursive calls.
	fnModKey := ""
	if env.ScopeID() == 0 {
		fnModKey = c.CurrentModuleKey
	}
	if err := env.Set(name, Binding{
		Kind:    BindValue,
		Type:    fnType,
		DefTok:  nameSym.GetToken(),
		ScopeID: env.ScopeID(),
		Doc:     doc,
		ModKey:  fnModKey,
	}); err != nil {
		return nil, nil, typeErr(nameSym.GetToken(), "%v", err)
	}
	if c.Observer != nil {
		c.observeDef(DefEvent{
			Kind:      DefFunc,
			Name:      name,
			Token:     nameSym.GetToken(),
			FormToken: first.GetToken(),
			EndToken:  formLastToken(rest),
			Type:      fnType,
			Doc:       doc,
			OwnerKey:  fnModKey,
			ScopeID:   env.ScopeID(),
		})
	}

	parentEnv := env
	if len(fnType.TypeParams) > 0 {
		typeParamEnv := env.Extend()
		typeParamEnv.SetScopeID(env.ScopeID())
		for _, tp := range fnType.TypeParams {
			tv := &ast.TypeVar{Token: first.GetToken(), Name: tp}
			typeParamEnv.SetReplace(tp, Binding{Kind: BindType, Type: tv, Def: tv})
		}
		parentEnv = typeParamEnv
	}
	bodyEnv := parentEnv.Extend()
	bodyEnv.SetScopeID(c.nextScopeID())
	if err := c.bindParamPatternsObserved(bodyEnv, paramPats, fnType, parentEnv, false); err != nil {
		if c.CollectErrors {
			c.recordError(err)
			return form, fnType, nil
		}
		env.Unset(name)
		return nil, nil, err
	}
	var dictCount int
	if len(fnType.Constraints) > 0 {
		bodyEnv.AddConstraints(fnType.Constraints...)
		dictCount = bindDictConstraintsInEnv(bodyEnv, fnType.Constraints)
	}

	bodyExprs := ast.Cdr(ast.Cdr(rest))
	body := ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, bodyExprs)
	loweredBody, bodyType, err := c.checkExprWithExpected(body, fnType.ReturnType, bodyEnv)
	c.observeScope(first.GetToken(), formLastToken(rest), bodyEnv.ScopeID(), bodyEnv)
	if err != nil {
		if c.CollectErrors {
			c.recordError(err)
			return form, fnType, nil
		}
		env.Unset(name)
		return nil, nil, err
	}
	if err := checkNoDanglingDoc(bodyEnv, "block"); err != nil {
		if c.CollectErrors {
			c.recordError(err)
			return form, fnType, nil
		}
		env.Unset(name)
		return nil, nil, err
	}
	if !isAssignableInEnv(bodyType, fnType.ReturnType, bodyEnv) {
		retTok := first.GetToken()
		if len(bodyExprs.Value) > 0 {
			retTok = nodeToken(bodyExprs.Value[len(bodyExprs.Value)-1], retTok)
		}
		err := typeErr(retTok, "defn %s: return type mismatch: expected %s, got %s",
			name, ast.TypeName(fnType.ReturnType), ast.TypeName(bodyType))
		if c.CollectErrors {
			c.recordError(err)
			return form, fnType, nil
		}
		env.Unset(name)
		return nil, nil, err
	}
	loweredExprs := unwrapDoBody(loweredBody, bodyExprs)
	tail := make([]ast.Node, 2+len(loweredExprs))
	tail[0] = nameSym
	tail[1] = prependDictParams(argsNode, dictCount)
	copy(tail[2:], loweredExprs)
	return rebuildListWithHead(form, first, tail), fnType, nil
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
	if c.Observer != nil {
		c.observeRef(RefEvent{
			Kind:         RefImportPath,
			Token:        imp.PathNode.GetToken(),
			Name:         imp.RawPath,
			TargetModKey: mod.ModuleKey,
			TargetNode:   mod,
		})
	}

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
		aliasTok := imp.PathNode.GetToken()
		if imp.AliasNode != nil {
			aliasTok = imp.AliasNode.GetToken()
		}
		env.SetReplace(bindName, Binding{Kind: BindModule, Def: mod, DefTok: aliasTok, ModKey: mod.ModuleKey, ScopeID: env.ScopeID()})
		if c.Observer != nil {
			c.observeDef(DefEvent{
				Kind:      DefImportAlias,
				Name:      bindName,
				Token:     aliasTok,
				FormToken: first.GetToken(),
				OwnerKey:  mod.ModuleKey,
				ScopeID:   env.ScopeID(),
				DefNode:   mod,
			})
		}
		return ast.ANilType, nil
	}

	st := env.rootState()
	for _, sym := range imp.Selective {
		varName := sym.Value
		exported, ok := mod.Exports[varName]
		if !ok {
			if c.CollectErrors {
				c.recordError(typeErr(sym.GetToken(), "module %s does not export '%s'", imp.RawPath, varName))
				continue
			}
			return nil, typeErr(sym.GetToken(), "module %s does not export '%s'", imp.RawPath, varName)
		}
		if p, isProto := exported.(*ast.Protocol); isProto {
			if merged := env.ProtocolByIdentity(p); merged != nil {
				b := Binding{Kind: BindProtocol, Def: merged, Type: merged, ModKey: p.ModuleKey, Doc: p.Doc}
				env.SetReplace(varName, b)
				if c.Observer != nil {
					defTok, modKey, owner, doc, isBuiltin := targetMetadata(varName, b)
					if modKey == "" {
						modKey = mod.ModuleKey
					}
					c.observeRef(RefEvent{
						Kind:         RefImportSelective,
						Token:        sym.GetToken(),
						Name:         varName,
						Type:         b.Type,
						TargetToken:  defTok,
						TargetModKey: modKey,
						TargetOwner:  owner,
						TargetName:   varName,
						TargetDoc:    doc,
						TargetNode:   merged,
						IsBuiltin:    isBuiltin,
					})
				}
				continue
			}
		}
		if b, ok := bindingFromNodeWithState(exported, st); ok {
			if b.ModKey == "" {
				b.ModKey = mod.ModuleKey
			}
			if b.Doc == "" {
				b.Doc = mod.Docs[varName]
			}
			env.SetReplace(varName, b)
			if c.Observer != nil {
				defTok, modKey, owner, doc, isBuiltin := targetMetadata(varName, b)
				if modKey == "" {
					modKey = mod.ModuleKey
				}
				c.observeRef(RefEvent{
					Kind:         RefImportSelective,
					Token:        sym.GetToken(),
					Name:         varName,
					Type:         b.Type,
					TargetToken:  defTok,
					TargetModKey: modKey,
					TargetOwner:  owner,
					TargetName:   varName,
					TargetDoc:    doc,
					TargetNode:   exported,
					IsBuiltin:    isBuiltin,
				})
			}
		} else if macro, isMacro := exported.(*ast.Macro); isMacro && c.Observer != nil {
			var defTok *tokens.Token
			if macro.Name != nil {
				defTok = macro.Name.GetToken()
			}
			c.observeRef(RefEvent{
				Kind:         RefImportSelective,
				Token:        sym.GetToken(),
				Name:         varName,
				TargetToken:  defTok,
				TargetModKey: mod.ModuleKey,
				TargetName:   varName,
				TargetDoc:    macro.Doc,
				TargetNode:   macro,
			})
		}
	}
	return ast.ANilType, nil
}

func (c *Checker) checkIf(form *ast.List, first ast.Node, rest *ast.List, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	return c.checkIfWithExpected(form, first, rest, nil, env)
}

func (c *Checker) checkList(form *ast.List, first ast.Node, rest *ast.List, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	if len(rest.Value) == 0 {
		return form, ast.AEmptyListType, nil
	}
	elemTypes := make([]ast.TypeAsserter, len(rest.Value))
	loweredElems := make([]ast.Node, len(rest.Value))
	for i, elem := range rest.Value {
		le, et, err := c.Check(elem, env)
		if err != nil {
			return nil, nil, err
		}
		loweredElems[i] = le
		elemTypes[i] = et
	}
	return rebuildListWithHead(form, first, loweredElems), &ast.ListType{
		Token:       &tokens.Token{Literal: "List"},
		ElementType: ast.CombineTypes(elemTypes...),
	}, nil
}

func (c *Checker) checkSyntaxQuote(form *ast.List, first ast.Node, template ast.Node, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	loweredTemplate, err := c.checkUnquotes(template, env)
	if err != nil {
		return nil, nil, err
	}
	outForm := rebuildListWithHead(form, first, []ast.Node{loweredTemplate})
	switch template.(type) {
	case *ast.Vector:
		return outForm, ast.AVecType, nil
	case *ast.Struct:
		return outForm, ast.AAnyStructType, nil
	default:
		return outForm, ast.AListType, nil
	}
}

func (c *Checker) checkUnquotes(node ast.Node, env *TypeEnv) (ast.Node, error) {
	switch n := node.(type) {
	case *ast.Unquote:
		lv, _, err := c.Check(n.Value, env)
		if err != nil {
			return nil, err
		}
		if lv == n.Value {
			return n, nil
		}
		return &ast.Unquote{Token: n.Token, Value: lv, Type: n.Type}, nil
	case *ast.List:
		elems, changed, err := c.checkSeqUnquotes(n.Value, env)
		if err != nil {
			return nil, err
		}
		if !changed {
			return n, nil
		}
		return &ast.List{Token: n.Token, Value: elems, Type: n.Type}, nil
	case *ast.Vector:
		elems, changed, err := c.checkSeqUnquotes(n.Value, env)
		if err != nil {
			return nil, err
		}
		if !changed {
			return n, nil
		}
		return &ast.Vector{Token: n.Token, Value: elems, Type: n.Type}, nil
	case *ast.Struct:
		var loweredEntries map[string]*ast.StructField
		for _, k := range sortedStructKeys(n) {
			kv := n.Entries[k]
			lv, err := c.checkUnquotes(kv.Value, env)
			if err != nil {
				return nil, err
			}
			if lv != kv.Value {
				if loweredEntries == nil {
					loweredEntries = make(map[string]*ast.StructField, len(n.Entries))
					for okKey, okVal := range n.Entries {
						loweredEntries[okKey] = okVal
					}
				}
				cp := *kv
				cp.Value = lv
				loweredEntries[k] = &cp
			}
		}
		if loweredEntries == nil {
			return n, nil
		}
		return &ast.Struct{Token: n.Token, Entries: loweredEntries, Type: n.Type}, nil
	}
	return node, nil
}

func (c *Checker) checkSeqUnquotes(elems []ast.Node, env *TypeEnv) ([]ast.Node, bool, error) {
	out := make([]ast.Node, len(elems))
	changed := false
	unquote := false
	for i, elem := range elems {
		if elem.TokenLiteral() == "~" {
			out[i] = elem
			unquote = true
			continue
		}
		if unquote {
			if elem.TokenLiteral() == ".." {
				out[i] = elem
				continue
			}
			le, _, err := c.Check(elem, env)
			if err != nil {
				return nil, false, err
			}
			out[i] = le
			if le != elem {
				changed = true
			}
			unquote = false
			continue
		}
		le, err := c.checkUnquotes(elem, env)
		if err != nil {
			return nil, false, err
		}
		out[i] = le
		if le != elem {
			changed = true
		}
	}
	return out, changed, nil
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
