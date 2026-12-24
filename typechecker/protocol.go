package typechecker

import (
	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

func (c *Checker) checkProtocol(form *ast.List, first ast.Node, rest *ast.List, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	protoDoc, _, _, err := consumePendingDoc(env, "protocol", "")
	if err != nil {
		return nil, nil, err
	}
	if len(rest.Value) < 3 {
		return nil, nil, typeErr(first.GetToken(), "protocol requires a name, a type parameter vector, and at least one method anno")
	}

	nameSym, ok := rest.Value[0].(*ast.Symbol)
	if !ok {
		return nil, nil, typeErr(rest.Value[0].GetToken(), "expected a symbol for protocol name, got %T", rest.Value[0])
	}
	if !ast.IsUppercaseIdent(nameSym.Value) {
		return nil, nil, typeErr(nameSym.GetToken(), "protocol name '%s' must start with an uppercase letter", nameSym.Value)
	}
	if _, exists := env.GetLocal(nameSym.Value); exists {
		return nil, nil, typeErr(nameSym.GetToken(), "redefinition of '%s'", nameSym.Value)
	}

	paramsVec, ok := rest.Value[1].(*ast.Vector)
	if !ok || len(paramsVec.Value) == 0 {
		return nil, nil, typeErr(rest.Value[1].GetToken(), "protocol %s requires a non-empty vector of type parameters", nameSym.Value)
	}

	typeParams := make([]*ast.Symbol, 0, len(paramsVec.Value))
	typeParamSet := make(map[string]bool, len(paramsVec.Value))
	placeholderEnv := env.Extend()
	for _, p := range paramsVec.Value {
		sym, ok := p.(*ast.Symbol)
		if !ok {
			return nil, nil, typeErr(p.GetToken(), "expected a symbol in protocol type parameters, got %T", p)
		}
		if !ast.IsLowercaseIdent(sym.Value) {
			return nil, nil, typeErr(sym.GetToken(), "protocol type parameter '%s' must start with a lowercase letter", sym.Value)
		}
		if typeParamSet[sym.Value] {
			return nil, nil, typeErr(sym.GetToken(), "duplicate type parameter '%s' in protocol %s", sym.Value, nameSym.Value)
		}
		typeParamSet[sym.Value] = true
		typeParams = append(typeParams, sym)
		tv := &ast.TypeVar{Token: sym.GetToken(), Name: sym.Value}
		placeholderEnv.SetReplace(sym.Value, Binding{Kind: BindType, Type: tv, Def: tv})
	}

	proto := &ast.Protocol{
		Token:        first.GetToken(),
		Name:         nameSym,
		Doc:          protoDoc,
		PackageID:    c.CurrentPackageID,
		ModuleKey:    c.CurrentModuleKey,
		TypeParams:   typeParams,
		Methods:      make(map[string]*ast.ProtocolMethodSpec),
		Fns:          make(map[string]*ast.ProtocolFn),
		ExactTypes:   make(map[string]bool),
		ImplTypeKeys: make(map[string]bool),
	}

	bodyStartIdx := 2
	bodyClauses := rest.Value[2:]
	for len(bodyClauses) > 0 {
		whereList, isWhere := IsWhereClause(bodyClauses[0])
		if !isWhere {
			break
		}
		superConstraints, err := ParseWhereClause(whereList, placeholderEnv)
		if err != nil {
			return nil, nil, err
		}
		proto.SuperConstraints = append(proto.SuperConstraints, superConstraints...)
		bodyClauses = bodyClauses[1:]
		bodyStartIdx++
	}
	if len(bodyClauses) == 0 {
		return nil, nil, typeErr(first.GetToken(), "protocol %s requires at least one method anno", nameSym.Value)
	}

	type pendingDefault struct {
		clauseIdx  int
		clauseList *ast.List
		methodSym  *ast.Symbol
		argsNode   ast.Node
		bodyExprs  *ast.List
		spec       *ast.ProtocolMethodSpec
		fnNode     *ast.Fn
		bodySig    *ast.FnType
		paramPats  []ast.Node
		body       *ast.List
		retTok     *tokens.Token
	}
	var pendingDefaults []*pendingDefault
	var pendingMethodDoc *ast.PendingDoc
	for bi, clause := range bodyClauses {
		if dl, isDoc := IsDocForm(clause); isDoc {
			docText, docTok, err := ParseDocForm(dl)
			if err != nil {
				return nil, nil, err
			}
			if pendingMethodDoc != nil {
				return nil, nil, typeErr(docTok, "duplicate doc comment in protocol %s", nameSym.Value)
			}
			pendingMethodDoc = &ast.PendingDoc{Text: docText, Token: docTok}
			continue
		}
		clauseList, ok := clause.(*ast.List)
		if !ok || len(clauseList.Value) == 0 {
			return nil, nil, typeErr(nodeToken(clause, first.GetToken()), "protocol %s body clauses must be 'anno' or default 'defn' method declarations", nameSym.Value)
		}
		head := ast.Car(clauseList).TokenLiteral()
		switch head {
		case "anno":
			spec, err := parseProtocolMethodAnno(clauseList, nameSym.Value, typeParamSet, placeholderEnv)
			if err != nil {
				return nil, nil, err
			}
			if pendingMethodDoc != nil {
				spec.Doc = pendingMethodDoc.Text
				pendingMethodDoc = nil
			}
			if _, dup := proto.Methods[spec.Name]; dup {
				return nil, nil, typeErr(nodeToken(clauseList, first.GetToken()), "duplicate method '%s' in protocol %s", spec.Name, nameSym.Value)
			}
			proto.MethodList = append(proto.MethodList, spec)
			proto.Methods[spec.Name] = spec
			proto.Fns[spec.Name] = ast.NewProtocolFn(nodeToken(clauseList, first.GetToken()), proto, spec)

		case "defn":
			if len(clauseList.Value) < 4 {
				return nil, nil, typeErr(nodeToken(clauseList, first.GetToken()), "protocol %s default defn requires (defn name [args...] body...)", nameSym.Value)
			}
			fnRest := ast.Cdr(clauseList)
			methodSym, ok := fnRest.Value[0].(*ast.Symbol)
			if !ok {
				return nil, nil, typeErr(fnRest.Value[0].GetToken(), "expected a symbol for default method name in protocol %s, got %T", nameSym.Value, fnRest.Value[0])
			}
			spec, exists := proto.Methods[methodSym.Value]
			if !exists {
				return nil, nil, typeErr(methodSym.GetToken(), "default method '%s' must follow its 'anno' declaration in protocol %s", methodSym.Value, nameSym.Value)
			}
			if spec.DefaultFn != nil {
				return nil, nil, typeErr(methodSym.GetToken(), "duplicate default implementation for method '%s' in protocol %s", methodSym.Value, nameSym.Value)
			}
			if pendingMethodDoc != nil {
				if spec.Doc != "" {
					return nil, nil, typeErr(pendingMethodDoc.Token, "duplicate doc comment for method '%s' in protocol %s", methodSym.Value, nameSym.Value)
				}
				spec.Doc = pendingMethodDoc.Text
				pendingMethodDoc = nil
			}
			clauseTok := nodeToken(clauseList, first.GetToken())
			methodSig, err := EvalGenericFnType(clauseTok, methodSym, spec.RawArgs, spec.RawReturn, spec.RawWhere, placeholderEnv, typeParamSet)
			if err != nil {
				return nil, nil, err
			}
			argsNode := fnRest.Value[1]
			paramPats, normArgs, hasSpread, err := ast.ParseParamPatterns(argsNode, methodSig)
			if err != nil {
				return nil, nil, typeErr(argsNode.GetToken(), "protocol %s.%s: %v", nameSym.Value, methodSym.Value, err)
			}
			bodyExprs := ast.Cdr(ast.Cdr(fnRest))
			body := ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, bodyExprs)
			retTok := clauseTok
			if len(bodyExprs.Value) > 0 {
				retTok = nodeToken(bodyExprs.Value[len(bodyExprs.Value)-1], clauseTok)
			}
			fnNode := &ast.Fn{
				Token:     clauseTok,
				Name:      methodSym.Value,
				Doc:       spec.Doc,
				Args:      argsNode,
				Body:      body,
				Type:      methodSig,
				ParamPats: paramPats,
				NormArgs:  normArgs,
				HasSpread: hasSpread,
			}
			// Mark tentatively so duplicate defn detection works in the same loop.
			spec.DefaultFn = fnNode
			pendingDefaults = append(pendingDefaults, &pendingDefault{
				clauseIdx:  bodyStartIdx + bi,
				clauseList: clauseList,
				methodSym:  methodSym,
				argsNode:   argsNode,
				bodyExprs:  bodyExprs,
				spec:       spec,
				fnNode:     fnNode,
				bodySig:    methodSig,
				paramPats:  paramPats,
				body:       body,
				retTok:     retTok,
			})

		default:
			return nil, nil, typeErr(nodeToken(clause, first.GetToken()), "protocol %s body clauses must be 'anno' or default 'defn' method declarations", nameSym.Value)
		}
	}
	if pendingMethodDoc != nil {
		return nil, nil, typeErr(pendingMethodDoc.Token, "dangling doc comment at end of protocol %s", nameSym.Value)
	}
	if len(proto.MethodList) == 0 {
		return nil, nil, typeErr(first.GetToken(), "protocol %s requires at least one method anno", nameSym.Value)
	}

	loweredRest := make([]ast.Node, len(rest.Value))
	copy(loweredRest, rest.Value)

	// Mark proto as locally defined before checking default method bodies so
	// LiveProtocol(proto) returns nil and lowered *ast.ResolvedRef nodes inside
	// default bodies resolve against the live runtime protocol in Phase 3.
	env.MarkLocalProtocol(proto)

	// Type-check and lower any default method bodies generically with the protocol itself,
	// its type parameters (rigid), its self-constraint `(Proto a...)`, and super-constraints in scope.
	if len(pendingDefaults) > 0 {
		checkEnv := env.Extend()
		checkEnv.SetReplace(nameSym.Value, Binding{Kind: BindProtocol, Type: proto, Def: proto})
		checkEnv.RegisterProtocol(proto)
		paramEnv := checkEnv.Extend()
		selfArgs := make([]ast.TypeAsserter, len(typeParams))
		for i, tp := range typeParams {
			tv := &ast.TypeVar{Token: tp.GetToken(), Name: tp.Value}
			selfArgs[i] = tv
			paramEnv.SetReplace(tp.Value, Binding{Kind: BindType, Type: tv, Def: tv})
		}
		selfConstraint := &ast.TypeConstraint{
			Token:        first.GetToken(),
			ProtocolName: nameSym.Value,
			Protocol:     proto,
			Args:         selfArgs,
		}
		for _, pd := range pendingDefaults {
			bodyEnv := paramEnv.Extend()
			bodyEnv.SetScopeID(c.nextScopeID())
			if err := c.bindParamPatternsObserved(bodyEnv, pd.paramPats, pd.bodySig, paramEnv, false); err != nil {
				if c.CollectErrors {
					c.recordError(err)
					continue
				}
				return nil, nil, err
			}
			bodyEnv.AddConstraints(selfConstraint)
			if len(proto.SuperConstraints) > 0 {
				bodyEnv.AddConstraints(proto.SuperConstraints...)
			}
			if len(pd.bodySig.Constraints) > 0 {
				bodyEnv.AddConstraints(pd.bodySig.Constraints...)
			}
			loweredBody, bodyType, err := c.checkExprWithExpected(pd.body, pd.bodySig.ReturnType, bodyEnv)
			c.observeScope(nodeToken(pd.clauseList, first.GetToken()), formLastToken(pd.clauseList), bodyEnv.ScopeID(), bodyEnv)
			if err != nil {
				if c.CollectErrors {
					c.recordError(err)
					continue
				}
				return nil, nil, err
			}
			if err := checkNoDanglingDoc(bodyEnv, "block"); err != nil {
				if c.CollectErrors {
					c.recordError(err)
					bodyEnv.ClearPendingDoc()
				} else {
					return nil, nil, err
				}
			}
			if !isAssignableInEnv(bodyType, pd.bodySig.ReturnType, bodyEnv) {
				err := typeErr(pd.retTok, "protocol %s.%s: return type mismatch: expected %s, got %s",
					nameSym.Value, pd.spec.Name, ast.TypeName(pd.bodySig.ReturnType), ast.TypeName(bodyType))
				if c.CollectErrors {
					c.recordError(err)
					continue
				}
				return nil, nil, err
			}
			if lBody, ok := loweredBody.(*ast.List); ok {
				pd.fnNode.Body = lBody
			}
			loweredExprs := unwrapDoBody(loweredBody, pd.bodyExprs)
			fnTail := make([]ast.Node, 2+len(loweredExprs))
			fnTail[0] = pd.methodSym
			fnTail[1] = pd.argsNode
			copy(fnTail[2:], loweredExprs)
			loweredRest[pd.clauseIdx] = rebuildListWithHead(pd.clauseList, pd.clauseList.Value[0], fnTail)
		}
	}

	// Commit protocol into env; protocol functions are invoked via `receiver.fn` / `Protocol.fn` / `Type.fn`
	// and do not pollute the flat function scope.
	if err := env.Set(nameSym.Value, Binding{
		Kind:    BindProtocol,
		Type:    proto,
		Def:     proto,
		DefTok:  nameSym.GetToken(),
		ScopeID: env.ScopeID(),
		Doc:     protoDoc,
		ModKey:  c.CurrentModuleKey,
	}); err != nil {
		return nil, nil, typeErr(nameSym.GetToken(), "%v", err)
	}
	env.RegisterProtocol(proto)
	if c.Observer != nil {
		c.observeDef(DefEvent{
			Kind:      DefProtocol,
			Name:      nameSym.Value,
			Token:     nameSym.GetToken(),
			FormToken: first.GetToken(),
			EndToken:  formLastToken(rest),
			Type:      proto,
			Doc:       protoDoc,
			OwnerKey:  c.CurrentModuleKey,
			ScopeID:   env.ScopeID(),
			DefNode:   proto,
		})
		for _, tp := range typeParams {
			c.observeDef(DefEvent{
				Kind:      DefTypeParam,
				Name:      tp.Value,
				Token:     tp.GetToken(),
				OwnerKey:  c.CurrentModuleKey,
				OwnerName: nameSym.Value,
				ScopeID:   env.ScopeID(),
			})
		}
		for _, spec := range proto.MethodList {
			c.observeDef(DefEvent{
				Kind:         DefProtocolMethod,
				Name:         spec.Name,
				Token:        spec.NameToken,
				FormToken:    spec.NameToken,
				Type:         spec.TemplateSig,
				Doc:          spec.Doc,
				OwnerKey:     c.CurrentModuleKey,
				OwnerName:    nameSym.Value,
				ScopeID:      env.ScopeID(),
				DefNode:      proto,
				IsAssociated: spec.IsAssociated(),
			})
			c.observeTypeExpr(spec.RawArgs, placeholderEnv)
			c.observeTypeExpr(spec.RawReturn, placeholderEnv)
			if spec.RawWhere != nil {
				c.observeTypeExpr(spec.RawWhere, placeholderEnv)
			}
		}
		for _, pd := range pendingDefaults {
			c.observeDef(DefEvent{
				Kind:         DefImplMethod,
				Name:         pd.methodSym.Value,
				Token:        pd.methodSym.GetToken(),
				FormToken:    nodeToken(pd.clauseList, first.GetToken()),
				EndToken:     formLastToken(pd.clauseList),
				Type:         pd.bodySig,
				Doc:          pd.spec.Doc,
				OwnerKey:     c.CurrentModuleKey,
				OwnerName:    nameSym.Value,
				ScopeID:      env.ScopeID(),
				DefNode:      proto,
				IsAssociated: pd.spec.IsAssociated(),
			})
		}
	}

	return rebuildListWithHead(form, first, loweredRest), proto, nil
}

// parseProtocolMethodAnno validates one `anno` clause inside a `protocol` block.
func parseProtocolMethodAnno(clause *ast.List, protoName string, typeParamSet map[string]bool, placeholderEnv *TypeEnv) (*ast.ProtocolMethodSpec, error) {
	sigParts := ast.Cdr(clause).Value
	var rawWhere *ast.List
	if len(sigParts) >= 3 {
		if wl, ok := IsWhereClause(sigParts[len(sigParts)-1]); ok {
			rawWhere = wl
			sigParts = sigParts[:len(sigParts)-1]
		}
	}
	if len(sigParts) < 2 || len(sigParts) > 3 {
		return nil, typeErr(nodeToken(clause, nil), "protocol method anno requires (anno name [ArgTypes] ReturnType) or (anno name (Fn [ArgTypes] ReturnType))")
	}
	methodSym, ok := sigParts[0].(*ast.Symbol)
	if !ok {
		return nil, typeErr(sigParts[0].GetToken(), "expected a symbol for protocol method name, got %T", sigParts[0])
	}

	var rawArgs *ast.Vector
	var rawReturn ast.Node

	if len(sigParts) == 3 {
		argsVec, ok := sigParts[1].(*ast.Vector)
		if !ok {
			return nil, typeErr(sigParts[1].GetToken(), "expected a vector of argument types in protocol method anno, got %T", sigParts[1])
		}
		rawArgs = argsVec
		rawReturn = sigParts[2]
	} else {
		fnList, ok := sigParts[1].(*ast.List)
		if !ok || len(fnList.Value) != 3 || ast.Car(fnList).TokenLiteral() != "Fn" {
			return nil, typeErr(sigParts[1].GetToken(), "2-arg protocol method anno requires (Fn [ArgTypes] ReturnType)")
		}
		argsVec, ok := fnList.Value[1].(*ast.Vector)
		if !ok {
			return nil, typeErr(fnList.Value[1].GetToken(), "expected a vector of argument types in Fn, got %T", fnList.Value[1])
		}
		rawArgs = argsVec
		rawReturn = fnList.Value[2]
	}

	// Validate all type references, method-local lowercase type vars, and optional where clauses eagerly.
	templateSig, err := EvalGenericFnType(clause.GetToken(), methodSym, rawArgs, rawReturn, rawWhere, placeholderEnv, typeParamSet)
	if err != nil {
		return nil, err
	}

	dispatchIndices, minArity, isVariadic, err := ast.FindDispatchIndices(rawArgs, typeParamSet)
	if err != nil {
		return nil, typeErr(rawArgs.GetToken(), "protocol %s method %s: %v", protoName, methodSym.Value, err)
	}
	if len(dispatchIndices) == 0 {
		if len(typeParamSet) != 1 {
			return nil, typeErr(rawArgs.GetToken(), "protocol %s method %s: associated (receiver-less) protocol methods are only supported on 1-parameter protocols", protoName, methodSym.Value)
		}
	} else if dispatchIndices[0] != 0 {
		return nil, typeErr(rawArgs.GetToken(), "protocol %s method %s must reference a protocol type parameter in its first argument (receiver) position", protoName, methodSym.Value)
	}

	return &ast.ProtocolMethodSpec{
		Name:            methodSym.Value,
		NameToken:       methodSym.GetToken(),
		RawArgs:         rawArgs,
		RawReturn:       rawReturn,
		RawWhere:        rawWhere,
		TemplateSig:     templateSig,
		DispatchIndices: dispatchIndices,
		MinArity:        minArity,
		IsVariadic:      isVariadic,
	}, nil
}
