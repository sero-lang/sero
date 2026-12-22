package evaluator

import (
	"fmt"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
	"github.com/sero-lang/sero/typechecker"
)

// evalProtocol defines a runtime *ast.Protocol and its *ast.ProtocolFn dispatchers
// in env (and module.Exports if inside a module). Called by evalRuntime in Phase 3
// after typechecker.Checker has already validated the protocol block.
func evalProtocol(first ast.Node, rest *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	pd, hasDoc := env.PopPendingDoc()
	if len(rest.Value) < 3 {
		return nil, &EvalError{
			Token:    first.GetToken(),
			ErrorMsg: "protocol requires a name, a type parameter vector, and at least one method anno",
		}
	}

	nameSym, ok := rest.Value[0].(*ast.Symbol)
	if !ok {
		return nil, &EvalError{
			Token:    rest.Value[0].GetToken(),
			ErrorMsg: fmt.Sprintf("expected a symbol for protocol name, got %T", rest.Value[0]),
		}
	}
	if !ast.IsUppercaseIdent(nameSym.Value) {
		return nil, &EvalError{
			Token:    nameSym.GetToken(),
			ErrorMsg: fmt.Sprintf("protocol name '%s' must start with an uppercase letter", nameSym.Value),
		}
	}
	if _, exists := env.GetLocal(nameSym.Value); exists {
		return nil, &EvalError{
			Token:    nameSym.GetToken(),
			ErrorMsg: fmt.Sprintf("redefinition of '%s'", nameSym.Value),
		}
	}

	paramsVec, ok := rest.Value[1].(*ast.Vector)
	if !ok || len(paramsVec.Value) == 0 {
		return nil, &EvalError{
			Token:    rest.Value[1].GetToken(),
			ErrorMsg: fmt.Sprintf("protocol %s requires a non-empty vector of type parameters", nameSym.Value),
		}
	}

	typeParams := make([]*ast.Symbol, 0, len(paramsVec.Value))
	typeParamSet := make(map[string]bool, len(paramsVec.Value))
	placeholderEnv := ast.ExtendEnvironment(env)
	for _, p := range paramsVec.Value {
		sym, ok := p.(*ast.Symbol)
		if !ok {
			return nil, &EvalError{
				Token:    p.GetToken(),
				ErrorMsg: fmt.Sprintf("expected a symbol in protocol type parameters, got %T", p),
			}
		}
		if !ast.IsLowercaseIdent(sym.Value) {
			return nil, &EvalError{
				Token:    sym.GetToken(),
				ErrorMsg: fmt.Sprintf("protocol type parameter '%s' must start with a lowercase letter", sym.Value),
			}
		}
		if typeParamSet[sym.Value] {
			return nil, &EvalError{
				Token:    sym.GetToken(),
				ErrorMsg: fmt.Sprintf("duplicate type parameter '%s' in protocol %s", sym.Value, nameSym.Value),
			}
		}
		typeParamSet[sym.Value] = true
		typeParams = append(typeParams, sym)
		placeholderEnv.Unset(sym.Value)
		placeholderEnv.Set(sym.Value, &ast.TypeVar{Token: sym.GetToken(), Name: sym.Value})
	}

	var protoDoc string
	if hasDoc {
		protoDoc = pd.Text
	}
	pkgID, modKey := currentDefIdentity(module)
	proto := &ast.Protocol{
		Token:        first.GetToken(),
		Name:         nameSym,
		Doc:          protoDoc,
		PackageID:    pkgID,
		ModuleKey:    modKey,
		TypeParams:   typeParams,
		Methods:      make(map[string]*ast.ProtocolMethodSpec),
		Fns:          make(map[string]*ast.ProtocolFn),
		ExactTypes:   make(map[string]bool),
		ImplTypeKeys: make(map[string]bool),
	}

	bodyClauses := rest.Value[2:]
	for len(bodyClauses) > 0 {
		whereList, isWhere := typechecker.IsWhereClause(bodyClauses[0])
		if !isWhere {
			break
		}
		superConstraints, err := typechecker.ParseWhereClause(whereList, typechecker.FromEnvDirect(placeholderEnv))
		if err != nil {
			return nil, err
		}
		proto.SuperConstraints = append(proto.SuperConstraints, superConstraints...)
		bodyClauses = bodyClauses[1:]
	}
	if len(bodyClauses) == 0 {
		return nil, &EvalError{
			Token:    first.GetToken(),
			ErrorMsg: fmt.Sprintf("protocol %s requires at least one method anno", nameSym.Value),
		}
	}

	var pendingMethodDoc string
	var hasPendingMethodDoc bool
	for _, clause := range bodyClauses {
		if dl, isDoc := typechecker.IsDocForm(clause); isDoc {
			docText, _, err := typechecker.ParseDocForm(dl)
			if err != nil {
				return nil, err
			}
			pendingMethodDoc = docText
			hasPendingMethodDoc = true
			continue
		}
		clauseList, ok := clause.(*ast.List)
		if !ok || len(clauseList.Value) == 0 {
			return nil, &EvalError{
				Token:    clause.GetToken(),
				ErrorMsg: fmt.Sprintf("protocol %s body clauses must be 'anno' or default 'defn' method declarations", nameSym.Value),
			}
		}
		switch ast.Car(clauseList).TokenLiteral() {
		case "anno":
			spec, err := parseRuntimeProtocolMethodAnno(clauseList, nameSym.Value, typeParamSet, placeholderEnv)
			if err != nil {
				return nil, err
			}
			if hasPendingMethodDoc {
				spec.Doc = pendingMethodDoc
				pendingMethodDoc = ""
				hasPendingMethodDoc = false
			}
			if _, dup := proto.Methods[spec.Name]; dup {
				return nil, &EvalError{
					Token:    clauseList.GetToken(),
					ErrorMsg: fmt.Sprintf("duplicate method '%s' in protocol %s", spec.Name, nameSym.Value),
				}
			}
			proto.MethodList = append(proto.MethodList, spec)
			proto.Methods[spec.Name] = spec
			proto.Fns[spec.Name] = ast.NewProtocolFn(clauseList.GetToken(), proto, spec)

		case "defn":
			if len(clauseList.Value) < 4 {
				return nil, &EvalError{
					Token:    clauseList.GetToken(),
					ErrorMsg: fmt.Sprintf("protocol %s default defn requires (defn name [args...] body...)", nameSym.Value),
				}
			}
			fnRest := ast.Cdr(clauseList)
			methodSym, ok := fnRest.Value[0].(*ast.Symbol)
			if !ok {
				return nil, &EvalError{
					Token:    fnRest.Value[0].GetToken(),
					ErrorMsg: fmt.Sprintf("expected a symbol for default method name in protocol %s, got %T", nameSym.Value, fnRest.Value[0]),
				}
			}
			spec, exists := proto.Methods[methodSym.Value]
			if !exists {
				return nil, &EvalError{
					Token:    methodSym.GetToken(),
					ErrorMsg: fmt.Sprintf("default method '%s' must follow its 'anno' declaration in protocol %s", methodSym.Value, nameSym.Value),
				}
			}
			if hasPendingMethodDoc {
				spec.Doc = pendingMethodDoc
				pendingMethodDoc = ""
				hasPendingMethodDoc = false
			}
			argsNode := fnRest.Value[1]
			paramPats, normArgs, hasSpread, err := ast.ParseParamPatterns(argsNode, nil)
			if err != nil {
				return nil, &EvalError{
					Token:    argsNode.GetToken(),
					ErrorMsg: fmt.Sprintf("protocol %s.%s: %v", nameSym.Value, methodSym.Value, err),
				}
			}
			defaultBody := ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, ast.Cdr(ast.Cdr(fnRest)))
			spec.DefaultFn = &ast.Fn{
				Token:            clauseList.GetToken(),
				Name:             methodSym.Value,
				Doc:              spec.Doc,
				Args:             argsNode,
				Body:             defaultBody,
				Env:              env,
				ParamPats:        paramPats,
				NormArgs:         normArgs,
				HasSpread:        hasSpread,
				BodyImmutableEnv: !exprMutatesEnv(defaultBody),
			}

		default:
			return nil, &EvalError{
				Token:    clause.GetToken(),
				ErrorMsg: fmt.Sprintf("protocol %s body clauses must be 'anno' or default 'defn' method declarations", nameSym.Value),
			}
		}
	}

	if _, err := env.Set(nameSym.Value, proto); err != nil {
		return nil, &EvalError{Token: nameSym.GetToken(), ErrorMsg: err.Error()}
	}
	env.RegisterProtocol(proto)
	if module != nil {
		module.Exports[nameSym.Value] = proto
		module.RegisterProtocol(proto)
		if hasDoc {
			module.SetDoc(nameSym.Value, proto.Doc)
		}
	}

	return proto, nil
}

func parseRuntimeProtocolMethodAnno(clause *ast.List, protoName string, typeParamSet map[string]bool, placeholderEnv *ast.Environment) (*ast.ProtocolMethodSpec, error) {
	sigParts := ast.Cdr(clause).Value
	var rawWhere *ast.List
	if len(sigParts) >= 3 {
		if wl, ok := typechecker.IsWhereClause(sigParts[len(sigParts)-1]); ok {
			rawWhere = wl
			sigParts = sigParts[:len(sigParts)-1]
		}
	}
	if len(sigParts) < 2 || len(sigParts) > 3 {
		return nil, &EvalError{
			Token:    clause.GetToken(),
			ErrorMsg: "protocol method anno requires (anno name [ArgTypes] ReturnType) or (anno name (Fn [ArgTypes] ReturnType))",
		}
	}
	methodSym, ok := sigParts[0].(*ast.Symbol)
	if !ok {
		return nil, &EvalError{
			Token:    sigParts[0].GetToken(),
			ErrorMsg: fmt.Sprintf("expected a symbol for protocol method name, got %T", sigParts[0]),
		}
	}

	var rawArgs *ast.Vector
	var rawReturn ast.Node
	if len(sigParts) == 3 {
		argsVec, ok := sigParts[1].(*ast.Vector)
		if !ok {
			return nil, &EvalError{
				Token:    sigParts[1].GetToken(),
				ErrorMsg: fmt.Sprintf("expected a vector of argument types in protocol method anno, got %T", sigParts[1]),
			}
		}
		rawArgs = argsVec
		rawReturn = sigParts[2]
	} else {
		fnList, ok := sigParts[1].(*ast.List)
		if !ok || len(fnList.Value) != 3 || ast.Car(fnList).TokenLiteral() != "Fn" {
			return nil, &EvalError{
				Token:    sigParts[1].GetToken(),
				ErrorMsg: "2-arg protocol method anno requires (Fn [ArgTypes] ReturnType)",
			}
		}
		argsVec, ok := fnList.Value[1].(*ast.Vector)
		if !ok {
			return nil, &EvalError{
				Token:    fnList.Value[1].GetToken(),
				ErrorMsg: fmt.Sprintf("expected a vector of argument types in Fn, got %T", fnList.Value[1]),
			}
		}
		rawArgs = argsVec
		rawReturn = fnList.Value[2]
	}

	dispatchIndices, minArity, isVariadic, err := ast.FindDispatchIndices(rawArgs, typeParamSet)
	if err != nil {
		return nil, &EvalError{
			Token:    rawArgs.GetToken(),
			ErrorMsg: fmt.Sprintf("protocol %s method %s: %v", protoName, methodSym.Value, err),
		}
	}
	if len(dispatchIndices) == 0 {
		if len(typeParamSet) != 1 {
			return nil, &EvalError{
				Token:    rawArgs.GetToken(),
				ErrorMsg: fmt.Sprintf("protocol %s method %s: associated (receiver-less) protocol methods are only supported on 1-parameter protocols", protoName, methodSym.Value),
			}
		}
	} else if dispatchIndices[0] != 0 {
		return nil, &EvalError{
			Token:    rawArgs.GetToken(),
			ErrorMsg: fmt.Sprintf("protocol %s method %s must reference a protocol type parameter in its first argument (receiver) position", protoName, methodSym.Value),
		}
	}

	templateSig, _ := typechecker.EvalGenericFnType(clause.GetToken(), methodSym, rawArgs, rawReturn, rawWhere, typechecker.FromEnvDirect(placeholderEnv), typeParamSet)

	return &ast.ProtocolMethodSpec{
		Name:            methodSym.Value,
		RawArgs:         rawArgs,
		RawReturn:       rawReturn,
		RawWhere:        rawWhere,
		TemplateSig:     templateSig,
		DispatchIndices: dispatchIndices,
		MinArity:        minArity,
		IsVariadic:      isVariadic,
	}, nil
}

// evalImpl registers runtime function implementations for either a protocol
// (`impl Proto Type`) or a nominal type (`impl Type`, delegated to
// evalInherentImpl). Called by evalRuntime in Phase 3 after coherence & type checks pass.
func evalImpl(first ast.Node, rest *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	if len(rest.Value) < 2 {
		return nil, &EvalError{
			Token:    first.GetToken(),
			ErrorMsg: "impl requires a protocol or nominal type target and function definitions",
		}
	}

	// Route inherent `impl Type` / `impl (Box t)` blocks when the head is not a *ast.Protocol.
	var proto *ast.Protocol
	if raw, found, err := resolveRuntimeNamed(rest.Value[0], env); err != nil {
		return nil, err
	} else if found {
		if p, isProto := raw.(*ast.Protocol); isProto {
			proto = p
		}
	}
	if proto == nil {
		return evalInherentImpl(first, rest, env)
	}
	// Never mutate a cached imported module's *ast.Protocol in place; operate on
	// env's isolated protocol instance (which merges cleanly across importers).
	proto = ensureLocalRuntimeProtocol(env, proto)

	hdr, err := typechecker.ParseImplHeader(first, rest, proto, typechecker.FromEnvDirect(env))
	if err != nil {
		return nil, err
	}
	allHaveDefaults := true
	for _, spec := range proto.MethodList {
		if !spec.HasDefault() {
			allHaveDefaults = false
			break
		}
	}
	if len(hdr.MethodClauses) == 0 && !allHaveDefaults {
		return nil, &EvalError{
			Token:    first.GetToken(),
			ErrorMsg: fmt.Sprintf("impl %s requires function definitions", proto.Name.Value),
		}
	}

	type stagedMethod struct {
		pf   *ast.ProtocolFn
		impl *ast.ProtocolImpl
		tok  *tokens.Token
	}

	seen := make(map[string]bool, len(proto.MethodList))
	staged := make([]stagedMethod, 0, len(proto.MethodList))
	var pendingFnDoc string
	var hasPendingFnDoc bool

	for _, clause := range hdr.MethodClauses {
		if dl, isDoc := typechecker.IsDocForm(clause); isDoc {
			docText, _, err := typechecker.ParseDocForm(dl)
			if err != nil {
				return nil, err
			}
			pendingFnDoc = docText
			hasPendingFnDoc = true
			continue
		}
		clauseList, ok := clause.(*ast.List)
		if !ok || len(clauseList.Value) < 4 || ast.Car(clauseList).TokenLiteral() != "defn" {
			return nil, &EvalError{
				Token:    clause.GetToken(),
				ErrorMsg: fmt.Sprintf("impl %s clauses must be (defn name [args...] body...)", proto.Name.Value),
			}
		}
		fnRest := ast.Cdr(clauseList)
		methodSym, ok := fnRest.Value[0].(*ast.Symbol)
		if !ok {
			return nil, &EvalError{
				Token:    fnRest.Value[0].GetToken(),
				ErrorMsg: fmt.Sprintf("expected a symbol for function name in impl, got %T", fnRest.Value[0]),
			}
		}
		if _, exists := proto.Methods[methodSym.Value]; !exists {
			return nil, &EvalError{
				Token:    methodSym.GetToken(),
				ErrorMsg: fmt.Sprintf("method '%s' is not declared in protocol %s", methodSym.Value, proto.Name.Value),
			}
		}
		if seen[methodSym.Value] {
			return nil, &EvalError{
				Token:    methodSym.GetToken(),
				ErrorMsg: fmt.Sprintf("duplicate method '%s' in impl %s", methodSym.Value, proto.Name.Value),
			}
		}
		seen[methodSym.Value] = true

		sig := hdr.CallSigs[methodSym.Value]
		argsNode := fnRest.Value[1]
		dictCount := ast.CountDictConstraints(sig.Constraints)
		paramPats, normArgs, hasSpread, err := ast.ParseLoweredParamPatterns(argsNode, sig, dictCount)
		if err != nil {
			return nil, &EvalError{
				Token:    argsNode.GetToken(),
				ErrorMsg: fmt.Sprintf("impl %s.%s: %v", proto.Name.Value, methodSym.Value, err),
			}
		}

		var fnDoc string
		if hasPendingFnDoc {
			fnDoc = pendingFnDoc
			pendingFnDoc = ""
			hasPendingFnDoc = false
		}
		fnBody := ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, ast.Cdr(ast.Cdr(fnRest)))
		fnNode := &ast.Fn{
			Token:            clauseList.GetToken(),
			Name:             methodSym.Value,
			Doc:              fnDoc,
			Args:             argsNode,
			Body:             fnBody,
			Env:              env,
			Type:             sig,
			ParamPats:        paramPats,
			NormArgs:         normArgs,
			HasSpread:        hasSpread,
			BodyImmutableEnv: !exprMutatesEnv(fnBody),
		}
		pf := proto.Fns[methodSym.Value]
		impl := pf.BuildProtocolImplForTargets(fnNode, sig, hdr.ArgTypes)
		impl.DictConstraints = ast.FilterDictConstraints(hdr.ImplConstraints)
		if pf.HasDispatchKey(impl.DispatchKey) {
			return nil, &EvalError{
				Token:    clauseList.GetToken(),
				ErrorMsg: fmt.Sprintf("duplicate implementation of protocol %s method %s", proto.Name.Value, methodSym.Value),
			}
		}
		staged = append(staged, stagedMethod{pf: pf, impl: impl, tok: clauseList.GetToken()})
	}

	var missing []string
	for _, spec := range proto.MethodList {
		if seen[spec.Name] {
			continue
		}
		if !spec.HasDefault() {
			missing = append(missing, spec.Name)
			continue
		}
		sig := hdr.CallSigs[spec.Name]
		pf := proto.Fns[spec.Name]
		impl := pf.BuildProtocolImplForTargets(spec.DefaultFn, sig, hdr.ArgTypes)
		impl.NativeFn = spec.DefaultNativeFn
		if pf.HasDispatchKey(impl.DispatchKey) {
			return nil, &EvalError{
				Token:    first.GetToken(),
				ErrorMsg: fmt.Sprintf("duplicate implementation of protocol %s method %s", proto.Name.Value, spec.Name),
			}
		}
		staged = append(staged, stagedMethod{pf: pf, impl: impl, tok: first.GetToken()})
	}
	if len(missing) > 0 {
		return nil, &EvalError{
			Token:    first.GetToken(),
			ErrorMsg: fmt.Sprintf("incomplete impl for protocol %s: missing method(s) %s", proto.Name.Value, strings.Join(missing, ", ")),
		}
	}

	// Commit all methods transactionally and link nominal receivers onto their NominalDef.
	for _, s := range staged {
		if err := s.pf.AddImpl(s.impl); err != nil {
			return nil, &EvalError{Token: s.tok, ErrorMsg: err.Error()}
		}
		if len(s.impl.DispatchTypes) > 0 {
			switch dt := s.impl.DispatchTypes[0].(type) {
			case *ast.NominalType:
				dt.Def.RegisterProtocolFn(s.pf.Name, s.pf)
			case *ast.EnumType:
				dt.Def.RegisterProtocolFn(s.pf.Name, s.pf)
			}
		}
	}
	proto.RegisterImplRule(hdr.ImplTypeParams, hdr.ArgTypes, hdr.ImplConstraints)
	env.RegisterProtocol(proto)
	if module != nil {
		module.RegisterProtocol(proto)
	}
	return ast.NilValue(), nil
}
