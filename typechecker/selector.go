package typechecker

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

// IsDotList reports whether node is a dot selector list `(. target member)`.
func IsDotList(node ast.Node) (target ast.Node, member *ast.Symbol, dotTok *tokens.Token, ok bool) {
	l, isList := node.(*ast.List)
	if !isList || len(l.Value) != 3 {
		return nil, nil, nil, false
	}
	head, isSym := l.Value[0].(*ast.Symbol)
	if !isSym || head.Value != "." {
		return nil, nil, nil, false
	}
	mem, isMem := l.Value[2].(*ast.Symbol)
	if !isMem {
		return nil, nil, nil, false
	}
	return l.Value[1], mem, nodeToken(l.Value[0], l.GetToken()), true
}

// ResolveModuleMemberBinding resolves `(. mod member)` when `mod` is bound as a module in env.
// Returns (binding, true, err) if node is a module selector, or (Binding{}, false, nil) otherwise.
func ResolveModuleMemberBinding(node ast.Node, env *TypeEnv) (Binding, bool, error) {
	target, member, _, ok := IsDotList(node)
	if !ok {
		return Binding{}, false, nil
	}
	modSym, isSym := target.(*ast.Symbol)
	if !isSym {
		return Binding{}, false, nil
	}
	b, found := env.Get(modSym.Value)
	if !found || b.Kind != BindModule {
		return Binding{}, false, nil
	}
	mod := b.Def.(*ast.Module)
	exported, exists := mod.Exports[member.Value]
	if !exists {
		return Binding{}, true, typeErr(member.GetToken(), "module %s does not export '%s'", mod.String(), member.Value)
	}
	if _, isMacro := exported.(*ast.Macro); isMacro {
		return Binding{}, true, typeErr(member.GetToken(), "macro '%s' cannot be referenced via module selector; import it with [%s]", member.Value, member.Value)
	}
	var clonedProtos map[*ast.Protocol]*ast.Protocol
	if st := env.rootState(); st != nil {
		clonedProtos = st.clonedProtos
	}
	resolved, ok := BindingFromNode(exported, clonedProtos)
	if !ok {
		return Binding{}, true, typeErr(member.GetToken(), "module export '%s.%s' cannot be used here", mod.String(), member.Value)
	}
	return resolved, true, nil
}

// resolveNamedBinding resolves either a plain symbol or a module-qualified selector `mod.Name`.
func resolveNamedBinding(node ast.Node, env *TypeEnv) (Binding, bool, error) {
	if b, isMod, err := ResolveModuleMemberBinding(node, env); isMod {
		return b, err == nil, err
	}
	if sym, ok := node.(*ast.Symbol); ok {
		b, found := env.Get(sym.Value)
		return b, found, nil
	}
	return Binding{}, false, nil
}

// ParseInherentImplTarget parses the target of an inherent `impl` block:
//   - concrete nominal type: `impl User` / `impl MyInt`
//   - generic nominal type:  `impl (Box t)` / `impl (Pair a b)`
func ParseInherentImplTarget(targetNode ast.Node, env *TypeEnv) (def *ast.NominalDef, targetType *ast.NominalType, typeParams []string, err error) {
	if b, found, rErr := resolveNamedBinding(targetNode, env); rErr != nil {
		return nil, nil, nil, rErr
	} else if found {
		switch b.Kind {
		case BindType:
			nt, ok := b.Type.(*ast.NominalType)
			if !ok {
				return nil, nil, nil, typeErr(nodeToken(targetNode, nil),
					"inherent impl requires a nominal struct or type, got %s (use a protocol to add messages to built-in types)",
					ast.TypeName(b.Type))
			}
			return nt.Def, nt, nil, nil
		case BindNominalDef:
			d := b.Def.(*ast.NominalDef)
			kind := "type"
			if d.IsStruct {
				kind = "struct"
			}
			return nil, nil, nil, typeErr(nodeToken(targetNode, nil),
				"generic %s %s in inherent impl requires type parameters, e.g. (%s %s)",
				kind, d.Name.Value, d.Name.Value, strings.Join(d.TypeParams, " "))
		case BindAlias:
			return nil, nil, nil, typeErr(nodeToken(targetNode, nil),
				"cannot define inherent impl on alias '%s'; define a nominal 'struct' or 'type' instead",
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
		if found && b.Kind == BindNominalDef {
			d := b.Def.(*ast.NominalDef)
			paramNodes := l.Value[1:]
			if len(paramNodes) != len(d.TypeParams) {
				return nil, nil, nil, typeErr(nodeToken(targetNode, nil),
					"impl (%s ...) expects %d type parameter(s), got %d", d.Name.Value, len(d.TypeParams), len(paramNodes))
			}
			seen := make(map[string]bool, len(paramNodes))
			typeParams = make([]string, len(paramNodes))
			typeArgs := make([]ast.TypeAsserter, len(paramNodes))
			for i, pn := range paramNodes {
				sym, ok := pn.(*ast.Symbol)
				if !ok || !ast.IsLowercaseIdent(sym.Value) {
					return nil, nil, nil, typeErr(nodeToken(pn, nil),
						"inherent impl (%s ...) type parameter must be a lowercase type variable", d.Name.Value)
				}
				if correct, isTypo := ast.IsBuiltinTypeTypo(sym.Value); isTypo {
					return nil, nil, nil, typeErr(sym.GetToken(),
						"invalid type parameter '%s'; did you mean built-in type '%s'?", sym.Value, correct)
				}
				if seen[sym.Value] {
					return nil, nil, nil, typeErr(sym.GetToken(),
						"duplicate type parameter '%s' in impl (%s ...)", sym.Value, d.Name.Value)
				}
				seen[sym.Value] = true
				typeParams[i] = sym.Value
				typeArgs[i] = &ast.TypeVar{Token: sym.GetToken(), Name: sym.Value}
			}
			nt := &ast.NominalType{
				Token:    nodeToken(targetNode, nil),
				Def:      d,
				TypeArgs: typeArgs,
			}
			return d, nt, typeParams, nil
		}
	}

	return nil, nil, nil, typeErr(nodeToken(targetNode, nil),
		"unknown protocol or nominal type '%s' in impl", targetNode.String())
}

// EvalInherentMethodAnno validates one `anno` clause inside an inherent `impl Type` block.
// Returns the message name symbol, bodySig (impl typeParams rigid), and callSig (impl typeParams quantified).
func EvalInherentMethodAnno(
	clause *ast.List,
	implTypeParams []string,
	targetType *ast.NominalType,
	implScopeEnv *TypeEnv,
) (nameSym *ast.Symbol, bodySig *ast.FnType, callSig *ast.FnType, err error) {
	sigParts := ast.Cdr(clause).Value
	var whereList *ast.List
	if len(sigParts) >= 3 {
		if wl, ok := IsWhereClause(sigParts[len(sigParts)-1]); ok {
			whereList = wl
			sigParts = sigParts[:len(sigParts)-1]
		}
	}
	if len(sigParts) < 2 || len(sigParts) > 3 {
		return nil, nil, nil, typeErr(nodeToken(clause, nil),
			"impl method anno requires (anno name [ReceiverType Args...] ReturnType) or (anno name (Fn [ReceiverType Args...] ReturnType))")
	}
	nameSym, ok := sigParts[0].(*ast.Symbol)
	if !ok {
		return nil, nil, nil, typeErr(sigParts[0].GetToken(), "expected a symbol for message name in anno, got %T", sigParts[0])
	}

	outerParamSet := make(map[string]bool, len(implTypeParams))
	for _, tp := range implTypeParams {
		outerParamSet[tp] = true
	}

	var argsNode ast.Node
	var retNode ast.Node
	if len(sigParts) == 3 {
		if _, ok := sigParts[1].(*ast.Vector); !ok {
			return nil, nil, nil, typeErr(sigParts[1].GetToken(), "expected a vector of argument types in anno, got %T", sigParts[1])
		}
		argsNode = sigParts[1]
		retNode = sigParts[2]
	} else {
		fnList, ok := sigParts[1].(*ast.List)
		if !ok || len(fnList.Value) != 3 || ast.Car(fnList).TokenLiteral() != "Fn" {
			return nil, nil, nil, typeErr(sigParts[1].GetToken(), "2-arg impl method anno requires (Fn [ArgTypes] ReturnType)")
		}
		argsNode = fnList.Value[1]
		retNode = fnList.Value[2]
	}

	bodySig, err = EvalGenericFnType(nodeToken(clause, nil), nameSym, argsNode, retNode, whereList, implScopeEnv, outerParamSet)
	if err != nil {
		return nil, nil, nil, err
	}
	if len(bodySig.Args) == 0 {
		return nil, nil, nil, typeErr(nodeToken(argsNode, clause.GetToken()),
			"impl %s.%s: message must take receiver %s as its first argument",
			ast.TypeName(targetType), nameSym.Value, ast.TypeName(targetType))
	}
	if _, isVar := bodySig.Args[0].(*ast.VariadicType); isVar || ast.TypeKey(bodySig.Args[0]) != ast.TypeKey(targetType) {
		return nil, nil, nil, typeErr(nodeToken(argsNode, clause.GetToken()),
			"impl %s.%s: first argument (receiver) must be %s, got %s",
			ast.TypeName(targetType), nameSym.Value, ast.TypeName(targetType), ast.TypeName(bodySig.Args[0]))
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
	return nameSym, bodySig, callSig, nil
}

type pendingInherentMethod struct {
	method  *ast.InherentMethod
	bodySig *ast.FnType
	norm    []string
	body    *ast.List
	tok     *tokens.Token
	retTok  *tokens.Token
}

func (c *Checker) checkInherentImpl(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	def, targetType, typeParams, err := ParseInherentImplTarget(rest.Value[0], env)
	if err != nil {
		return nil, err
	}
	clauses := rest.Value[1:]
	if len(clauses) == 0 {
		return nil, typeErr(first.GetToken(), "impl %s requires at least one message definition", def.Name.Value)
	}

	implScopeEnv := env
	if len(typeParams) > 0 {
		implScopeEnv = env.Extend()
		for i, tp := range typeParams {
			tv := targetType.TypeArgs[i]
			tvNode, _ := tv.(ast.Node)
			implScopeEnv.SetReplace(tp, Binding{Kind: BindType, Type: tv, Def: tvNode})
		}
	}

	type pendingAnno struct {
		bodySig *ast.FnType
		callSig *ast.FnType
		tok     *tokens.Token
	}
	annos := make(map[string]pendingAnno)
	seen := make(map[string]bool)
	var pending []*pendingInherentMethod

	for _, clause := range clauses {
		clauseList, ok := clause.(*ast.List)
		if !ok || len(clauseList.Value) == 0 {
			return nil, typeErr(nodeToken(clause, first.GetToken()),
				"impl %s clauses must be (anno ...) and (msg name [args...] body...)", def.Name.Value)
		}
		head := ast.Car(clauseList).TokenLiteral()
		switch head {
		case "anno":
			nameSym, bodySig, callSig, err := EvalInherentMethodAnno(clauseList, typeParams, targetType, implScopeEnv)
			if err != nil {
				return nil, err
			}
			if _, dup := annos[nameSym.Value]; dup {
				return nil, typeErr(nameSym.GetToken(), "duplicate unconsumed annotation for '%s' in impl %s", nameSym.Value, def.Name.Value)
			}
			if seen[nameSym.Value] {
				return nil, typeErr(nameSym.GetToken(), "duplicate message '%s' in impl %s", nameSym.Value, def.Name.Value)
			}
			if err := checkNominalMemberCollision(nameSym.GetToken(), def, nameSym.Value, env, true); err != nil {
				return nil, err
			}
			annos[nameSym.Value] = pendingAnno{bodySig: bodySig, callSig: callSig, tok: nameSym.GetToken()}

		case "msg":
			if len(clauseList.Value) < 4 {
				return nil, typeErr(nodeToken(clauseList, first.GetToken()), "impl %s msg requires (msg name [args...] body...)", def.Name.Value)
			}
			msgRest := ast.Cdr(clauseList)
			nameSym, ok := msgRest.Value[0].(*ast.Symbol)
			if !ok {
				return nil, typeErr(msgRest.Value[0].GetToken(), "expected a symbol for message name in impl, got %T", msgRest.Value[0])
			}
			pa, hasAnno := annos[nameSym.Value]
			if !hasAnno {
				return nil, typeErr(nameSym.GetToken(), "Undeclared message %s.%s, define its type first using 'anno'", def.Name.Value, nameSym.Value)
			}
			delete(annos, nameSym.Value)
			seen[nameSym.Value] = true

			argsNode := msgRest.Value[1]
			normArgs, hasSpread, err := ast.ParseDefnParams(argsNode, pa.bodySig)
			if err != nil {
				return nil, typeErr(argsNode.GetToken(), "impl %s.%s: %v", def.Name.Value, nameSym.Value, err)
			}
			bodyExprs := ast.Cdr(ast.Cdr(msgRest))
			body := ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, bodyExprs)
			clauseTok := nodeToken(clauseList, first.GetToken())
			retTok := clauseTok
			if len(bodyExprs.Value) > 0 {
				retTok = nodeToken(bodyExprs.Value[len(bodyExprs.Value)-1], clauseTok)
			}
			fnNode := &ast.Fn{
				Token:     clauseTok,
				Name:      nameSym.Value,
				Args:      argsNode,
				Body:      body,
				Type:      pa.callSig,
				NormArgs:  normArgs,
				HasSpread: hasSpread,
			}
			method := &ast.InherentMethod{
				Token:      clauseTok,
				Name:       nameSym.Value,
				TypeParams: append([]string(nil), typeParams...),
				Fn:         fnNode,
				Sig:        pa.callSig,
			}
			pending = append(pending, &pendingInherentMethod{
				method:  method,
				bodySig: pa.bodySig,
				norm:    normArgs,
				body:    body,
				tok:     clauseTok,
				retTok:  retTok,
			})

		default:
			return nil, typeErr(nodeToken(clauseList, first.GetToken()),
				"impl %s clauses must be (anno ...) and (msg name [args...] body...)", def.Name.Value)
		}
	}

	if len(annos) > 0 {
		for name, pa := range annos {
			return nil, typeErr(pa.tok, "unimplemented message annotation '%s' in impl %s", name, def.Name.Value)
		}
	}
	if len(pending) == 0 {
		return nil, typeErr(first.GetToken(), "impl %s requires at least one message definition", def.Name.Value)
	}

	snap := env.SnapshotNominalTable(def)
	for _, pm := range pending {
		env.SetNominalMethod(def, pm.method)
	}

	for _, pm := range pending {
		bodyEnv := implScopeEnv.Extend()
		bindParamsToTypeEnv(bodyEnv, pm.norm, pm.bodySig)
		if len(pm.bodySig.Constraints) > 0 {
			bodyEnv.AddConstraints(pm.bodySig.Constraints...)
		}
		bodyType, err := c.checkExprWithExpected(pm.body, pm.bodySig.ReturnType, bodyEnv)
		if err != nil {
			env.RestoreNominalTable(def, snap)
			return nil, err
		}
		if !isAssignableInEnv(bodyType, pm.bodySig.ReturnType, bodyEnv) {
			env.RestoreNominalTable(def, snap)
			return nil, typeErr(pm.retTok, "impl %s.%s: return type mismatch: expected %s, got %s",
				def.Name.Value, pm.method.Name, ast.TypeName(pm.bodySig.ReturnType), ast.TypeName(bodyType))
		}
	}

	return ast.ANilType, nil
}

func checkNominalMemberCollision(tok *tokens.Token, def *ast.NominalDef, name string, env *TypeEnv, isInherent bool) error {
	if _, hasInherent := env.GetNominalMethod(def, name); hasInherent {
		if isInherent {
			return typeErr(tok, "redefinition of message '%s' on %s", name, def.Name.Value)
		}
		return typeErr(tok, "protocol message '%s' collides with inherent message '%s' on %s", name, name, def.Name.Value)
	}
	if isInherent && len(env.GetNominalProtocolFns(def, name)) > 0 {
		return typeErr(tok, "inherent message '%s' collides with protocol message '%s' on %s", name, name, def.Name.Value)
	}
	return nil
}

// InstantiateInherentMethodSig substitutes NominalType.TypeArgs into an inherent method's
// impl-level TypeParams, keeping any method-local generic TypeParams quantified.
func InstantiateInherentMethodSig(m *ast.InherentMethod, nt *ast.NominalType) *ast.FnType {
	if m == nil || m.Sig == nil || len(m.TypeParams) == 0 || nt == nil || len(nt.TypeArgs) != len(m.TypeParams) {
		return m.Sig
	}
	subst := make(map[string]ast.TypeAsserter, len(m.TypeParams))
	boundSet := make(map[string]bool, len(m.TypeParams))
	for i, tp := range m.TypeParams {
		subst[tp] = nt.TypeArgs[i]
		boundSet[tp] = true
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

// collectProtocolFnsForType returns all candidate *ast.ProtocolFns with methodName
// that could apply to recvType, along with whether the candidate matches recvType.
func collectProtocolFnsForType(recvType ast.TypeAsserter, methodName string, env *TypeEnv) (matched []*ast.ProtocolFn, knownProtoNames []string) {
	seenPF := make(map[*ast.ProtocolFn]bool)
	var allCandidates []*ast.ProtocolFn
	builtinEq := env.BuiltinEqProtocol()
	addCandidate := func(pf *ast.ProtocolFn) {
		if pf == nil {
			return
		}
		if pf.Protocol != nil && pf.Protocol.IsBuiltinEq && builtinEq != nil {
			ast.MergeBuiltinProtocolImpls(builtinEq, pf.Protocol)
			if mapped, ok := builtinEq.Fns[pf.Name]; ok {
				pf = mapped
			}
		} else {
			pf = env.CloneProtocolFn(pf)
		}
		if !seenPF[pf] {
			seenPF[pf] = true
			allCandidates = append(allCandidates, pf)
		}
	}

	// 1. NominalDef-carried ProtocolFns (works even when the protocol itself was NOT imported!).
	collectNominalProtocolFns := func(t ast.TypeAsserter) {
		var walk func(x ast.TypeAsserter)
		walk = func(x ast.TypeAsserter) {
			switch v := x.(type) {
			case *ast.NominalType:
				for _, pf := range env.GetNominalProtocolFns(v.Def, methodName) {
					addCandidate(pf)
				}
			case *ast.Union:
				if v == ast.ExpType {
					return
				}
				for _, variant := range v.Variants {
					walk(variant)
				}
			}
		}
		walk(t)
	}
	collectNominalProtocolFns(recvType)

	// 2. All protocols visible in env (handles built-in Int/Str/List/Vec, blanket impls, etc.).
	for _, proto := range env.AllProtocols() {
		if pf, ok := proto.Fns[methodName]; ok {
			addCandidate(pf)
		}
	}

	// 3. Existential 1-param protocol directly as receiver type (`x : Printable`).
	if p, ok := recvType.(*ast.Protocol); ok {
		cp := env.CloneProtocol(p)
		if pf, exists := cp.Fns[methodName]; exists {
			addCandidate(pf)
		}
	}

	// 4. Active `where` constraints in env.
	for _, cs := range expandAllActiveConstraints(env) {
		if proto := resolveProtocolInEnv(cs, env); proto != nil {
			if pf, exists := proto.Fns[methodName]; exists {
				addCandidate(pf)
			}
		}
	}

	for _, pf := range allCandidates {
		knownProtoNames = append(knownProtoNames, pf.Protocol.Name.Value)
		if protocolFnMatchesReceiver(pf, recvType, env) {
			matched = append(matched, pf)
		}
	}
	sort.Strings(knownProtoNames)
	return matched, knownProtoNames
}

func protocolFnMatchesReceiver(pf *ast.ProtocolFn, recvType ast.TypeAsserter, env *TypeEnv) bool {
	if pf == nil || recvType == nil {
		return false
	}
	// Existential protocol receiver (`x : Printable`).
	if p, ok := recvType.(*ast.Protocol); ok && p.Name.Value == pf.Protocol.Name.Value {
		return true
	}
	// Active constraint on a rigid TypeVar (`where (Printable a)`).
	if ast.ContainsTypeVar(recvType) {
		for _, cs := range expandAllActiveConstraints(env) {
			if cs.ProtocolName != pf.Protocol.Name.Value || len(cs.Args) != len(pf.Protocol.TypeParams) {
				continue
			}
			// Check whether substituting cs.Args into Spec.RawArgs[0] matches recvType.
			typeEnv := env.Extend()
			outerSet := make(map[string]bool)
			for i, tp := range pf.Protocol.TypeParams {
				arg := cs.Args[i]
				argNode, _ := arg.(ast.Node)
				typeEnv.SetReplace(tp.Value, Binding{Kind: BindType, Type: arg, Def: argNode})
				outerSet[tp.Value] = true
				for _, tvName := range ast.CollectTypeVars(arg) {
					outerSet[tvName] = true
				}
			}
			sig, err := EvalGenericFnType(pf.GetToken(), &ast.Symbol{Value: pf.Name}, pf.Spec.RawArgs, pf.Spec.RawReturn, pf.Spec.RawWhere, typeEnv, outerSet)
			if err != nil || len(sig.Args) == 0 {
				continue
			}
			tmp := &Checker{}
			inst, freshVars := tmp.InstantiateFnType(sig)
			if err := tmp.unify(inst.Args[0], recvType, make(map[string]ast.TypeAsserter), freshVars, make(map[string]bool), env); err == nil {
				return true
			}
		}
	}
	// Built-in Eq on Unions (including Expr, Maybe, Result) and concrete unnamed Structs:
	// Unions match when all variants satisfy Eq; concrete unnamed structs match so
	// checkProtocolCall / resolveBoundProtocolSig can report field-level Eq diagnostics.
	if pf.Spec.CrossVariantFalse {
		if st, isS := recvType.(*ast.StructType); isS && st.Entries != nil {
			return true
		}
		if _, isU := recvType.(*ast.Union); isU {
			return checkConcreteConstraint(pf.Protocol, []ast.TypeAsserter{recvType}, env) == nil
		}
	}
	// Direct impl matching arg 0 (concrete, blanket, or multi-param).
	if implMatchesArg0(pf, recvType) {
		return true
	}
	// Union receiver: every variant matches some impl on pf.
	if variants := unwrapUnionVariants(recvType); len(variants) > 0 {
		for _, v := range variants {
			if !implMatchesArg0(pf, v) {
				return false
			}
		}
		return true
	}
	return false
}

func implMatchesArg0(pf *ast.ProtocolFn, t ast.TypeAsserter) bool {
	if len(pf.Spec.DispatchIndices) == 0 {
		return false
	}
	for _, impl := range pf.AllImpls {
		if len(impl.DispatchTypes) > 0 && ast.MatchesDispatchPattern(t, impl.DispatchTypes[0]) {
			return true
		}
	}
	return false
}

func formatProtoNames(pfs []*ast.ProtocolFn) string {
	names := make([]string, len(pfs))
	for i, pf := range pfs {
		names[i] = pf.Protocol.Name.Value
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// checkDot statically evaluates a dot selector expression `(. target member)` in value position.
func (c *Checker) checkDot(form *ast.List, first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	if len(rest.Value) != 2 {
		return nil, typeErr(first.GetToken(), "'.' selector requires a target and a member name")
	}
	memberSym, ok := rest.Value[1].(*ast.Symbol)
	if !ok {
		return nil, typeErr(rest.Value[1].GetToken(), "expected a symbol for member name after '.', got %T", rest.Value[1])
	}
	dotTok := nodeToken(first, form.GetToken())

	// Case 1: Module member access (`mod.fn`, `mod.val`, `mod.User`).
	if b, isMod, err := ResolveModuleMemberBinding(form, env); isMod {
		if err != nil {
			return nil, err
		}
		switch b.Kind {
		case BindValue, BindType, BindProtocol:
			return b.Type, nil
		case BindAlias:
			if b.Type != nil {
				return b.Type, nil
			}
			return nil, typeErr(memberSym.GetToken(), "'%s' cannot be used as a value", memberSym.Value)
		default:
			return nil, typeErr(memberSym.GetToken(), "'%s' cannot be used as a value", memberSym.Value)
		}
	}

	// Case 2: Type or Protocol unbound message expression (`User.show`, `Box.get`, `Int.=`, `Printable.show`).
	target := rest.Value[0]
	if b, found, err := resolveNamedBinding(target, env); err != nil {
		return nil, err
	} else if found && b.Kind != BindValue && b.Kind != BindModule {
		return c.resolveTypeMessageExpr(dotTok, target, b, memberSym, env)
	}

	// Case 3: Value receiver (`u.greet`, `u.show`, `1.=`).
	recvType, err := c.Check(target, env)
	if err != nil {
		return nil, err
	}

	// 3a. Inherent method on a nominal type.
	if nt, ok := recvType.(*ast.NominalType); ok {
		if m, exists := env.GetNominalMethod(nt.Def, memberSym.Value); exists {
			instSig := InstantiateInherentMethodSig(m, nt)
			return ast.StripReceiverFnType(instSig), nil
		}
	}

	// 3b. Protocol message bound to receiver value.
	matched, known := collectProtocolFnsForType(recvType, memberSym.Value, env)
	if len(matched) == 0 {
		if len(known) > 0 {
			return nil, typeErr(memberSym.GetToken(), "%s does not implement message '%s' (protocol %s)",
				ast.TypeName(recvType), memberSym.Value, strings.Join(known, ", "))
		}
		return nil, typeErr(memberSym.GetToken(), "type %s has no message '%s'", ast.TypeName(recvType), memberSym.Value)
	}
	if len(matched) > 1 {
		return nil, typeErr(memberSym.GetToken(), "ambiguous message '%s' on %s (implemented by protocols %s); qualify with Protocol.%s",
			memberSym.Value, ast.TypeName(recvType), formatProtoNames(matched), memberSym.Value)
	}

	pf := matched[0]
	sig, err := c.resolveBoundProtocolSig(dotTok, pf, recvType, env)
	if err != nil {
		return nil, err
	}
	return ast.StripReceiverFnType(sig), nil
}

func (c *Checker) resolveTypeMessageExpr(dotTok *tokens.Token, target ast.Node, b Binding, memberSym *ast.Symbol, env *TypeEnv) (ast.TypeAsserter, error) {
	switch b.Kind {
	case BindProtocol:
		proto := env.CloneProtocol(b.Def.(*ast.Protocol))
		pf, exists := proto.Fns[memberSym.Value]
		if !exists {
			return nil, typeErr(memberSym.GetToken(), "protocol %s has no message '%s'", proto.Name.Value, memberSym.Value)
		}
		return &ast.ProtocolMethodType{Fn: pf}, nil

	case BindNominalDef:
		def := b.Def.(*ast.NominalDef)
		if m, exists := env.GetNominalMethod(def, memberSym.Value); exists {
			return m.Sig, nil
		}
		rawPFs := env.GetNominalProtocolFns(def, memberSym.Value)
		builtinEq := env.BuiltinEqProtocol()
		seenPF := make(map[*ast.ProtocolFn]bool, len(rawPFs))
		pfs := make([]*ast.ProtocolFn, 0, len(rawPFs))
		for _, rawPF := range rawPFs {
			pf := rawPF
			if pf != nil && pf.Protocol != nil && pf.Protocol.IsBuiltinEq && builtinEq != nil {
				ast.MergeBuiltinProtocolImpls(builtinEq, pf.Protocol)
				if mapped, ok := builtinEq.Fns[pf.Name]; ok {
					pf = mapped
				}
			} else {
				pf = env.CloneProtocolFn(pf)
			}
			if pf != nil && !seenPF[pf] {
				seenPF[pf] = true
				pfs = append(pfs, pf)
			}
		}
		if len(pfs) == 0 {
			return nil, typeErr(memberSym.GetToken(), "type %s has no message '%s'", def.Name.Value, memberSym.Value)
		}
		if len(pfs) > 1 {
			return nil, typeErr(memberSym.GetToken(), "ambiguous message '%s' on type %s (protocols %s); qualify with Protocol.%s",
				memberSym.Value, def.Name.Value, formatProtoNames(pfs), memberSym.Value)
		}
		pf := pfs[0]
		if len(pf.Protocol.TypeParams) == 1 {
			var matching []*ast.ProtocolImpl
			for _, impl := range pf.AllImpls {
				if len(impl.DispatchTypes) > 0 {
					if nt, ok := impl.DispatchTypes[0].(*ast.NominalType); ok && nt.Def == def {
						matching = append(matching, impl)
					}
				}
			}
			if len(matching) == 1 && matching[0].Sig != nil {
				return matching[0].Sig, nil
			}
		}
		return &ast.ProtocolMethodType{Fn: pf}, nil

	case BindType:
		targetType := b.Type
		if nt, ok := targetType.(*ast.NominalType); ok {
			if m, exists := env.GetNominalMethod(nt.Def, memberSym.Value); exists {
				return InstantiateInherentMethodSig(m, nt), nil
			}
		}
		matched, known := collectProtocolFnsForType(targetType, memberSym.Value, env)
		if len(matched) == 0 {
			if len(known) > 0 {
				return nil, typeErr(memberSym.GetToken(), "%s does not implement message '%s' (protocol %s)",
					ast.TypeName(targetType), memberSym.Value, strings.Join(known, ", "))
			}
			return nil, typeErr(memberSym.GetToken(), "type %s has no message '%s'", ast.TypeName(targetType), memberSym.Value)
		}
		if len(matched) > 1 {
			return nil, typeErr(memberSym.GetToken(), "ambiguous message '%s' on type %s (protocols %s); qualify with Protocol.%s",
				memberSym.Value, ast.TypeName(targetType), formatProtoNames(matched), memberSym.Value)
		}
		pf := matched[0]
		if len(pf.Spec.DispatchIndices) == 1 {
			if impl, err := pf.ResolveStatic([]ast.TypeAsserter{targetType}); err == nil {
				return impl.Sig, nil
			}
		} else if len(pf.Protocol.TypeParams) == 1 {
			if pf.Spec.CrossVariantFalse && isUnionOrConcreteStruct(targetType) {
				if err := checkConcreteConstraint(pf.Protocol, []ast.TypeAsserter{targetType}, env); err != nil {
					return nil, typeErr(dotTok, "%s: %v", pf.Name, err)
				}
				return &ast.FnType{
					Token:      dotTok,
					Args:       []ast.TypeAsserter{targetType, targetType},
					ReturnType: ast.ABoolType,
				}, nil
			}
			repeated := make([]ast.TypeAsserter, len(pf.Spec.DispatchIndices))
			for i := range repeated {
				repeated[i] = targetType
			}
			if impl, err := pf.ResolveStatic(repeated); err == nil && impl.Sig != nil {
				return impl.Sig, nil
			}
		}
		return &ast.ProtocolMethodType{Fn: pf}, nil

	case BindAlias:
		al := b.Def.(*ast.TypeAlias)
		if len(al.TypeParams) > 0 || al.Resolved == nil {
			return nil, typeErr(nodeToken(target, dotTok), "parameterized alias %s cannot select message '%s'", al.Name.Value, memberSym.Value)
		}
		return c.resolveTypeMessageExpr(dotTok, target, Binding{Kind: BindType, Type: al.Resolved, Def: al.Resolved.(ast.Node)}, memberSym, env)

	default:
		return nil, typeErr(dotTok, "cannot select '%s' on %s", memberSym.Value, target.String())
	}
}

// resolveBoundProtocolSig resolves the unbound signature of protocol message pf when its
// receiver (arg 0) has type recvType (used for bound message values like `let f u.describe`).
func (c *Checker) resolveBoundProtocolSig(callTok *tokens.Token, pf *ast.ProtocolFn, recvType ast.TypeAsserter, env *TypeEnv) (*ast.FnType, error) {
	// Active constraint on a rigid TypeVar receiver.
	if ast.ContainsTypeVar(recvType) {
		dispatch := make([]ast.TypeAsserter, len(pf.Spec.DispatchIndices))
		dispatch[0] = recvType
		if sig, ok, err := c.resolveProtocolSigFromConstraintsPartial(pf, dispatch, env); err != nil {
			return nil, typeErr(callTok, "%v", err)
		} else if ok {
			return sig, nil
		}
	}

	// Existential 1-param protocol receiver (`x : Printable`).
	if len(pf.Protocol.TypeParams) == 1 {
		if p, ok := recvType.(*ast.Protocol); ok && p.Name.Value == pf.Protocol.Name.Value {
			if len(pf.Spec.DispatchIndices) > 1 {
				return nil, typeErr(callTok,
					"%s: cannot use multi-position protocol message %s.%s on existential protocol type %s; use a constrained generic with (where (%s a)) instead",
					pf.Name, pf.Protocol.Name.Value, pf.Name, pf.Protocol.Name.Value, pf.Protocol.Name.Value)
			}
			typeEnv := env.Extend()
			protoParamSet := map[string]bool{pf.Protocol.TypeParams[0].Value: true}
			typeEnv.SetReplace(pf.Protocol.TypeParams[0].Value, Binding{Kind: BindProtocol, Type: pf.Protocol, Def: pf.Protocol})
			return EvalGenericFnType(callTok, &ast.Symbol{Value: pf.Name}, pf.Spec.RawArgs, pf.Spec.RawReturn, pf.Spec.RawWhere, typeEnv, protoParamSet)
		}
	}

	// Direct single-dispatch static resolution.
	if len(pf.Spec.DispatchIndices) == 1 {
		if impl, err := pf.ResolveStatic([]ast.TypeAsserter{recvType}); err == nil {
			sig, err := instantiateBlanketSigForReceiver(callTok, impl.Sig, recvType, env)
			if err != nil {
				return nil, err
			}
			return sig, nil
		}
		// Union receiver (e.g. `val : (Union Int Str)` -> `val.show`).
		if variants := unwrapUnionVariants(recvType); len(variants) > 0 {
			var retTypes []ast.TypeAsserter
			var firstSig *ast.FnType
			for _, v := range variants {
				impl, err := pf.ResolveStatic([]ast.TypeAsserter{v})
				if err != nil {
					return nil, typeErr(callTok, "%v", err)
				}
				sig, err := instantiateBlanketSigForReceiver(callTok, impl.Sig, v, env)
				if err != nil {
					return nil, err
				}
				if firstSig == nil {
					firstSig = sig
				}
				retTypes = append(retTypes, sig.ReturnType)
			}
			if firstSig != nil {
				cp := *firstSig
				cp.ReturnType = ast.CombineTypes(retTypes...)
				return &cp, nil
			}
		}
	}

	// Built-in Eq bound on a Union (Maybe, Result, Expr) or concrete unnamed Struct:
	// verify Eq constraint (including all variants / fields) and bind to exact recvType.
	if pf.Spec.CrossVariantFalse && isUnionOrConcreteStruct(recvType) {
		if err := checkConcreteConstraint(pf.Protocol, []ast.TypeAsserter{recvType}, env); err != nil {
			return nil, typeErr(callTok, "%s: %v", pf.Name, err)
		}
		return &ast.FnType{
			Token:      callTok,
			Args:       []ast.TypeAsserter{recvType, recvType},
			ReturnType: ast.ABoolType,
		}, nil
	}

	// Multi-dispatch receiver (e.g. `1.=` where `Eq.=` dispatches on `[a a]`, or `"v".merge`):
	// find the unique impl matching arg 0 (e.g. `impl Eq Int` -> `(Fn [Int Int] Bool)`).
	var matches []*ast.ProtocolImpl
	for _, impl := range pf.AllImpls {
		if len(impl.DispatchTypes) > 0 && ast.MatchesDispatchPattern(recvType, impl.DispatchTypes[0]) {
			matches = append(matches, impl)
		}
	}
	if len(matches) == 1 {
		sig, err := instantiateBlanketSigForReceiver(callTok, matches[0].Sig, recvType, env)
		if err != nil {
			return nil, err
		}
		return sig, nil
	}
	if len(matches) == 0 {
		return nil, typeErr(callTok, "%s: no implementation of protocol %s for %s", pf.Name, pf.Protocol.Name.Value, ast.TypeName(recvType))
	}
	return nil, typeErr(callTok, "%s: ambiguous bound message for protocol %s on %s; call it with arguments directly",
		pf.Name, pf.Protocol.Name.Value, ast.TypeName(recvType))
}

// instantiateBlanketSigForReceiver specializes any impl-level TypeParams determined by recvType
// (e.g. `impl Printable (Box a)` called on `b : (Box Int)` specializes `a -> Int`).
func instantiateBlanketSigForReceiver(callTok *tokens.Token, sig *ast.FnType, recvType ast.TypeAsserter, env *TypeEnv) (*ast.FnType, error) {
	if sig == nil || !sig.IsGeneric() || len(sig.Args) == 0 {
		return sig, nil
	}
	tmp := &Checker{}
	// Alpha-rename sig's quantified type params to fresh vars so they never collide with
	// rigid outer TypeVars in recvType (e.g. impl (Box a) called on recvType (Box (List a))).
	inst, freshVars := tmp.InstantiateFnType(sig)
	subst := make(map[string]ast.TypeAsserter, len(freshVars))
	if err := tmp.unify(inst.Args[0], recvType, subst, freshVars, make(map[string]bool), env); err != nil {
		return sig, nil
	}
	resolveSubstTransitive(subst)
	if len(subst) == 0 {
		return sig, nil
	}
	remaining := make([]string, 0, len(inst.TypeParams))
	for _, tp := range inst.TypeParams {
		if _, bound := subst[tp]; !bound {
			remaining = append(remaining, tp)
		}
	}
	instArgs := make([]ast.TypeAsserter, len(inst.Args))
	for i, a := range inst.Args {
		instArgs[i] = ast.SubstituteType(a, subst)
	}
	var instConstraints []*ast.TypeConstraint
	for _, cs := range inst.Constraints {
		instCS := ast.SubstituteConstraint(cs, subst)
		allConcrete := true
		for _, a := range instCS.Args {
			if ast.ContainsTypeVar(a) {
				allConcrete = false
				break
			}
		}
		if allConcrete {
			if proto := resolveProtocolInEnv(instCS, env); proto != nil {
				if err := checkConcreteConstraint(proto, instCS.Args, env); err != nil {
					return nil, typeErr(callTok, "%v", err)
				}
				continue
			}
		}
		instConstraints = append(instConstraints, instCS)
	}
	return &ast.FnType{
		Token:       inst.Token,
		TypeParams:  remaining,
		Constraints: instConstraints,
		Args:        instArgs,
		ReturnType:  ast.SubstituteType(inst.ReturnType, subst),
	}, nil
}

// checkDirectDotCall handles call forms whose head is a dot selector `((. target member) args...)`.
func (c *Checker) checkDirectDotCall(callTok *tokens.Token, dotForm *ast.List, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	target, memberSym, dotTok, _ := IsDotList(dotForm)

	// 1. Module export call (`m.User {name "a"}`, `m.Box {value 1}`, `m.add 1 2`).
	if b, isMod, err := ResolveModuleMemberBinding(dotForm, env); isMod {
		if err != nil {
			return nil, err
		}
		switch b.Kind {
		case BindType:
			return c.checkTypeConstruction(dotTok, memberSym.Value, b.Type, rest, env)
		case BindNominalDef:
			return c.checkGenericNominalConstruction(memberSym, b.Def.(*ast.NominalDef), rest, env)
		case BindAlias:
			al := b.Def.(*ast.TypeAlias)
			if len(al.TypeParams) > 0 {
				return nil, typeErr(memberSym.GetToken(), "parameterized alias %s cannot be called as a value constructor", al.Name.Value)
			}
			return c.checkTypeConstruction(dotTok, memberSym.Value, al.Resolved, rest, env)
		case BindProtocol:
			return nil, typeErr(memberSym.GetToken(), "cannot construct protocol %s directly", memberSym.Value)
		case BindModule:
			return nil, typeErr(memberSym.GetToken(), "module %s is not callable", memberSym.Value)
		default:
			return c.checkCallableType(callTok, fmt.Sprintf("%s.%s", target.String(), memberSym.Value), b.Type, rest, env)
		}
	}

	// 2. Type or Protocol message expression call (`Printable.show u`, `User.greet u "hi"`, `Box.get b`).
	if b, found, err := resolveNamedBinding(target, env); err != nil {
		return nil, err
	} else if found && b.Kind != BindValue && b.Kind != BindModule {
		calleeType, err := c.resolveTypeMessageExpr(dotTok, target, b, memberSym, env)
		if err != nil {
			return nil, err
		}
		return c.checkCallableType(callTok, fmt.Sprintf("%s.%s", target.String(), memberSym.Value), calleeType, rest, env)
	}

	// 3. Value receiver call (`u.greet "hi"`, `u.describe "tag"`, `xs.fold 0 (fn [acc x] ...)`).
	recvType, err := c.Check(target, env)
	if err != nil {
		return nil, err
	}

	// 3a. Inherent method on a nominal type.
	if nt, ok := recvType.(*ast.NominalType); ok {
		if m, exists := env.GetNominalMethod(nt.Def, memberSym.Value); exists {
			instSig := InstantiateInherentMethodSig(m, nt)
			boundSig := ast.StripReceiverFnType(instSig)
			return c.checkCallableType(callTok, fmt.Sprintf("%s.%s", nt.Def.Name.Value, memberSym.Value), boundSig, rest, env)
		}
	}

	// 3b. Protocol message call — delegate directly to checkProtocolCall with receiver prepended at arg 0!
	matched, known := collectProtocolFnsForType(recvType, memberSym.Value, env)
	if len(matched) == 0 {
		if len(known) > 0 {
			return nil, typeErr(memberSym.GetToken(), "%s does not implement message '%s' (protocol %s)",
				ast.TypeName(recvType), memberSym.Value, strings.Join(known, ", "))
		}
		return nil, typeErr(memberSym.GetToken(), "type %s has no message '%s'", ast.TypeName(recvType), memberSym.Value)
	}
	if len(matched) > 1 {
		return nil, typeErr(memberSym.GetToken(), "ambiguous message '%s' on %s (implemented by protocols %s); qualify with Protocol.%s",
			memberSym.Value, ast.TypeName(recvType), formatProtoNames(matched), memberSym.Value)
	}

	pf := matched[0]
	restArgTypes, err := c.checkCallArgsDeferringUnannotatedFns(rest.Value, env)
	if err != nil {
		return nil, err
	}
	allArgNodes := make([]ast.Node, 1+len(rest.Value))
	allArgNodes[0] = target
	copy(allArgNodes[1:], rest.Value)

	allArgTypes := make([]ast.TypeAsserter, 1+len(restArgTypes))
	allArgTypes[0] = recvType
	copy(allArgTypes[1:], restArgTypes)

	return c.checkProtocolCall(callTok, pf, allArgNodes, allArgTypes, env)
}

func (c *Checker) checkCallableType(callTok *tokens.Token, callName string, calleeType ast.TypeAsserter, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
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
		return c.checkStructAccess(callTok, calleeType, ct, rest.Value, env)

	case *ast.NominalType:
		if ct.Def.IsStruct {
			if st, ok := ct.InstantiatedBody().(*ast.StructType); ok {
				return c.checkStructAccess(callTok, calleeType, st, rest.Value, env)
			}
		}
		return nil, typeErr(callTok, "%s is not callable", callName)

	default:
		return nil, typeErr(callTok, "%s is not callable", callName)
	}
}

// checkStructAccess validates `s :field` (get) and `s :field val` (in-place set returning s).
// Dynamic keyword keys and untyped Struct field access are rejected statically.
func (c *Checker) checkStructAccess(callTok *tokens.Token, structOwnerType ast.TypeAsserter, st *ast.StructType, argNodes []ast.Node, env *TypeEnv) (ast.TypeAsserter, error) {
	if len(argNodes) != 1 && len(argNodes) != 2 {
		return nil, typeErr(callTok, "A struct takes 1 or 2 arguments.")
	}
	keyType, err := c.Check(argNodes[0], env)
	if err != nil {
		return nil, err
	}
	if !isAssignableInEnv(keyType, ast.AKeywordType, env) {
		return nil, typeErr(nodeToken(argNodes[0], callTok), "struct field key must be a Keyword, got %s", ast.TypeName(keyType))
	}
	kw, ok := argNodes[0].(*ast.Keyword)
	if !ok {
		return nil, typeErr(nodeToken(argNodes[0], callTok), "struct %s field access requires a keyword literal (e.g. :field)", ast.TypeName(structOwnerType))
	}
	if st.Entries == nil {
		return nil, typeErr(callTok, "cannot access fields on untyped Struct; use a concrete struct type")
	}
	field, exists := st.Entries[kw.String()]
	if !exists {
		return nil, typeErr(kw.GetToken(), "field %s does not exist on %s", kw.String(), ast.TypeName(structOwnerType))
	}
	if len(argNodes) == 1 {
		return field.Type, nil
	}
	valType, err := c.checkExprWithExpected(argNodes[1], field.Type, env)
	if err != nil {
		return nil, err
	}
	if !isAssignableInEnv(valType, field.Type, env) {
		return nil, typeErr(nodeToken(argNodes[1], callTok), "field %s: expected %s, got %s",
			kw.String(), ast.TypeName(field.Type), ast.TypeName(valType))
	}
	return structOwnerType, nil
}
