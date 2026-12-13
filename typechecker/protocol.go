package typechecker

import "github.com/sero-lang/sero/ast"

func (c *Checker) checkProtocol(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	protoDoc, _, _, err := consumePendingDoc(env, "protocol", "")
	if err != nil {
		return nil, err
	}
	if len(rest.Value) < 3 {
		return nil, typeErr(first.GetToken(), "protocol requires a name, a type parameter vector, and at least one method anno")
	}

	nameSym, ok := rest.Value[0].(*ast.Symbol)
	if !ok {
		return nil, typeErr(rest.Value[0].GetToken(), "expected a symbol for protocol name, got %T", rest.Value[0])
	}
	if !ast.IsUppercaseIdent(nameSym.Value) {
		return nil, typeErr(nameSym.GetToken(), "protocol name '%s' must start with an uppercase letter", nameSym.Value)
	}
	if _, exists := env.GetLocal(nameSym.Value); exists {
		return nil, typeErr(nameSym.GetToken(), "redefinition of '%s'", nameSym.Value)
	}

	paramsVec, ok := rest.Value[1].(*ast.Vector)
	if !ok || len(paramsVec.Value) == 0 {
		return nil, typeErr(rest.Value[1].GetToken(), "protocol %s requires a non-empty vector of type parameters", nameSym.Value)
	}

	typeParams := make([]*ast.Symbol, 0, len(paramsVec.Value))
	typeParamSet := make(map[string]bool, len(paramsVec.Value))
	placeholderEnv := env.Extend()
	for _, p := range paramsVec.Value {
		sym, ok := p.(*ast.Symbol)
		if !ok {
			return nil, typeErr(p.GetToken(), "expected a symbol in protocol type parameters, got %T", p)
		}
		if !ast.IsLowercaseIdent(sym.Value) {
			return nil, typeErr(sym.GetToken(), "protocol type parameter '%s' must start with a lowercase letter", sym.Value)
		}
		if typeParamSet[sym.Value] {
			return nil, typeErr(sym.GetToken(), "duplicate type parameter '%s' in protocol %s", sym.Value, nameSym.Value)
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

	bodyClauses := rest.Value[2:]
	for len(bodyClauses) > 0 {
		whereList, isWhere := IsWhereClause(bodyClauses[0])
		if !isWhere {
			break
		}
		superConstraints, err := ParseWhereClause(whereList, placeholderEnv)
		if err != nil {
			return nil, err
		}
		proto.SuperConstraints = append(proto.SuperConstraints, superConstraints...)
		bodyClauses = bodyClauses[1:]
	}
	if len(bodyClauses) == 0 {
		return nil, typeErr(first.GetToken(), "protocol %s requires at least one method anno", nameSym.Value)
	}

	var pendingMethodDoc *ast.PendingDoc
	for _, clause := range bodyClauses {
		if dl, isDoc := IsDocForm(clause); isDoc {
			docText, docTok, err := ParseDocForm(dl)
			if err != nil {
				return nil, err
			}
			if pendingMethodDoc != nil {
				return nil, typeErr(docTok, "duplicate doc comment in protocol %s", nameSym.Value)
			}
			pendingMethodDoc = &ast.PendingDoc{Text: docText, Token: docTok}
			continue
		}
		clauseList, ok := clause.(*ast.List)
		if !ok || len(clauseList.Value) == 0 || ast.Car(clauseList).TokenLiteral() != "anno" {
			return nil, typeErr(nodeToken(clause, first.GetToken()), "protocol %s body clauses must be 'anno' method declarations", nameSym.Value)
		}
		spec, err := parseProtocolMethodAnno(clauseList, nameSym.Value, typeParamSet, placeholderEnv)
		if err != nil {
			return nil, err
		}
		if pendingMethodDoc != nil {
			spec.Doc = pendingMethodDoc.Text
			pendingMethodDoc = nil
		}
		if _, dup := proto.Methods[spec.Name]; dup {
			return nil, typeErr(nodeToken(clauseList, first.GetToken()), "duplicate method '%s' in protocol %s", spec.Name, nameSym.Value)
		}
		proto.MethodList = append(proto.MethodList, spec)
		proto.Methods[spec.Name] = spec
		proto.Fns[spec.Name] = ast.NewProtocolFn(nodeToken(clauseList, first.GetToken()), proto, spec)
	}
	if pendingMethodDoc != nil {
		return nil, typeErr(pendingMethodDoc.Token, "dangling doc comment at end of protocol %s", nameSym.Value)
	}
	if len(proto.MethodList) == 0 {
		return nil, typeErr(first.GetToken(), "protocol %s requires at least one method anno", nameSym.Value)
	}

	// Commit protocol into env; protocol functions are invoked via `receiver.fn` / `Protocol.fn` / `Type.fn`
	// and do not pollute the flat function scope.
	env.MarkLocalProtocol(proto)
	if err := env.Set(nameSym.Value, Binding{Kind: BindProtocol, Type: proto, Def: proto}); err != nil {
		return nil, typeErr(nameSym.GetToken(), "%v", err)
	}
	env.RegisterProtocol(proto)

	return proto, nil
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
	if _, err := EvalGenericFnType(clause.GetToken(), methodSym, rawArgs, rawReturn, rawWhere, placeholderEnv, typeParamSet); err != nil {
		return nil, err
	}

	dispatchIndices, minArity, isVariadic, err := ast.FindDispatchIndices(rawArgs, typeParamSet)
	if err != nil {
		return nil, typeErr(rawArgs.GetToken(), "protocol %s method %s: %v", protoName, methodSym.Value, err)
	}
	if len(dispatchIndices) == 0 || dispatchIndices[0] != 0 {
		return nil, typeErr(rawArgs.GetToken(), "protocol %s method %s must reference a protocol type parameter in its first argument (receiver) position", protoName, methodSym.Value)
	}

	return &ast.ProtocolMethodSpec{
		Name:            methodSym.Value,
		RawArgs:         rawArgs,
		RawReturn:       rawReturn,
		RawWhere:        rawWhere,
		DispatchIndices: dispatchIndices,
		MinArity:        minArity,
		IsVariadic:      isVariadic,
	}, nil
}
