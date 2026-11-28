package evaluator

import (
	"fmt"
	"strings"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
	"github.com/sero-lang/lm/typechecker"
)

func evalProtocol(first ast.Node, rest *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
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

	proto := &ast.Protocol{
		Token:        first.GetToken(),
		Name:         nameSym,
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
		superConstraints, err := parseRuntimeWhereClause(whereList, placeholderEnv)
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

	for _, clause := range bodyClauses {
		clauseList, ok := clause.(*ast.List)
		if !ok || len(clauseList.Value) == 0 || ast.Car(clauseList).TokenLiteral() != "anno" {
			return nil, &EvalError{
				Token:    clause.GetToken(),
				ErrorMsg: fmt.Sprintf("protocol %s body clauses must be 'anno' method declarations", nameSym.Value),
			}
		}
		spec, err := parseRuntimeProtocolMethodAnno(clauseList, nameSym.Value, typeParamSet)
		if err != nil {
			return nil, err
		}
		if _, dup := proto.Methods[spec.Name]; dup {
			return nil, &EvalError{
				Token:    clauseList.GetToken(),
				ErrorMsg: fmt.Sprintf("duplicate method '%s' in protocol %s", spec.Name, nameSym.Value),
			}
		}
		if _, exists := env.GetLocal(spec.Name); exists {
			return nil, &EvalError{
				Token:    clauseList.GetToken(),
				ErrorMsg: fmt.Sprintf("protocol method '%s' collides with existing binding in scope", spec.Name),
			}
		}
		proto.MethodList = append(proto.MethodList, spec)
		proto.Methods[spec.Name] = spec
		proto.Fns[spec.Name] = ast.NewProtocolFn(clauseList.GetToken(), proto, spec)
	}

	if _, err := env.Set(nameSym.Value, proto); err != nil {
		return nil, &EvalError{Token: nameSym.GetToken(), ErrorMsg: err.Error()}
	}
	if module != nil {
		module.Exports[nameSym.Value] = proto
	}
	for _, spec := range proto.MethodList {
		pf := proto.Fns[spec.Name]
		if _, err := env.Set(spec.Name, pf); err != nil {
			return nil, &EvalError{Token: pf.GetToken(), ErrorMsg: err.Error()}
		}
		if module != nil {
			module.Exports[spec.Name] = pf
		}
	}

	return proto, nil
}

func parseRuntimeProtocolMethodAnno(clause *ast.List, protoName string, typeParamSet map[string]bool) (*ast.ProtocolMethodSpec, error) {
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
		return nil, &EvalError{
			Token:    rawArgs.GetToken(),
			ErrorMsg: fmt.Sprintf("protocol %s method %s must reference at least one protocol type parameter in its argument types", protoName, methodSym.Value),
		}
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

func evalImpl(first ast.Node, rest *ast.List, env *ast.Environment) (ast.Node, error) {
	if len(rest.Value) < 2 {
		return nil, &EvalError{
			Token:    first.GetToken(),
			ErrorMsg: "impl requires a protocol name, concrete type(s), and method definitions",
		}
	}

	protoSym, ok := rest.Value[0].(*ast.Symbol)
	if !ok {
		return nil, &EvalError{
			Token:    rest.Value[0].GetToken(),
			ErrorMsg: fmt.Sprintf("expected a protocol name symbol in impl, got %T", rest.Value[0]),
		}
	}
	val, found := env.Get(protoSym.Value)
	if !found {
		return nil, &EvalError{
			Token:    protoSym.GetToken(),
			ErrorMsg: fmt.Sprintf("unknown protocol '%s'", protoSym.Value),
		}
	}
	proto, ok := val.(*ast.Protocol)
	if !ok {
		return nil, &EvalError{
			Token:    protoSym.GetToken(),
			ErrorMsg: fmt.Sprintf("'%s' is not a protocol", protoSym.Value),
		}
	}

	numParams := len(proto.TypeParams)
	if len(rest.Value) < 1+numParams+1 {
		return nil, &EvalError{
			Token:    first.GetToken(),
			ErrorMsg: fmt.Sprintf("impl %s expects %d type argument(s) and method definitions", proto.Name.Value, numParams),
		}
	}

	concreteTypes := make([]ast.TypeAsserter, numParams)
	typeEnv := ast.ExtendEnvironment(env)
	for i := 0; i < numParams; i++ {
		ct, err := EvalBuiltInType(nil, rest.Value[1+i], env, nil)
		if err != nil {
			return nil, err
		}
		concreteTypes[i] = ct
		ctNode, _ := ct.(ast.Node)
		typeEnv.Unset(proto.TypeParams[i].Value)
		typeEnv.Set(proto.TypeParams[i].Value, ctNode)
	}

	protoParamSet := make(map[string]bool, numParams)
	for _, tp := range proto.TypeParams {
		protoParamSet[tp.Value] = true
	}
	concreteSigs := make(map[string]*ast.FnType, len(proto.MethodList))
	for _, spec := range proto.MethodList {
		sig, err := evalGenericFnType(first.GetToken(), &ast.Symbol{Value: spec.Name}, spec.RawArgs, spec.RawReturn, spec.RawWhere, typeEnv, protoParamSet)
		if err != nil {
			return nil, err
		}
		concreteSigs[spec.Name] = sig
	}

	type stagedMethod struct {
		pf   *ast.ProtocolFn
		impl *ast.ProtocolImpl
		tok  *tokens.Token
	}

	seen := make(map[string]bool, len(proto.MethodList))
	staged := make([]stagedMethod, 0, len(proto.MethodList))

	for _, clause := range rest.Value[1+numParams:] {
		clauseList, ok := clause.(*ast.List)
		if !ok || len(clauseList.Value) < 4 || ast.Car(clauseList).TokenLiteral() != "defn" {
			return nil, &EvalError{
				Token:    clause.GetToken(),
				ErrorMsg: fmt.Sprintf("impl %s clauses must be (defn method [args...] body...)", proto.Name.Value),
			}
		}
		defnRest := ast.Cdr(clauseList)
		methodSym, ok := defnRest.Value[0].(*ast.Symbol)
		if !ok {
			return nil, &EvalError{
				Token:    defnRest.Value[0].GetToken(),
				ErrorMsg: fmt.Sprintf("expected a symbol for method name in impl, got %T", defnRest.Value[0]),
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

		sig := concreteSigs[methodSym.Value]
		argsNode := defnRest.Value[1]
		normArgs, hasSpread, err := ast.ParseDefnParams(argsNode, sig)
		if err != nil {
			return nil, &EvalError{
				Token:    argsNode.GetToken(),
				ErrorMsg: fmt.Sprintf("impl %s.%s: %v", proto.Name.Value, methodSym.Value, err),
			}
		}

		fnNode := &ast.Fn{
			Token:     clauseList.GetToken(),
			Name:      methodSym.Value,
			Args:      argsNode,
			Body:      ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, ast.Cdr(ast.Cdr(defnRest))),
			Type:      sig,
			NormArgs:  normArgs,
			HasSpread: hasSpread,
		}
		pf := proto.Fns[methodSym.Value]
		impl := pf.BuildProtocolImpl(fnNode, sig)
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
		if !seen[spec.Name] {
			missing = append(missing, spec.Name)
		}
	}
	if len(missing) > 0 {
		return nil, &EvalError{
			Token:    first.GetToken(),
			ErrorMsg: fmt.Sprintf("incomplete impl for protocol %s: missing method(s) %s", proto.Name.Value, strings.Join(missing, ", ")),
		}
	}

	// Commit all methods transactionally.
	for _, s := range staged {
		if err := s.pf.AddImpl(s.impl); err != nil {
			return nil, &EvalError{Token: s.tok, ErrorMsg: err.Error()}
		}
	}
	proto.RegisterImplType(concreteTypes)
	return &ast.Nil{Token: &tokens.Token{Type: tokens.NIL, Literal: tokens.NIL}, Type: ast.ANilType}, nil
}
