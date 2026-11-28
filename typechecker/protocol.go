package typechecker

import (
	"strings"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

func (c *Checker) checkProtocol(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	if len(rest.Value) < 3 {
		return nil, typeErr(first.GetToken(), "protocol requires a name, a type parameter vector, and at least one method anno")
	}

	nameSym, ok := rest.Value[0].(*ast.Symbol)
	if !ok {
		return nil, typeErr(rest.Value[0].GetToken(), "expected a symbol for protocol name, got %T", rest.Value[0])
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
		if typeParamSet[sym.Value] {
			return nil, typeErr(sym.GetToken(), "duplicate type parameter '%s' in protocol %s", sym.Value, nameSym.Value)
		}
		typeParamSet[sym.Value] = true
		typeParams = append(typeParams, sym)
		ph := &ast.CustomType{Token: sym.GetToken(), Name: sym, Def: ast.ExpType}
		placeholderEnv.SetReplace(sym.Value, Binding{Kind: BindType, Type: ph, Def: ph})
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

	for _, clause := range rest.Value[2:] {
		clauseList, ok := clause.(*ast.List)
		if !ok || len(clauseList.Value) == 0 || ast.Car(clauseList).TokenLiteral() != "anno" {
			return nil, typeErr(clause.GetToken(), "protocol %s body clauses must be 'anno' method declarations", nameSym.Value)
		}
		spec, err := parseProtocolMethodAnno(clauseList, nameSym.Value, typeParamSet, placeholderEnv)
		if err != nil {
			return nil, err
		}
		if _, dup := proto.Methods[spec.Name]; dup {
			return nil, typeErr(clauseList.GetToken(), "duplicate method '%s' in protocol %s", spec.Name, nameSym.Value)
		}
		if _, exists := env.GetLocal(spec.Name); exists {
			return nil, typeErr(clauseList.GetToken(), "protocol method '%s' collides with existing binding in scope", spec.Name)
		}
		proto.MethodList = append(proto.MethodList, spec)
		proto.Methods[spec.Name] = spec
		proto.Fns[spec.Name] = ast.NewProtocolFn(clauseList.GetToken(), proto, spec)
	}

	// Commit protocol and all protocol methods atomically into env.
	if err := env.Set(nameSym.Value, Binding{Kind: BindProtocol, Type: proto, Def: proto}); err != nil {
		return nil, typeErr(nameSym.GetToken(), "%v", err)
	}
	for _, spec := range proto.MethodList {
		pf := proto.Fns[spec.Name]
		if err := env.Set(spec.Name, Binding{Kind: BindValue, Type: &ast.ProtocolMethodType{Fn: pf}, Def: pf}); err != nil {
			return nil, typeErr(pf.GetToken(), "%v", err)
		}
	}

	return proto, nil
}

// parseProtocolMethodAnno validates one `anno` clause inside a `protocol` block.
func parseProtocolMethodAnno(clause *ast.List, protoName string, typeParamSet map[string]bool, placeholderEnv *TypeEnv) (*ast.ProtocolMethodSpec, error) {
	rest := ast.Cdr(clause)
	if len(rest.Value) < 2 || len(rest.Value) > 3 {
		return nil, typeErr(clause.GetToken(), "protocol method anno requires (anno name [ArgTypes] ReturnType) or (anno name (Fn [ArgTypes] ReturnType))")
	}
	methodSym, ok := rest.Value[0].(*ast.Symbol)
	if !ok {
		return nil, typeErr(rest.Value[0].GetToken(), "expected a symbol for protocol method name, got %T", rest.Value[0])
	}

	var rawArgs *ast.Vector
	var rawReturn ast.Node

	if len(rest.Value) == 3 {
		argsVec, ok := rest.Value[1].(*ast.Vector)
		if !ok {
			return nil, typeErr(rest.Value[1].GetToken(), "expected a vector of argument types in protocol method anno, got %T", rest.Value[1])
		}
		rawArgs = argsVec
		rawReturn = rest.Value[2]
	} else {
		fnList, ok := rest.Value[1].(*ast.List)
		if !ok || len(fnList.Value) != 3 || ast.Car(fnList).TokenLiteral() != "Fn" {
			return nil, typeErr(rest.Value[1].GetToken(), "2-arg protocol method anno requires (Fn [ArgTypes] ReturnType)")
		}
		argsVec, ok := fnList.Value[1].(*ast.Vector)
		if !ok {
			return nil, typeErr(fnList.Value[1].GetToken(), "expected a vector of argument types in Fn, got %T", fnList.Value[1])
		}
		rawArgs = argsVec
		rawReturn = fnList.Value[2]
	}

	// Validate all non-parameter type references eagerly using placeholderEnv.
	if _, err := EvalFnType(clause.GetToken(), methodSym, rawArgs, rawReturn, placeholderEnv); err != nil {
		return nil, err
	}

	dispatchIndices, minArity, isVariadic, err := ast.FindDispatchIndices(rawArgs, typeParamSet)
	if err != nil {
		return nil, typeErr(rawArgs.GetToken(), "protocol %s method %s: %v", protoName, methodSym.Value, err)
	}
	if len(dispatchIndices) == 0 {
		return nil, typeErr(rawArgs.GetToken(), "protocol %s method %s must reference at least one protocol type parameter in its argument types", protoName, methodSym.Value)
	}

	return &ast.ProtocolMethodSpec{
		Name:            methodSym.Value,
		RawArgs:         rawArgs,
		RawReturn:       rawReturn,
		DispatchIndices: dispatchIndices,
		MinArity:        minArity,
		IsVariadic:      isVariadic,
	}, nil
}

type pendingImplMethod struct {
	spec      *ast.ProtocolMethodSpec
	pf        *ast.ProtocolFn
	impl      *ast.ProtocolImpl
	normArgs  []string
	hasSpread bool
	body      *ast.List
	tok       *tokens.Token
}

func (c *Checker) checkImpl(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	if len(rest.Value) < 2 {
		return nil, typeErr(first.GetToken(), "impl requires a protocol name, concrete type(s), and method definitions")
	}

	protoSym, ok := rest.Value[0].(*ast.Symbol)
	if !ok {
		return nil, typeErr(rest.Value[0].GetToken(), "expected a protocol name symbol in impl, got %T", rest.Value[0])
	}
	b, found := env.Get(protoSym.Value)
	if !found || b.Kind != BindProtocol {
		return nil, typeErr(protoSym.GetToken(), "unknown protocol '%s'", protoSym.Value)
	}
	proto := b.Def.(*ast.Protocol)

	numParams := len(proto.TypeParams)
	if len(rest.Value) < 1+numParams {
		return nil, typeErr(first.GetToken(), "impl %s expects %d type argument(s), got %d",
			proto.Name.Value, numParams, len(rest.Value)-1)
	}

	// Evaluate concrete type arguments and bind into typeEnv.
	concreteTypes := make([]ast.TypeAsserter, numParams)
	typeEnv := env.Extend()
	for i := 0; i < numParams; i++ {
		ct, err := EvalTypeExpr(nil, rest.Value[1+i], env)
		if err != nil {
			return nil, err
		}
		concreteTypes[i] = ct
		ctNode, _ := ct.(ast.Node)
		typeEnv.SetReplace(proto.TypeParams[i].Value, Binding{Kind: BindType, Type: ct, Def: ctNode})
	}

	methodClauses := rest.Value[1+numParams:]
	if len(methodClauses) == 0 {
		return nil, typeErr(first.GetToken(), "impl %s requires method definitions", proto.Name.Value)
	}

	// Instantiate concrete FnType for each protocol method.
	concreteSigs := make(map[string]*ast.FnType, len(proto.MethodList))
	for _, spec := range proto.MethodList {
		sig, err := EvalFnType(first.GetToken(), &ast.Symbol{Value: spec.Name}, spec.RawArgs, spec.RawReturn, typeEnv)
		if err != nil {
			return nil, err
		}
		concreteSigs[spec.Name] = sig
	}

	// Parse and validate every defn clause before registering anything.
	seen := make(map[string]bool, len(proto.MethodList))
	pending := make([]*pendingImplMethod, 0, len(methodClauses))

	for _, clause := range methodClauses {
		clauseList, ok := clause.(*ast.List)
		if !ok || len(clauseList.Value) < 4 || ast.Car(clauseList).TokenLiteral() != "defn" {
			return nil, typeErr(clause.GetToken(), "impl %s clauses must be (defn method [args...] body...)", proto.Name.Value)
		}
		defnRest := ast.Cdr(clauseList)
		methodSym, ok := defnRest.Value[0].(*ast.Symbol)
		if !ok {
			return nil, typeErr(defnRest.Value[0].GetToken(), "expected a symbol for method name in impl, got %T", defnRest.Value[0])
		}
		spec, exists := proto.Methods[methodSym.Value]
		if !exists {
			return nil, typeErr(methodSym.GetToken(), "method '%s' is not declared in protocol %s", methodSym.Value, proto.Name.Value)
		}
		if seen[methodSym.Value] {
			return nil, typeErr(methodSym.GetToken(), "duplicate method '%s' in impl %s", methodSym.Value, proto.Name.Value)
		}
		seen[methodSym.Value] = true

		sig := concreteSigs[methodSym.Value]
		argsNode := defnRest.Value[1]
		normArgs, hasSpread, err := ast.ParseDefnParams(argsNode, sig)
		if err != nil {
			return nil, typeErr(argsNode.GetToken(), "impl %s.%s: %v", proto.Name.Value, methodSym.Value, err)
		}

		pf := proto.Fns[methodSym.Value]
		body := ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, ast.Cdr(ast.Cdr(defnRest)))
		fnNode := &ast.Fn{
			Token:     clauseList.GetToken(),
			Name:      methodSym.Value,
			Args:      argsNode,
			Body:      body,
			Type:      sig,
			NormArgs:  normArgs,
			HasSpread: hasSpread,
		}
		impl := pf.BuildProtocolImpl(fnNode, sig)
		if pf.HasDispatchKey(impl.DispatchKey) {
			return nil, typeErr(clauseList.GetToken(), "duplicate implementation of protocol %s method %s for [%s]",
				proto.Name.Value, methodSym.Value, formatTypeNames(impl.DispatchTypes))
		}

		pending = append(pending, &pendingImplMethod{
			spec:      spec,
			pf:        pf,
			impl:      impl,
			normArgs:  normArgs,
			hasSpread: hasSpread,
			body:      body,
			tok:       clauseList.GetToken(),
		})
	}

	// Completeness check: every protocol method must be implemented.
	var missing []string
	for _, spec := range proto.MethodList {
		if !seen[spec.Name] {
			missing = append(missing, spec.Name)
		}
	}
	if len(missing) > 0 {
		return nil, typeErr(first.GetToken(), "incomplete impl for protocol %s: missing method(s) %s",
			proto.Name.Value, strings.Join(missing, ", "))
	}

	// Snapshot current protocol state so we can roll back cleanly if any method body fails type checking.
	rollback := proto.Clone()

	// Register provisionally so methods inside this impl can call each other recursively.
	for _, pm := range pending {
		if err := pm.pf.AddImpl(pm.impl); err != nil {
			restoreProtocol(proto, rollback)
			return nil, typeErr(pm.tok, "%v", err)
		}
	}
	proto.RegisterImplType(concreteTypes)

	// Statically type-check every method body against its instantiated concrete signature.
	for _, pm := range pending {
		bodyEnv := env.Extend()
		bindParamsToTypeEnv(bodyEnv, pm.normArgs, pm.impl.Sig)
		bodyType, err := c.Check(pm.body, bodyEnv)
		if err != nil {
			restoreProtocol(proto, rollback)
			return nil, err
		}
		if !ast.IsAssignableTo(bodyType, pm.impl.Sig.ReturnType, false) {
			restoreProtocol(proto, rollback)
			return nil, typeErr(pm.tok, "impl %s.%s: return type mismatch: expected %s, got %s",
				proto.Name.Value, pm.spec.Name, ast.TypeName(pm.impl.Sig.ReturnType), ast.TypeName(bodyType))
		}
	}

	return ast.ANilType, nil
}

func restoreProtocol(dst, snap *ast.Protocol) {
	dst.ExactTypes = snap.ExactTypes
	dst.FallbackTypes = snap.FallbackTypes
	dst.ImplTypeKeys = snap.ImplTypeKeys
	for name, snapPF := range snap.Fns {
		if dstPF, ok := dst.Fns[name]; ok {
			dstPF.ExactImpls = snapPF.ExactImpls
			dstPF.FallbackImpls = snapPF.FallbackImpls
			dstPF.ByDispatchKey = snapPF.ByDispatchKey
			dstPF.AllImpls = snapPF.AllImpls
		}
	}
}

func (c *Checker) checkProtocolCall(callTok *tokens.Token, pf *ast.ProtocolFn, argNodes []ast.Node, argTypes []ast.TypeAsserter, env *TypeEnv) (ast.TypeAsserter, error) {
	if err := pf.CheckArity(len(argTypes)); err != nil {
		return nil, typeErr(callTok, "%v", err)
	}

	dispatchArgTypes := make([]ast.TypeAsserter, len(pf.Spec.DispatchIndices))
	for i, idx := range pf.Spec.DispatchIndices {
		dispatchArgTypes[i] = argTypes[idx]
	}

	// Case A: 1-parameter protocol value (e.g. x : Printable passed to show/describe).
	if len(pf.Protocol.TypeParams) == 1 {
		hasProtocolArg := false
		for _, dt := range dispatchArgTypes {
			if p, ok := dt.(*ast.Protocol); ok && p.Name.Value == pf.Protocol.Name.Value {
				hasProtocolArg = true
				break
			}
		}
		if hasProtocolArg {
			typeEnv := env.Extend()
			typeEnv.SetReplace(pf.Protocol.TypeParams[0].Value, Binding{
				Kind: BindProtocol,
				Type: pf.Protocol,
				Def:  pf.Protocol,
			})
			abstractSig, err := EvalFnType(callTok, &ast.Symbol{Value: pf.Name}, pf.Spec.RawArgs, pf.Spec.RawReturn, typeEnv)
			if err != nil {
				return nil, err
			}
			if err := checkCallArgs(callTok, pf.Name, abstractSig, argNodes, argTypes); err != nil {
				return nil, err
			}
			return abstractSig.ReturnType, nil
		}
	}

	// Case B: Try direct static resolution first (covers concrete types AND explicit Union/Expr impls).
	if impl, err := pf.ResolveStatic(dispatchArgTypes); err == nil {
		if err := checkCallArgs(callTok, pf.Name, impl.Sig, argNodes, argTypes); err != nil {
			return nil, err
		}
		return impl.Sig.ReturnType, nil
	} else {
		// Case C: If any dispatch arg is a Union (or named Union like ExecResult), check every
		// variant combination against registered impls and combine their return types.
		expanded := expandUnionDispatchTuples(dispatchArgTypes)
		if expanded == nil {
			return nil, typeErr(callTok, "%v", err)
		}
		var retTypes []ast.TypeAsserter
		for _, tuple := range expanded {
			impl, uErr := pf.ResolveStatic(tuple)
			if uErr != nil {
				return nil, typeErr(callTok, "%v", uErr)
			}
			// Check non-dispatch arguments against this impl's signature.
			if err := checkNonDispatchArgs(callTok, pf, impl.Sig, argNodes, argTypes); err != nil {
				return nil, err
			}
			retTypes = append(retTypes, impl.Sig.ReturnType)
		}
		return ast.CombineTypes(retTypes...), nil
	}
}

func checkNonDispatchArgs(callTok *tokens.Token, pf *ast.ProtocolFn, sig *ast.FnType, argNodes []ast.Node, argTypes []ast.TypeAsserter) error {
	isDispatch := make(map[int]bool, len(pf.Spec.DispatchIndices))
	for _, idx := range pf.Spec.DispatchIndices {
		isDispatch[idx] = true
	}
	minArity, isVariadic := ast.FnArity(sig)
	for i := 0; i < len(argTypes); i++ {
		if isDispatch[i] {
			continue
		}
		var expected ast.TypeAsserter
		if i < minArity {
			expected = sig.Args[i]
		} else if isVariadic {
			expected = sig.Args[minArity].(*ast.VariadicType).ElementType
		} else {
			return typeErr(callTok, "%s: expected %d arguments, got %d", pf.Name, minArity, len(argTypes))
		}
		if !ast.IsAssignableTo(argTypes[i], expected, false) {
			return typeErr(callTok, "%s: argument %d: expected %s, got %s",
				pf.Name, i+1, ast.TypeName(expected), ast.TypeName(argTypes[i]))
		}
	}
	return nil
}

// expandUnionDispatchTuples expands any Union (or CustomType wrapping Union) in dispatchArgTypes
// into a Cartesian product of variant tuples. Returns nil if no argument is expandable as a union.
func expandUnionDispatchTuples(dispatchArgTypes []ast.TypeAsserter) [][]ast.TypeAsserter {
	hasUnion := false
	variantLists := make([][]ast.TypeAsserter, len(dispatchArgTypes))
	for i, dt := range dispatchArgTypes {
		if variants := unwrapUnionVariants(dt); len(variants) > 0 {
			hasUnion = true
			variantLists[i] = variants
		} else {
			variantLists[i] = []ast.TypeAsserter{dt}
		}
	}
	if !hasUnion {
		return nil
	}

	const maxCombinations = 64
	tuples := [][]ast.TypeAsserter{{}}
	for _, variants := range variantLists {
		var next [][]ast.TypeAsserter
		for _, prefix := range tuples {
			for _, v := range variants {
				if len(next) >= maxCombinations {
					return nil
				}
				row := make([]ast.TypeAsserter, len(prefix)+1)
				copy(row, prefix)
				row[len(prefix)] = v
				next = append(next, row)
			}
		}
		tuples = next
	}
	return tuples
}

func unwrapUnionVariants(t ast.TypeAsserter) []ast.TypeAsserter {
	if t == nil || t == ast.ExpType {
		return nil
	}
	switch v := t.(type) {
	case *ast.Union:
		return v.Variants
	case *ast.CustomType:
		if u, ok := v.Def.(*ast.Union); ok {
			return u.Variants
		}
	}
	return nil
}

func formatTypeNames(types []ast.TypeAsserter) string {
	names := make([]string, len(types))
	for i, t := range types {
		names[i] = ast.TypeName(t)
	}
	return strings.Join(names, " ")
}
