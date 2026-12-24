package typechecker

import (
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

// ParseInherentImplTarget parses the target of an inherent `impl` block:
//   - concrete nominal type or enum: `impl User` / `impl MyInt` / `impl Color`
//   - generic nominal type or enum:  `impl (Box t)` / `impl (Maybe a)` / `impl (Result e t)`
func ParseInherentImplTarget(targetNode ast.Node, env *TypeEnv) (def ast.MethodHost, targetType ast.TypeAsserter, typeParams []string, err error) {
	if _, isNil := targetNode.(*ast.Nil); isNil {
		return nil, nil, nil, typeErr(nodeToken(targetNode, nil),
			"inherent impl requires a nominal struct, type, or enum, got Nil (use a protocol to add functions to built-in types)")
	}
	if b, found, rErr := resolveNamedBinding(targetNode, env); rErr != nil {
		return nil, nil, nil, rErr
	} else if found {
		switch b.Kind {
		case BindType:
			switch bt := b.Type.(type) {
			case *ast.NominalType:
				return bt.Def, bt, nil, nil
			case *ast.EnumType:
				return bt.Def, bt, nil, nil
			default:
				return nil, nil, nil, typeErr(nodeToken(targetNode, nil),
					"inherent impl requires a nominal struct, type, or enum, got %s (use a protocol to add functions to built-in types)",
					ast.TypeName(b.Type))
			}
		case BindNominalDef:
			d := b.Def.(*ast.NominalDef)
			kind := "type"
			if d.IsStruct {
				kind = "struct"
			}
			return nil, nil, nil, typeErr(nodeToken(targetNode, nil),
				"generic %s %s in inherent impl requires type parameters, e.g. (%s %s)",
				kind, d.Name.Value, d.Name.Value, strings.Join(d.TypeParams, " "))
		case BindEnumDef:
			d := b.Def.(*ast.EnumDef)
			return nil, nil, nil, typeErr(nodeToken(targetNode, nil),
				"generic enum %s in inherent impl requires type parameters, e.g. (%s %s)",
				d.Name.Value, d.Name.Value, strings.Join(d.TypeParams, " "))
		case BindAlias:
			return nil, nil, nil, typeErr(nodeToken(targetNode, nil),
				"cannot define inherent impl on alias '%s'; define a nominal 'struct', 'type', or 'enum' instead",
				targetNode.String())
		default:
			return nil, nil, nil, typeErr(nodeToken(targetNode, nil),
				"inherent impl target '%s' is not a nominal type or protocol", targetNode.String())
		}
	}

	if l, ok := targetNode.(*ast.List); ok && len(l.Value) >= 2 {
		b, found, rErr := resolveNamedBinding(l.Value[0], env)
		if rErr != nil {
			return nil, nil, nil, rErr
		}
		if found && (b.Kind == BindNominalDef || b.Kind == BindEnumDef) {
			host := b.Def.(ast.MethodHost)
			defParams := host.DefTypeParams()
			defName := host.DefName().Value
			paramNodes := l.Value[1:]
			if len(paramNodes) != len(defParams) {
				return nil, nil, nil, typeErr(nodeToken(targetNode, nil),
					"impl (%s ...) expects %d type parameter(s), got %d", defName, len(defParams), len(paramNodes))
			}
			seen := make(map[string]bool, len(paramNodes))
			typeParams = make([]string, len(paramNodes))
			typeArgs := make([]ast.TypeAsserter, len(paramNodes))
			for i, pn := range paramNodes {
				sym, ok := pn.(*ast.Symbol)
				if !ok || !ast.IsLowercaseIdent(sym.Value) {
					return nil, nil, nil, typeErr(nodeToken(pn, nil),
						"inherent impl (%s ...) type parameter must be a lowercase type variable", defName)
				}
				if correct, isTypo := ast.IsBuiltinTypeTypo(sym.Value); isTypo {
					return nil, nil, nil, typeErr(sym.GetToken(),
						"invalid type parameter '%s'; did you mean built-in type '%s'?", sym.Value, correct)
				}
				if seen[sym.Value] {
					return nil, nil, nil, typeErr(sym.GetToken(),
						"duplicate type parameter '%s' in impl (%s ...)", sym.Value, defName)
				}
				seen[sym.Value] = true
				typeParams[i] = sym.Value
				typeArgs[i] = &ast.TypeVar{Token: sym.GetToken(), Name: sym.Value}
			}
			instType := host.InstantiateWithArgs(nodeToken(targetNode, nil), typeArgs)
			return host, instType, typeParams, nil
		}
	}

	return nil, nil, nil, typeErr(nodeToken(targetNode, nil),
		"unknown protocol or nominal type '%s' in impl", targetNode.String())
}

// EvalInherentMethodAnno validates one `anno` clause inside an inherent `impl Type` block.
// Returns the function name symbol, bodySig (impl typeParams rigid), callSig (impl typeParams quantified),
// and isAssociated (true when the function does not take targetType as its first argument).
func EvalInherentMethodAnno(
	clause *ast.List,
	implTypeParams []string,
	targetType ast.TypeAsserter,
	implScopeEnv *TypeEnv,
) (nameSym *ast.Symbol, bodySig *ast.FnType, callSig *ast.FnType, isAssociated bool, err error) {
	sigParts := ast.Cdr(clause).Value
	var whereList *ast.List
	if len(sigParts) >= 3 {
		if wl, ok := IsWhereClause(sigParts[len(sigParts)-1]); ok {
			whereList = wl
			sigParts = sigParts[:len(sigParts)-1]
		}
	}
	if len(sigParts) < 2 || len(sigParts) > 3 {
		return nil, nil, nil, false, typeErr(nodeToken(clause, nil),
			"impl method anno requires (anno name [ArgTypes...] ReturnType) or (anno name (Fn [ArgTypes...] ReturnType))")
	}
	nameSym, ok := sigParts[0].(*ast.Symbol)
	if !ok {
		return nil, nil, nil, false, typeErr(sigParts[0].GetToken(), "expected a symbol for function name in anno, got %T", sigParts[0])
	}

	outerParamSet := make(map[string]bool, len(implTypeParams))
	for _, tp := range implTypeParams {
		outerParamSet[tp] = true
	}

	var argsNode ast.Node
	var retNode ast.Node
	if len(sigParts) == 3 {
		if _, ok := sigParts[1].(*ast.Vector); !ok {
			return nil, nil, nil, false, typeErr(sigParts[1].GetToken(), "expected a vector of argument types in anno, got %T", sigParts[1])
		}
		argsNode = sigParts[1]
		retNode = sigParts[2]
	} else {
		fnList, ok := sigParts[1].(*ast.List)
		if !ok || len(fnList.Value) != 3 || ast.Car(fnList).TokenLiteral() != "Fn" {
			return nil, nil, nil, false, typeErr(sigParts[1].GetToken(), "2-arg impl method anno requires (Fn [ArgTypes] ReturnType)")
		}
		argsNode = fnList.Value[1]
		retNode = fnList.Value[2]
	}

	bodySig, err = EvalGenericFnType(nodeToken(clause, nil), nameSym, argsNode, retNode, whereList, implScopeEnv, outerParamSet)
	if err != nil {
		return nil, nil, nil, false, err
	}
	isAssociated = len(bodySig.Args) == 0
	if !isAssociated {
		if _, isVar := bodySig.Args[0].(*ast.VariadicType); isVar || ast.TypeKey(bodySig.Args[0]) != ast.TypeKey(targetType) {
			isAssociated = true
		}
	}

	if len(implTypeParams) == 0 {
		callSig = bodySig
	} else {
		combined := make([]string, 0, len(implTypeParams)+len(bodySig.TypeParams))
		seen := make(map[string]bool, len(implTypeParams)+len(bodySig.TypeParams))
		for _, tp := range implTypeParams {
			if !seen[tp] {
				seen[tp] = true
				combined = append(combined, tp)
			}
		}
		for _, tp := range bodySig.TypeParams {
			if !seen[tp] {
				seen[tp] = true
				combined = append(combined, tp)
			}
		}
		callSig = &ast.FnType{
			Token:       bodySig.Token,
			TypeParams:  combined,
			Constraints: append([]*ast.TypeConstraint(nil), bodySig.Constraints...),
			Args:        bodySig.Args,
			ReturnType:  bodySig.ReturnType,
		}
	}
	return nameSym, bodySig, callSig, isAssociated, nil
}

type pendingInherentMethod struct {
	clauseIdx  int
	clauseList *ast.List
	nameSym    *ast.Symbol
	argsNode   ast.Node
	bodyExprs  *ast.List
	method     *ast.TypeFn
	bodySig    *ast.FnType
	paramPats  []ast.Node
	body       *ast.List
	tok        *tokens.Token
	retTok     *tokens.Token
}

func (c *Checker) checkInherentImpl(form *ast.List, first ast.Node, rest *ast.List, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	def, targetType, typeParams, err := ParseInherentImplTarget(rest.Value[0], env)
	if err != nil {
		return nil, nil, err
	}
	defName := def.DefName().Value
	if def.DefPackageID() != c.CurrentPackageID {
		return nil, nil, typeErr(nodeToken(rest.Value[0], first.GetToken()),
			"cannot define inherent impl on %s: type is defined in package %q, not current package %q (define a protocol or wrap in a local nominal type)",
			defName, displayPackageName(def.DefPackageID()), displayPackageName(c.CurrentPackageID))
	}
	clauses := rest.Value[1:]
	if len(clauses) == 0 {
		return nil, nil, typeErr(first.GetToken(), "impl %s requires at least one function definition", defName)
	}

	var targetTypeArgs []ast.TypeAsserter
	switch tt := targetType.(type) {
	case *ast.NominalType:
		targetTypeArgs = tt.TypeArgs
	case *ast.EnumType:
		targetTypeArgs = tt.TypeArgs
	}

	implScopeEnv := env
	if len(typeParams) > 0 {
		implScopeEnv = env.Extend()
		for i, tp := range typeParams {
			tv := targetTypeArgs[i]
			tvNode, _ := tv.(ast.Node)
			implScopeEnv.SetReplace(tp, Binding{Kind: BindType, Type: tv, Def: tvNode})
		}
	}

	if c.Observer != nil {
		c.observeTypeExpr(rest.Value[0], implScopeEnv)
	}

	type pendingAnno struct {
		bodySig      *ast.FnType
		callSig      *ast.FnType
		isAssociated bool
		tok          *tokens.Token
		doc          string
		hasDoc       bool
	}
	annos := make(map[string]pendingAnno)
	seen := make(map[string]bool)
	var pending []*pendingInherentMethod
	var pendingFnDoc *ast.PendingDoc

	for ci, clause := range clauses {
		clauseList, ok := clause.(*ast.List)
		if !ok || len(clauseList.Value) == 0 {
			return nil, nil, typeErr(nodeToken(clause, first.GetToken()),
				"impl %s clauses must be (anno ...) and (defn name [args...] body...)", defName)
		}
		head := ast.Car(clauseList).TokenLiteral()
		switch head {
		case "doc":
			docText, docTok, err := ParseDocForm(clauseList)
			if err != nil {
				return nil, nil, err
			}
			if pendingFnDoc != nil {
				return nil, nil, typeErr(docTok, "duplicate doc comment in impl %s", defName)
			}
			pendingFnDoc = &ast.PendingDoc{Text: docText, Token: docTok}

		case "anno":
			nameSym, bodySig, callSig, isAssociated, err := EvalInherentMethodAnno(clauseList, typeParams, targetType, implScopeEnv)
			if err != nil {
				return nil, nil, err
			}
			if _, dup := annos[nameSym.Value]; dup {
				return nil, nil, typeErr(nameSym.GetToken(), "duplicate unconsumed annotation for '%s' in impl %s", nameSym.Value, defName)
			}
			if seen[nameSym.Value] {
				return nil, nil, typeErr(nameSym.GetToken(), "duplicate function '%s' in impl %s", nameSym.Value, defName)
			}
			if err := checkNominalMemberCollision(nameSym.GetToken(), def, nameSym.Value, env, true); err != nil {
				return nil, nil, err
			}
			pa := pendingAnno{bodySig: bodySig, callSig: callSig, isAssociated: isAssociated, tok: nameSym.GetToken()}
			if pendingFnDoc != nil {
				pa.doc = pendingFnDoc.Text
				pa.hasDoc = true
				pendingFnDoc = nil
			}
			annos[nameSym.Value] = pa
			if c.Observer != nil {
				c.observeDef(DefEvent{
					Kind:         DefAnno,
					Name:         nameSym.Value,
					Token:        nameSym.GetToken(),
					FormToken:    nodeToken(clauseList, first.GetToken()),
					EndToken:     formLastToken(clauseList),
					Type:         callSig,
					Doc:          pa.doc,
					OwnerKey:     def.DefModuleKey(),
					OwnerName:    defName,
					ScopeID:      env.ScopeID(),
					IsAssociated: isAssociated,
				})
				for i := 2; i < len(clauseList.Value); i++ {
					c.observeTypeExpr(clauseList.Value[i], implScopeEnv)
				}
			}

		case "defn":
			if len(clauseList.Value) < 4 {
				return nil, nil, typeErr(nodeToken(clauseList, first.GetToken()), "impl %s defn requires (defn name [args...] body...)", defName)
			}
			fnRest := ast.Cdr(clauseList)
			nameSym, ok := fnRest.Value[0].(*ast.Symbol)
			if !ok {
				return nil, nil, typeErr(fnRest.Value[0].GetToken(), "expected a symbol for function name in impl, got %T", fnRest.Value[0])
			}
			pa, hasAnno := annos[nameSym.Value]
			if !hasAnno {
				return nil, nil, typeErr(nameSym.GetToken(), "Undeclared function %s.%s, define its type first using 'anno'", defName, nameSym.Value)
			}
			if pa.hasDoc && pendingFnDoc != nil {
				return nil, nil, typeErr(pendingFnDoc.Token, "duplicate doc comment for function '%s' in impl %s", nameSym.Value, defName)
			}
			fnDoc := pa.doc
			if pendingFnDoc != nil {
				fnDoc = pendingFnDoc.Text
				pendingFnDoc = nil
			}
			delete(annos, nameSym.Value)
			seen[nameSym.Value] = true

			argsNode := fnRest.Value[1]
			paramPats, normArgs, hasSpread, err := ast.ParseParamPatterns(argsNode, pa.bodySig)
			if err != nil {
				return nil, nil, typeErr(argsNode.GetToken(), "impl %s.%s: %v", defName, nameSym.Value, err)
			}
			bodyExprs := ast.Cdr(ast.Cdr(fnRest))
			body := ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, bodyExprs)
			clauseTok := nodeToken(clauseList, first.GetToken())
			retTok := clauseTok
			if len(bodyExprs.Value) > 0 {
				retTok = nodeToken(bodyExprs.Value[len(bodyExprs.Value)-1], clauseTok)
			}
			fnNode := &ast.Fn{
				Token:     clauseTok,
				Name:      nameSym.Value,
				Doc:       fnDoc,
				Args:      argsNode,
				Body:      body,
				Type:      pa.callSig,
				ParamPats: paramPats,
				NormArgs:  normArgs,
				HasSpread: hasSpread,
			}
			method := &ast.TypeFn{
				Token:        clauseTok,
				NameToken:    nameSym.GetToken(),
				Name:         nameSym.Value,
				Doc:          fnDoc,
				TypeParams:   append([]string(nil), typeParams...),
				IsAssociated: pa.isAssociated,
				Fn:           fnNode,
				Sig:          pa.callSig,
			}
			pending = append(pending, &pendingInherentMethod{
				clauseIdx:  1 + ci,
				clauseList: clauseList,
				nameSym:    nameSym,
				argsNode:   argsNode,
				bodyExprs:  bodyExprs,
				method:     method,
				bodySig:    pa.bodySig,
				paramPats:  paramPats,
				body:       body,
				tok:        clauseTok,
				retTok:     retTok,
			})

		default:
			return nil, nil, typeErr(nodeToken(clauseList, first.GetToken()),
				"impl %s clauses must be (anno ...) and (defn name [args...] body...)", defName)
		}
	}

	if pendingFnDoc != nil {
		return nil, nil, typeErr(pendingFnDoc.Token, "dangling doc comment at end of impl %s", defName)
	}

	if len(annos) > 0 {
		for name, pa := range annos {
			return nil, nil, typeErr(pa.tok, "unimplemented function annotation '%s' in impl %s", name, defName)
		}
	}
	if len(pending) == 0 {
		return nil, nil, typeErr(first.GetToken(), "impl %s requires at least one function definition", defName)
	}

	snap := env.SnapshotNominalTable(def)
	for _, pm := range pending {
		env.SetNominalMethod(def, pm.method)
	}

	loweredRest := make([]ast.Node, len(rest.Value))
	copy(loweredRest, rest.Value)

	for _, pm := range pending {
		if c.Observer != nil {
			c.observeDef(DefEvent{
				Kind:         DefInherentMethod,
				Name:         pm.method.Name,
				Token:        pm.nameSym.GetToken(),
				FormToken:    pm.tok,
				EndToken:     formLastToken(pm.clauseList),
				Type:         pm.method.Sig,
				Doc:          pm.method.Doc,
				OwnerKey:     def.DefModuleKey(),
				OwnerName:    defName,
				ScopeID:      env.ScopeID(),
				DefNode:      pm.method,
				IsAssociated: pm.method.IsAssociated,
			})
		}
		bodyEnv := implScopeEnv.Extend()
		bodyEnv.SetScopeID(c.nextScopeID())
		if err := c.bindParamPatternsObserved(bodyEnv, pm.paramPats, pm.bodySig, implScopeEnv, false); err != nil {
			if c.CollectErrors {
				c.recordError(err)
				continue
			}
			env.RestoreNominalTable(def, snap)
			return nil, nil, err
		}
		if len(pm.bodySig.Constraints) > 0 {
			bodyEnv.AddConstraints(pm.bodySig.Constraints...)
		}
		loweredBody, bodyType, err := c.checkExprWithExpected(pm.body, pm.bodySig.ReturnType, bodyEnv)
		c.observeScope(pm.tok, formLastToken(pm.clauseList), bodyEnv.ScopeID(), bodyEnv)
		if err != nil {
			if c.CollectErrors {
				c.recordError(err)
				continue
			}
			env.RestoreNominalTable(def, snap)
			return nil, nil, err
		}
		if err := checkNoDanglingDoc(bodyEnv, "block"); err != nil {
			if c.CollectErrors {
				c.recordError(err)
				bodyEnv.ClearPendingDoc()
			} else {
				env.RestoreNominalTable(def, snap)
				return nil, nil, err
			}
		}
		if !isAssignableInEnv(bodyType, pm.bodySig.ReturnType, bodyEnv) {
			err := typeErr(pm.retTok, "impl %s.%s: return type mismatch: expected %s, got %s",
				defName, pm.method.Name, ast.TypeName(pm.bodySig.ReturnType), ast.TypeName(bodyType))
			if c.CollectErrors {
				c.recordError(err)
				continue
			}
			env.RestoreNominalTable(def, snap)
			return nil, nil, err
		}
		loweredExprs := unwrapDoBody(loweredBody, pm.bodyExprs)
		fnTail := make([]ast.Node, 2+len(loweredExprs))
		fnTail[0] = pm.nameSym
		fnTail[1] = pm.argsNode
		copy(fnTail[2:], loweredExprs)
		loweredRest[pm.clauseIdx] = rebuildListWithHead(pm.clauseList, pm.clauseList.Value[0], fnTail)
	}

	return rebuildListWithHead(form, first, loweredRest), ast.ANilType, nil
}

func checkNominalMemberCollision(tok *tokens.Token, def ast.MethodHost, name string, env *TypeEnv, isInherent bool) error {
	defName := def.DefName().Value
	if _, hasInherent := env.GetNominalMethod(def, name); hasInherent {
		if isInherent {
			return typeErr(tok, "redefinition of function '%s' on %s", name, defName)
		}
		return typeErr(tok, "protocol function '%s' collides with type function '%s' on %s", name, name, defName)
	}
	if isInherent && len(env.GetNominalProtocolFns(def, name)) > 0 {
		return typeErr(tok, "type function '%s' collides with protocol function '%s' on %s", name, name, defName)
	}
	return nil
}

// InstantiateInherentMethodSig substitutes receiver type arguments into a type function's
// impl-level TypeParams, keeping wildcard (`nil`) and function-local generic TypeParams quantified.
func InstantiateInherentMethodSig(m *ast.TypeFn, typeArgs []ast.TypeAsserter) *ast.FnType {
	if m == nil || m.Sig == nil || len(m.TypeParams) == 0 || len(typeArgs) != len(m.TypeParams) {
		return m.Sig
	}
	subst := make(map[string]ast.TypeAsserter, len(m.TypeParams))
	boundSet := make(map[string]bool, len(m.TypeParams))
	for i, tp := range m.TypeParams {
		if typeArgs[i] == nil {
			continue
		}
		subst[tp] = typeArgs[i]
		boundSet[tp] = true
	}
	if len(subst) == 0 {
		return m.Sig
	}
	remainingParams := make([]string, 0, len(m.Sig.TypeParams))
	for _, tp := range m.Sig.TypeParams {
		if !boundSet[tp] {
			remainingParams = append(remainingParams, tp)
		}
	}
	instArgs := make([]ast.TypeAsserter, len(m.Sig.Args))
	for i, a := range m.Sig.Args {
		instArgs[i] = ast.SubstituteType(a, subst)
	}
	var instConstraints []*ast.TypeConstraint
	if len(m.Sig.Constraints) > 0 {
		instConstraints = make([]*ast.TypeConstraint, len(m.Sig.Constraints))
		for i, cs := range m.Sig.Constraints {
			instConstraints[i] = ast.SubstituteConstraint(cs, subst)
		}
	}
	return &ast.FnType{
		Token:       m.Sig.Token,
		TypeParams:  remainingParams,
		Constraints: instConstraints,
		Args:        instArgs,
		ReturnType:  ast.SubstituteType(m.Sig.ReturnType, subst),
	}
}
