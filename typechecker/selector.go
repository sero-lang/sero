package typechecker

import (
	"fmt"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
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

// resolveModuleMemberDetail resolves `<module>/<member>` (e.g. `os/args`, `m/User`, `core/os/args`)
// when `<module>` is bound as a module in env, returning both the static Binding and the live
// immutable module/export value so Phase 2 can lower value references to *ast.ResolvedRef.
func resolveModuleMemberDetail(node ast.Node, env *TypeEnv) (Binding, *ast.Module, string, ast.Node, bool, error) {
	sym, isSym := node.(*ast.Symbol)
	if !isSym {
		return Binding{}, nil, "", nil, false, nil
	}
	idx := strings.LastIndexByte(sym.Value, '/')
	if idx <= 0 || idx >= len(sym.Value)-1 {
		return Binding{}, nil, "", nil, false, nil
	}
	modName := sym.Value[:idx]
	memberName := sym.Value[idx+1:]
	b, found := env.Get(modName)
	if !found || b.Kind != BindModule {
		return Binding{}, nil, "", nil, false, nil
	}
	mod := b.Def.(*ast.Module)
	exported, exists := mod.Exports[memberName]
	if !exists {
		return Binding{}, mod, memberName, nil, true, typeErr(sym.GetToken(), "module %s does not export '%s'", mod.String(), memberName)
	}
	if _, isMacro := exported.(*ast.Macro); isMacro {
		return Binding{}, mod, memberName, exported, true, typeErr(sym.GetToken(), "macro '%s' cannot be used as a value", memberName)
	}
	resolved, ok := bindingFromNodeWithState(exported, env.rootState())
	if !ok {
		return Binding{}, mod, memberName, exported, true, typeErr(sym.GetToken(), "module export '%s/%s' cannot be used here", mod.String(), memberName)
	}
	return resolved, mod, memberName, exported, true, nil
}

// ResolveModuleMemberBinding resolves `<module>/<member>` (e.g. `os/args`, `m/User`, `core/os/args`)
// when `<module>` is bound as a module in env.
// Returns (binding, true, err) if node is a module-qualified symbol, or (Binding{}, false, nil) otherwise.
func ResolveModuleMemberBinding(node ast.Node, env *TypeEnv) (Binding, bool, error) {
	b, _, _, _, isMod, err := resolveModuleMemberDetail(node, env)
	return b, isMod, err
}

// resolveNamedBinding resolves either a module-qualified symbol `mod/Name` or a plain symbol `Name`.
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

// resolveTypeOrModuleTarget checks whether target is a type, protocol, alias, module,
// or parameterized type expression (e.g. `User`, `Map`, `m/Box`, `(Map Str Int)`, `(Box Int)`).
// Returns (binding, true, nil) when target denotes a non-value target, or (Binding{}, false, nil)
// when target should be evaluated as a normal value expression (e.g. `(Box {:value 1}).show`).
func resolveTypeOrModuleTarget(target ast.Node, env *TypeEnv) (Binding, bool, error) {
	if b, found, err := resolveNamedBinding(target, env); err != nil {
		return Binding{}, true, err
	} else if found && b.Kind != BindValue {
		return b, true, nil
	}
	if l, ok := target.(*ast.List); ok && len(l.Value) >= 2 {
		b, found, err := resolveNamedBinding(l.Value[0], env)
		if err != nil {
			return Binding{}, true, err
		}
		if found && (b.Kind == BindNominalDef || b.Kind == BindEnumDef || b.Kind == BindAlias ||
			(b.Kind == BindType && (b.Type == ast.AVecType || b.Type == ast.AListType || b.Type == ast.AMapType || isUninstantiatedBuiltinGeneric(b.Type)))) {
			// For nominal constructors like `(Box {:value 1}).show` or `(Box {}).show`,
			// a value expression (or empty struct literal `{}`) must be evaluated as a value,
			// not as a type expression.
			if b.Kind == BindNominalDef {
				if len(l.Value) == 2 {
					if st, isStruct := l.Value[1].(*ast.Struct); isStruct && len(st.Entries) == 0 {
						return Binding{}, false, nil
					}
				}
				t, err := EvalTypeExpr(nil, l, env)
				if err != nil {
					return Binding{}, false, nil
				}
				node, _ := t.(ast.Node)
				return Binding{Kind: BindType, Type: t, Def: node}, true, nil
			}
			t, err := EvalTypeExpr(nil, l, env)
			if err != nil {
				return Binding{}, true, err
			}
			node, _ := t.(ast.Node)
			return Binding{Kind: BindType, Type: t, Def: node}, true, nil
		}
	}
	return Binding{}, false, nil
}

// checkDot statically evaluates and lowers a dot selector expression `(. target member)` in value position
// into either a *ast.ResolvedRef (type/protocol target) or *ast.PartialExpr (value receiver).
func (c *Checker) checkDot(form *ast.List, first ast.Node, rest *ast.List, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	if len(rest.Value) != 2 {
		return nil, nil, typeErr(first.GetToken(), "'.' selector requires a target and a member name")
	}
	memberSym, ok := rest.Value[1].(*ast.Symbol)
	if !ok {
		return nil, nil, typeErr(rest.Value[1].GetToken(), "expected a symbol for member name after '.', got %T", rest.Value[1])
	}
	dotTok := nodeToken(first, form.GetToken())

	// Case 1: Type or Protocol unbound function expression (`User.show`, `Box.get`, `(Map Str Int).empty`, `Int.=`, `Printable.show`, `m/User.show`).
	target := rest.Value[0]
	if b, found, err := resolveTypeOrModuleTarget(target, env); err != nil {
		return nil, nil, err
	} else if found && b.Kind == BindModule {
		c.observeTypeExpr(target, env)
		return nil, nil, typeErr(dotTok, "cannot use '.' on module '%s'; use '%s/%s' instead", target.String(), target.String(), memberSym.Value)
	} else if found {
		c.observeTypeExpr(target, env)
		if b.Type != nil {
			c.observeExpr(target, b.Type)
		}
		t, ref, err := c.resolveTypeFnExpr(dotTok, target, b, memberSym, env)
		if err != nil {
			return nil, nil, err
		}
		return ref, t, nil
	}

	// Case 3: Value receiver (`u.greet`, `u.show`, `1.=`).
	loweredTarget, recvType, err := c.Check(target, env)
	if err != nil {
		return nil, nil, err
	}
	if len(c.ambientFrames) > 0 {
		recvType = c.resolveAmbientType(recvType)
	}
	if ast.IsErrorType(recvType) {
		return form, ast.AErrorType, nil
	}

	// 3a. Type function on a nominal type or enum.
	if nt, ok := recvType.(*ast.NominalType); ok {
		if m, exists := env.GetNominalMethod(nt.Def, memberSym.Value); exists {
			if m.IsAssociated {
				return nil, nil, typeErr(memberSym.GetToken(), "%s.%s is an associated function; call %s.%s instead of on a value",
					nt.Def.Name.Value, memberSym.Value, nt.Def.Name.Value, memberSym.Value)
			}
			instSig := InstantiateInherentMethodSig(m, nt.TypeArgs)
			boundSig := ast.StripReceiverFnType(instSig)
			c.observeNominalMethodRef(memberSym, nt.Def, m, instSig)
			ref := buildNominalResolvedRef(dotTok, nt.Def, memberSym.Value, false, instSig, env)
			return &ast.PartialExpr{Token: dotTok, Ref: ref, Receiver: loweredTarget, Type: boundSig}, boundSig, nil
		}
	}
	if et, ok := recvType.(*ast.EnumType); ok {
		if m, exists := env.GetNominalMethod(et.Def, memberSym.Value); exists {
			if m.IsAssociated {
				return nil, nil, typeErr(memberSym.GetToken(), "%s.%s is an associated function; call %s.%s instead of on a value",
					et.Def.Name.Value, memberSym.Value, et.Def.Name.Value, memberSym.Value)
			}
			instSig := InstantiateInherentMethodSig(m, et.TypeArgs)
			boundSig := ast.StripReceiverFnType(instSig)
			c.observeNominalMethodRef(memberSym, et.Def, m, instSig)
			ref := buildNominalResolvedRef(dotTok, et.Def, memberSym.Value, false, instSig, env)
			return &ast.PartialExpr{Token: dotTok, Ref: ref, Receiver: loweredTarget, Type: boundSig}, boundSig, nil
		}
	}

	// 3a-builtin. Built-in type function (e.g. Vec: v.count, v.nth, v.assoc, v.conj).
	if tag, ok := builtinMethodTypeTag(recvType); ok {
		if m, exists := env.GetBuiltinMethod(tag, memberSym.Value); exists {
			if m.IsAssociated {
				return nil, nil, typeErr(memberSym.GetToken(), "%s.%s is an associated function; call %s.%s instead of on a value",
					tag, memberSym.Value, tag, memberSym.Value)
			}
			sig, err := c.instantiateBuiltinMethodForReceiver(dotTok, m.Sig, recvType, env)
			if err != nil {
				return nil, nil, err
			}
			boundSig := ast.StripReceiverFnType(sig)
			c.observeBuiltinMethodRef(memberSym, tag, m, sig)
			ref := buildBuiltinResolvedRef(dotTok, tag, memberSym.Value, false, sig)
			return &ast.PartialExpr{Token: dotTok, Ref: ref, Receiver: loweredTarget, Type: boundSig}, boundSig, nil
		}
	}

	// 3b. Protocol function partially applied to receiver value.
	matched, known := collectProtocolFnsForType(recvType, memberSym.Value, env)
	if len(matched) == 0 {
		if len(known) > 0 {
			return nil, nil, typeErr(memberSym.GetToken(), "%s does not implement function '%s' (protocol %s)",
				ast.TypeName(recvType), memberSym.Value, strings.Join(known, ", "))
		}
		return nil, nil, typeErr(memberSym.GetToken(), "type %s has no function '%s'", ast.TypeName(recvType), memberSym.Value)
	}
	if len(matched) > 1 {
		return nil, nil, typeErr(memberSym.GetToken(), "ambiguous function '%s' on %s (implemented by protocols %s); qualify with Protocol.%s",
			memberSym.Value, ast.TypeName(recvType), formatProtoNames(matched), memberSym.Value)
	}

	pf := matched[0]
	if pf.Spec.IsAssociated() {
		return nil, nil, typeErr(memberSym.GetToken(), "%s.%s is an associated protocol function; call %s.%s instead of on a value",
			ast.TypeName(recvType), memberSym.Value, ast.TypeName(recvType), memberSym.Value)
	}
	sig, impl, err := c.resolveBoundProtocolSig(dotTok, pf, recvType, env)
	if err != nil {
		return nil, nil, err
	}
	c.observeProtocolMethodRef(memberSym, pf.Protocol, memberSym.Value, sig)
	boundSig := ast.StripReceiverFnType(sig)
	ref := buildProtocolResolvedRef(dotTok, pf, sig, impl, isConcreteForStaticImplKey(recvType), env)
	return &ast.PartialExpr{Token: dotTok, Ref: ref, Receiver: loweredTarget, Type: boundSig}, boundSig, nil
}

func (c *Checker) resolveTypeFnExpr(dotTok *tokens.Token, target ast.Node, b Binding, memberSym *ast.Symbol, env *TypeEnv) (ast.TypeAsserter, ast.Node, error) {
	switch b.Kind {
	case BindProtocol:
		proto := env.CloneProtocol(b.Def.(*ast.Protocol))
		if merged := env.ProtocolByIdentity(proto); merged != nil {
			proto = merged
		}
		pf, exists := proto.Fns[memberSym.Value]
		if !exists {
			return nil, nil, typeErr(memberSym.GetToken(), "protocol %s has no function '%s'", proto.Name.Value, memberSym.Value)
		}
		if pf.Spec.IsAssociated() {
			return nil, nil, typeErr(memberSym.GetToken(), "associated protocol function %s.%s requires a target type, e.g. Type.%s",
				proto.Name.Value, memberSym.Value, memberSym.Value)
		}
		pft := &ast.ProtocolFnType{Fn: pf}
		c.observeProtocolMethodRef(memberSym, proto, memberSym.Value, pf.Spec.TemplateSig)
		ref := buildProtocolResolvedRef(dotTok, pf, pft, nil, false, env)
		return pft, ref, nil

	case BindNominalDef, BindEnumDef:
		host := b.Def.(ast.MethodHost)
		if m, exists := env.GetNominalMethod(host, memberSym.Value); exists {
			c.observeNominalMethodRef(memberSym, host, m, m.Sig)
			return m.Sig, buildNominalResolvedRef(dotTok, host, memberSym.Value, m.IsAssociated, m.Sig, env), nil
		}
		if host == ast.OptionDef || host == ast.ResultDef {
			if m, exists := env.GetBuiltinMethod(host.DefName().Value, memberSym.Value); exists {
				c.observeBuiltinMethodRef(memberSym, host.DefName().Value, m, m.Sig)
				return m.Sig, buildBuiltinResolvedRef(dotTok, host.DefName().Value, memberSym.Value, m.IsAssociated, m.Sig), nil
			}
		}
		rawPFs := append([]*ast.ProtocolFn(nil), env.GetNominalProtocolFns(host, memberSym.Value)...)
		for _, proto := range env.AllProtocols() {
			if pf, ok := proto.Fns[memberSym.Value]; ok {
				for _, impl := range pf.AllImpls {
					if len(impl.DispatchTypes) > 0 && methodHostOfType(impl.DispatchTypes[0]) == host {
						rawPFs = append(rawPFs, pf)
						break
					}
				}
			}
		}
		seenPF := make(map[*ast.ProtocolFn]bool, len(rawPFs))
		pfs := make([]*ast.ProtocolFn, 0, len(rawPFs))
		for _, rawPF := range rawPFs {
			pf := rawPF
			if pf != nil && pf.Protocol != nil {
				if dst := env.ProtocolByIdentity(pf.Protocol); dst != nil {
					ast.MergeBuiltinProtocolImpls(dst, pf.Protocol)
					if mapped, ok := dst.Fns[pf.Name]; ok {
						pf = mapped
					}
				} else {
					pf = env.CloneProtocolFn(pf)
				}
			} else {
				pf = env.CloneProtocolFn(pf)
			}
			if pf != nil && !seenPF[pf] {
				seenPF[pf] = true
				pfs = append(pfs, pf)
			}
		}
		hostName := host.DefName().Value
		if len(pfs) == 0 {
			return nil, nil, typeErr(memberSym.GetToken(), "type %s has no function '%s'", hostName, memberSym.Value)
		}
		if len(pfs) > 1 {
			return nil, nil, typeErr(memberSym.GetToken(), "ambiguous function '%s' on type %s (protocols %s); qualify with Protocol.%s",
				memberSym.Value, hostName, formatProtoNames(pfs), memberSym.Value)
		}
		pf := pfs[0]
		if pf.Spec.IsAssociated() {
			return nil, nil, typeErr(memberSym.GetToken(), "parameterized type %s requires type arguments to call associated protocol function '%s', e.g. (%s ...).%s",
				hostName, memberSym.Value, hostName, memberSym.Value)
		}
		if len(pf.Protocol.TypeParams) == 1 {
			var matching []*ast.ProtocolImpl
			for _, impl := range pf.AllImpls {
				if len(impl.DispatchTypes) > 0 && methodHostOfType(impl.DispatchTypes[0]) == host {
					matching = append(matching, impl)
				}
			}
			if len(matching) == 1 && matching[0].Sig != nil {
				ref := buildProtocolResolvedRef(dotTok, pf, matching[0].Sig, matching[0], true, env)
				return matching[0].Sig, ref, nil
			}
		}
		pft := &ast.ProtocolFnType{Fn: pf}
		return pft, buildProtocolResolvedRef(dotTok, pf, pft, nil, false, env), nil

	case BindType:
		targetType := b.Type
		if tv, isTV := targetType.(*ast.TypeVar); isTV {
			matched, _ := collectProtocolFnsForType(tv, memberSym.Value, env)
			var assocMatched []*ast.ProtocolFn
			for _, pf := range matched {
				if pf.Spec.IsAssociated() {
					assocMatched = append(assocMatched, pf)
				}
			}
			if len(assocMatched) == 0 {
				return nil, nil, typeErr(nodeToken(target, dotTok), "Undeclared symbol %s", tv.Name)
			}
			if len(assocMatched) > 1 {
				return nil, nil, typeErr(memberSym.GetToken(), "ambiguous function '%s' on type variable %s (protocols %s)",
					memberSym.Value, tv.Name, formatProtoNames(assocMatched))
			}
			return c.resolveAssociatedProtocolOnConstraint(dotTok, assocMatched[0], tv, env)
		}
		if et, ok := targetType.(*ast.EnumType); ok {
			if m, exists := env.GetNominalMethod(et.Def, memberSym.Value); exists {
				instSig := InstantiateInherentMethodSig(m, et.TypeArgs)
				c.observeNominalMethodRef(memberSym, et.Def, m, instSig)
				return instSig, buildNominalResolvedRef(dotTok, et.Def, memberSym.Value, m.IsAssociated, instSig, env), nil
			}
		}
		if nt, ok := targetType.(*ast.NominalType); ok {
			if m, exists := env.GetNominalMethod(nt.Def, memberSym.Value); exists {
				instSig := InstantiateInherentMethodSig(m, nt.TypeArgs)
				c.observeNominalMethodRef(memberSym, nt.Def, m, instSig)
				return instSig, buildNominalResolvedRef(dotTok, nt.Def, memberSym.Value, m.IsAssociated, instSig, env), nil
			}
		}
		if tag, ok := builtinMethodTypeTag(targetType); ok {
			if m, exists := env.GetBuiltinMethod(tag, memberSym.Value); exists {
				if targetType == ast.AVecType || targetType == ast.AListType || targetType == ast.AMapType || isUninstantiatedBuiltinGeneric(targetType) {
					c.observeBuiltinMethodRef(memberSym, tag, m, m.Sig)
					return m.Sig, buildBuiltinResolvedRef(dotTok, tag, memberSym.Value, m.IsAssociated, m.Sig), nil
				}
				var sig *ast.FnType
				var err error
				if m.IsAssociated {
					sig, err = c.instantiateBuiltinAssociatedMethodForType(dotTok, m.Sig, targetType, env)
				} else {
					sig, err = c.instantiateBuiltinMethodForReceiver(dotTok, m.Sig, targetType, env)
				}
				if err != nil {
					return nil, nil, err
				}
				c.observeBuiltinMethodRef(memberSym, tag, m, sig)
				return sig, buildBuiltinResolvedRef(dotTok, tag, memberSym.Value, m.IsAssociated, sig), nil
			}
		}
		matched, known := collectProtocolFnsForType(targetType, memberSym.Value, env)
		if len(matched) == 0 {
			if len(known) > 0 {
				return nil, nil, typeErr(memberSym.GetToken(), "%s does not implement function '%s' (protocol %s)",
					ast.TypeName(targetType), memberSym.Value, strings.Join(known, ", "))
			}
			return nil, nil, typeErr(memberSym.GetToken(), "type %s has no function '%s'", ast.TypeName(targetType), memberSym.Value)
		}
		if len(matched) > 1 {
			return nil, nil, typeErr(memberSym.GetToken(), "ambiguous function '%s' on type %s (protocols %s); qualify with Protocol.%s",
				memberSym.Value, ast.TypeName(targetType), formatProtoNames(matched), memberSym.Value)
		}
		pf := matched[0]
		c.observeProtocolMethodRef(memberSym, pf.Protocol, memberSym.Value, pf.Spec.TemplateSig)
		if pf.Spec.IsAssociated() {
			return c.resolveAssociatedProtocolFnExpr(dotTok, pf, targetType, env)
		}
		if len(pf.Spec.DispatchIndices) == 1 {
			if isBuiltinUnaryProtoFn(pf) && isUnionOrConcreteStruct(targetType) {
				if err := checkConcreteConstraint(pf.Protocol, []ast.TypeAsserter{targetType}, env); err != nil {
					return nil, nil, typeErr(dotTok, "%s: %v", pf.Name, err)
				}
				sig := &ast.FnType{
					Token:      dotTok,
					Args:       []ast.TypeAsserter{targetType},
					ReturnType: builtinUnaryReturnType(pf),
				}
				return sig, buildProtocolResolvedRef(dotTok, pf, sig, nil, false, env), nil
			}
			if impl, err := pf.ResolveStatic([]ast.TypeAsserter{targetType}); err == nil {
				ref := buildProtocolResolvedRef(dotTok, pf, impl.Sig, impl, isConcreteForStaticImplKey(targetType), env)
				return impl.Sig, ref, nil
			}
			if variants := unwrapUnionVariants(targetType); len(variants) > 0 {
				sig, err := c.resolveUnionProtocolSig(dotTok, pf, targetType, variants, env)
				if err != nil {
					return nil, nil, err
				}
				return sig, buildProtocolResolvedRef(dotTok, pf, sig, nil, false, env), nil
			}
		} else if len(pf.Protocol.TypeParams) == 1 {
			if isBuiltinBinaryProtoFn(pf) && isUnionOrConcreteStruct(targetType) {
				if err := checkConcreteConstraint(pf.Protocol, []ast.TypeAsserter{targetType}, env); err != nil {
					return nil, nil, typeErr(dotTok, "%s: %v", pf.Name, err)
				}
				sig := &ast.FnType{
					Token:      dotTok,
					Args:       []ast.TypeAsserter{targetType, targetType},
					ReturnType: builtinBinaryReturnType(pf, targetType),
				}
				return sig, buildProtocolResolvedRef(dotTok, pf, sig, nil, false, env), nil
			}
			repeated := make([]ast.TypeAsserter, len(pf.Spec.DispatchIndices))
			for i := range repeated {
				repeated[i] = targetType
			}
			if impl, err := pf.ResolveStatic(repeated); err == nil && impl.Sig != nil {
				ref := buildProtocolResolvedRef(dotTok, pf, impl.Sig, impl, isConcreteForStaticImplKey(targetType), env)
				return impl.Sig, ref, nil
			}
		}
		pft := &ast.ProtocolFnType{Fn: pf}
		return pft, buildProtocolResolvedRef(dotTok, pf, pft, nil, false, env), nil

	case BindAlias:
		al := b.Def.(*ast.TypeAlias)
		if len(al.TypeParams) > 0 || al.Resolved == nil {
			return nil, nil, typeErr(nodeToken(target, dotTok), "parameterized alias %s cannot select function '%s'", al.Name.Value, memberSym.Value)
		}
		return c.resolveTypeFnExpr(dotTok, target, Binding{Kind: BindType, Type: al.Resolved, Def: al.Resolved.(ast.Node)}, memberSym, env)

	default:
		return nil, nil, typeErr(dotTok, "cannot select '%s' on %s", memberSym.Value, target.String())
	}
}

// resolveBoundProtocolSig resolves the unbound signature (and optional single concrete impl)
// of protocol function pf when arg 0 has type recvType (used for partial application values like `def f u.describe`).
func (c *Checker) resolveBoundProtocolSig(callTok *tokens.Token, pf *ast.ProtocolFn, recvType ast.TypeAsserter, env *TypeEnv) (*ast.FnType, *ast.ProtocolImpl, error) {
	// Active constraint on a rigid TypeVar receiver.
	if ast.ContainsTypeVar(recvType) {
		dispatch := make([]ast.TypeAsserter, len(pf.Spec.DispatchIndices))
		dispatch[0] = recvType
		if sig, ok, err := c.resolveProtocolSigFromConstraintsPartial(pf, dispatch, env); err != nil {
			return nil, nil, typeErr(callTok, "%v", err)
		} else if ok {
			return sig, nil, nil
		}
	}

	// Existential 1-param protocol receiver (`x : Printable`).
	if len(pf.Protocol.TypeParams) == 1 {
		if p, ok := recvType.(*ast.Protocol); ok && p.SameIdentity(pf.Protocol) {
			if len(pf.Spec.DispatchIndices) > 1 {
				return nil, nil, typeErr(callTok,
					"%s: cannot use multi-position protocol function %s.%s on existential protocol type %s; use a constrained generic with (where (%s a)) instead",
					pf.Name, pf.Protocol.Name.Value, pf.Name, pf.Protocol.Name.Value, pf.Protocol.Name.Value)
			}
			typeEnv := env.Extend()
			protoParamSet := map[string]bool{pf.Protocol.TypeParams[0].Value: true}
			typeEnv.SetReplace(pf.Protocol.TypeParams[0].Value, Binding{Kind: BindProtocol, Type: pf.Protocol, Def: pf.Protocol})
			sig, err := EvalGenericFnType(callTok, &ast.Symbol{Value: pf.Name}, pf.Spec.RawArgs, pf.Spec.RawReturn, pf.Spec.RawWhere, typeEnv, protoParamSet)
			return sig, nil, err
		}
	}

	// Built-in unary protocol (ToStr, Hash) bound on a Union or concrete unnamed Struct:
	// verify constraint (including all variants / fields) and bind to exact recvType.
	if isBuiltinUnaryProtoFn(pf) && isUnionOrConcreteStruct(recvType) {
		if err := checkConcreteConstraint(pf.Protocol, []ast.TypeAsserter{recvType}, env); err != nil {
			return nil, nil, typeErr(callTok, "%s: %v", pf.Name, err)
		}
		return &ast.FnType{
			Token:      callTok,
			Args:       []ast.TypeAsserter{recvType},
			ReturnType: builtinUnaryReturnType(pf),
		}, nil, nil
	}

	// Direct single-dispatch static resolution.
	if len(pf.Spec.DispatchIndices) == 1 {
		if impl, err := pf.ResolveStatic([]ast.TypeAsserter{recvType}); err == nil {
			sig, err := instantiateBlanketSigForReceiver(callTok, impl.Sig, recvType, env)
			if err != nil {
				return nil, nil, err
			}
			return sig, impl, nil
		}
		// Union receiver (e.g. `val : (Union Int Str)` -> `val.show`, or recursive `Json` -> `j.to_json`).
		if variants := unwrapUnionVariants(recvType); len(variants) > 0 {
			sig, err := c.resolveUnionProtocolSig(callTok, pf, recvType, variants, env)
			if err != nil {
				return nil, nil, err
			}
			return sig, nil, nil
		}
	}

	// Built-in binary protocol (Eq, Ord) bound on a Union or concrete unnamed Struct:
	// verify constraint (including all variants / fields) and bind to exact recvType.
	if isBuiltinBinaryProtoFn(pf) && isUnionOrConcreteStruct(recvType) {
		if err := checkConcreteConstraint(pf.Protocol, []ast.TypeAsserter{recvType}, env); err != nil {
			return nil, nil, typeErr(callTok, "%s: %v", pf.Name, err)
		}
		return &ast.FnType{
			Token:      callTok,
			Args:       []ast.TypeAsserter{recvType, recvType},
			ReturnType: builtinBinaryReturnType(pf, recvType),
		}, nil, nil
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
			return nil, nil, err
		}
		return sig, matches[0], nil
	}
	if len(matches) == 0 {
		return nil, nil, typeErr(callTok, "%s: no implementation of protocol %s for %s", pf.Name, pf.Protocol.Name.Value, ast.TypeName(recvType))
	}
	return nil, nil, typeErr(callTok, "%s: ambiguous partial function for protocol %s on %s; call it with arguments directly",
		pf.Name, pf.Protocol.Name.Value, ast.TypeName(recvType))
}

func (c *Checker) resolveUnionProtocolSig(callTok *tokens.Token, pf *ast.ProtocolFn, unionType ast.TypeAsserter, variants []ast.TypeAsserter, env *TypeEnv) (*ast.FnType, error) {
	if len(pf.Protocol.TypeParams) == 1 {
		if err := checkConcreteConstraint(pf.Protocol, []ast.TypeAsserter{unionType}, env); err != nil {
			return nil, typeErr(callTok, "%s: %v", pf.Name, err)
		}
	}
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
	if firstSig == nil {
		return nil, typeErr(callTok, "%s: no implementation of protocol %s for %s", pf.Name, pf.Protocol.Name.Value, ast.TypeName(unionType))
	}
	cp := *firstSig
	cp.Args = make([]ast.TypeAsserter, len(firstSig.Args))
	copy(cp.Args, firstSig.Args)
	if len(cp.Args) > 0 {
		cp.Args[0] = unionType
	}
	cp.ReturnType = ast.CombineTypes(retTypes...)
	return &cp, nil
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

// checkDirectDotCallWithExpected checks and lowers call forms whose head is a dot selector
// `((. target member) args...)` into uniform plain calls `(<ResolvedRef> [receiver] args...)`.
func (c *Checker) checkDirectDotCallWithExpected(callForm *ast.List, callTok *tokens.Token, dotForm *ast.List, rest *ast.List, expected ast.TypeAsserter, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	target, memberSym, dotTok, _ := IsDotList(dotForm)
	outTok := callForm.Token
	if callForm.Token.Type == tokens.INDENT && len(rest.Value) == 0 {
		outTok = makeExplicitCallToken(callForm.Token)
	}

	// 1. Type or Protocol function call (`Printable.show u`, `User.greet u "hi"`, `Box.get b`, `(Map Str Int).empty`, `m/User.greet u "hi"`).
	if b, found, err := resolveTypeOrModuleTarget(target, env); err != nil {
		return nil, nil, err
	} else if found && b.Kind == BindModule {
		c.observeTypeExpr(target, env)
		return nil, nil, typeErr(dotTok, "cannot use '.' on module '%s'; use '%s/%s' instead", target.String(), target.String(), memberSym.Value)
	} else if found {
		c.observeTypeExpr(target, env)
		if b.Type != nil {
			c.observeExpr(target, b.Type)
		}
		calleeType, refNode, err := c.resolveTypeFnExpr(dotTok, target, b, memberSym, env)
		if err != nil {
			return nil, nil, err
		}
		if c.Observer != nil {
			if fnT, ok := calleeType.(*ast.FnType); ok {
				c.observeCall(CallEvent{
					CallForm:   callForm,
					CalleeName: fmt.Sprintf("%s.%s", target.String(), memberSym.Value),
					FnType:     fnT,
					Args:       rest.Value,
				})
			} else if pm, ok := calleeType.(*ast.ProtocolFnType); ok && pm.Fn != nil && pm.Fn.Spec != nil && pm.Fn.Spec.TemplateSig != nil {
				c.observeCall(CallEvent{
					CallForm:   callForm,
					CalleeName: fmt.Sprintf("%s.%s", target.String(), memberSym.Value),
					FnType:     pm.Fn.Spec.TemplateSig,
					Doc:        pm.Fn.Spec.Doc,
					Args:       rest.Value,
				})
			}
		}
		if pm, isPM := calleeType.(*ast.ProtocolFnType); isPM {
			loweredArgs, argTypes, err := c.checkCallArgsDeferringUnannotatedFns(rest.Value, env)
			if err != nil {
				return nil, nil, err
			}
			retType, impl, err := c.checkProtocolCallWithImpl(callTok, pm.Fn, loweredArgs, argTypes, env)
			if err != nil {
				return nil, nil, err
			}
			if ref, isRef := refNode.(*ast.ResolvedRef); isRef && ref != nil && impl != nil {
				ref.ExactKey = impl.ExactKey
				ref.DispatchKey = impl.DispatchKey
			}
			return makeCallList(outTok, refNode, loweredArgs), retType, nil
		}
		loweredArgs, retType, err := c.checkCallableTypeWithExpected(callTok, fmt.Sprintf("%s.%s", target.String(), memberSym.Value), calleeType, rest, expected, env)
		if err != nil {
			return nil, nil, err
		}
		if be, isBound := refNode.(*ast.BoundArgsExpr); isBound {
			allArgs := make([]ast.Node, 0, len(be.PrefixArgs)+len(loweredArgs))
			allArgs = append(allArgs, be.PrefixArgs...)
			allArgs = append(allArgs, loweredArgs...)
			return makeCallList(outTok, be.Callee, allArgs), retType, nil
		}
		return makeCallList(outTok, refNode, loweredArgs), retType, nil
	}

	// 3. Value receiver call (`u.greet "hi"`, `u.describe "tag"`, `xs.reduce 0 (fn [acc x] ...)`).
	loweredTarget, recvType, err := c.Check(target, env)
	if err != nil {
		return nil, nil, err
	}
	if len(c.ambientFrames) > 0 {
		recvType = c.resolveAmbientType(recvType)
	}
	if ast.IsErrorType(recvType) {
		for _, arg := range rest.Value {
			_, _, _ = c.Check(arg, env)
		}
		return callForm, ast.AErrorType, nil
	}

	// 3a. Type function on a nominal type or enum.
	if nt, ok := recvType.(*ast.NominalType); ok {
		if m, exists := env.GetNominalMethod(nt.Def, memberSym.Value); exists {
			if m.IsAssociated {
				return nil, nil, typeErr(memberSym.GetToken(), "%s.%s is an associated function; call %s.%s instead of on a value",
					nt.Def.Name.Value, memberSym.Value, nt.Def.Name.Value, memberSym.Value)
			}
			instSig := InstantiateInherentMethodSig(m, nt.TypeArgs)
			boundSig := ast.StripReceiverFnType(instSig)
			c.observeNominalMethodRef(memberSym, nt.Def, m, instSig)
			c.observeCall(CallEvent{
				CallForm:     callForm,
				CalleeName:   fmt.Sprintf("%s.%s", nt.Def.Name.Value, memberSym.Value),
				FnType:       boundSig,
				Doc:          m.Doc,
				Args:         rest.Value,
				IsMethodCall: true,
			})
			loweredRest, retType, err := c.checkCallableTypeWithExpected(callTok, fmt.Sprintf("%s.%s", nt.Def.Name.Value, memberSym.Value), boundSig, rest, expected, env)
			if err != nil {
				return nil, nil, err
			}
			ref := buildNominalResolvedRef(dotTok, nt.Def, memberSym.Value, false, instSig, env)
			allArgs := make([]ast.Node, 1+len(loweredRest))
			allArgs[0] = loweredTarget
			copy(allArgs[1:], loweredRest)
			return makeCallList(outTok, ref, allArgs), retType, nil
		}
	}
	if et, ok := recvType.(*ast.EnumType); ok {
		if m, exists := env.GetNominalMethod(et.Def, memberSym.Value); exists {
			if m.IsAssociated {
				return nil, nil, typeErr(memberSym.GetToken(), "%s.%s is an associated function; call %s.%s instead of on a value",
					et.Def.Name.Value, memberSym.Value, et.Def.Name.Value, memberSym.Value)
			}
			instSig := InstantiateInherentMethodSig(m, et.TypeArgs)
			boundSig := ast.StripReceiverFnType(instSig)
			c.observeNominalMethodRef(memberSym, et.Def, m, instSig)
			c.observeCall(CallEvent{
				CallForm:     callForm,
				CalleeName:   fmt.Sprintf("%s.%s", et.Def.Name.Value, memberSym.Value),
				FnType:       boundSig,
				Doc:          m.Doc,
				Args:         rest.Value,
				IsMethodCall: true,
			})
			loweredRest, retType, err := c.checkCallableTypeWithExpected(callTok, fmt.Sprintf("%s.%s", et.Def.Name.Value, memberSym.Value), boundSig, rest, expected, env)
			if err != nil {
				return nil, nil, err
			}
			ref := buildNominalResolvedRef(dotTok, et.Def, memberSym.Value, false, instSig, env)
			allArgs := make([]ast.Node, 1+len(loweredRest))
			allArgs[0] = loweredTarget
			copy(allArgs[1:], loweredRest)
			return makeCallList(outTok, ref, allArgs), retType, nil
		}
	}

	// 3a-builtin. Built-in type function call (e.g. Vec: v.count, v.nth 0, v.assoc 0 1, v.conj 4).
	if tag, ok := builtinMethodTypeTag(recvType); ok {
		if m, exists := env.GetBuiltinMethod(tag, memberSym.Value); exists {
			if m.IsAssociated {
				return nil, nil, typeErr(memberSym.GetToken(), "%s.%s is an associated function; call %s.%s instead of on a value",
					tag, memberSym.Value, tag, memberSym.Value)
			}
			c.observeBuiltinMethodRef(memberSym, tag, m, m.Sig)
			if c.Observer != nil && m.Sig != nil {
				doc := m.Doc
				if doc == "" && m.BuiltIn != nil {
					doc = m.BuiltIn.Doc
				}
				c.observeCall(CallEvent{
					CallForm:     callForm,
					CalleeName:   fmt.Sprintf("%s.%s", tag, memberSym.Value),
					FnType:       ast.StripReceiverFnType(m.Sig),
					Doc:          doc,
					Args:         rest.Value,
					IsMethodCall: true,
				})
			}
			loweredRest, restArgTypes, err := c.checkCallArgsDeferringUnannotatedFns(rest.Value, env)
			if err != nil {
				return nil, nil, err
			}
			allArgNodes := make([]ast.Node, 1+len(loweredRest))
			allArgNodes[0] = loweredTarget
			copy(allArgNodes[1:], loweredRest)

			allArgTypes := make([]ast.TypeAsserter, 1+len(restArgTypes))
			allArgTypes[0] = recvType
			copy(allArgTypes[1:], restArgTypes)

			callName := fmt.Sprintf("%s.%s", tag, memberSym.Value)
			ref := buildBuiltinResolvedRef(dotTok, tag, memberSym.Value, false, m.Sig)
			if m.Sig.IsGeneric() {
				retType, err := c.checkGenericCallWithExpected(callTok, callName, m.Sig, allArgNodes, allArgTypes, expected, env)
				if err != nil {
					return nil, nil, err
				}
				return makeCallList(outTok, ref, allArgNodes), retType, nil
			}
			resolvedArgs, err := c.fillDeferredFnArgs(m.Sig, allArgNodes, allArgTypes, env)
			if err != nil {
				return nil, nil, err
			}
			if err := c.checkCallArgs(callTok, callName, m.Sig, allArgNodes, resolvedArgs, env); err != nil {
				return nil, nil, err
			}
			return makeCallList(outTok, ref, allArgNodes), m.Sig.ReturnType, nil
		}
	}

	// 3b. Protocol function call — delegate directly to checkProtocolCallWithImpl with arg 0 prepended!
	matched, known := collectProtocolFnsForType(recvType, memberSym.Value, env)
	if len(matched) == 0 {
		if len(known) > 0 {
			return nil, nil, typeErr(memberSym.GetToken(), "%s does not implement function '%s' (protocol %s)",
				ast.TypeName(recvType), memberSym.Value, strings.Join(known, ", "))
		}
		return nil, nil, typeErr(memberSym.GetToken(), "type %s has no function '%s'", ast.TypeName(recvType), memberSym.Value)
	}
	if len(matched) > 1 {
		return nil, nil, typeErr(memberSym.GetToken(), "ambiguous function '%s' on %s (implemented by protocols %s); qualify with Protocol.%s",
			memberSym.Value, ast.TypeName(recvType), formatProtoNames(matched), memberSym.Value)
	}

	pf := matched[0]
	if pf.Spec.IsAssociated() {
		return nil, nil, typeErr(memberSym.GetToken(), "%s.%s is an associated protocol function; call %s.%s instead of on a value",
			ast.TypeName(recvType), memberSym.Value, ast.TypeName(recvType), memberSym.Value)
	}
	c.observeProtocolMethodRef(memberSym, pf.Protocol, memberSym.Value, pf.Spec.TemplateSig)
	if c.Observer != nil && pf.Spec.TemplateSig != nil {
		c.observeCall(CallEvent{
			CallForm:     callForm,
			CalleeName:   fmt.Sprintf("%s.%s", pf.Protocol.Name.Value, memberSym.Value),
			FnType:       ast.StripReceiverFnType(pf.Spec.TemplateSig),
			Doc:          pf.Spec.Doc,
			Args:         rest.Value,
			IsMethodCall: true,
		})
	}
	loweredRest, restArgTypes, err := c.checkCallArgsDeferringUnannotatedFns(rest.Value, env)
	if err != nil {
		return nil, nil, err
	}
	allArgNodes := make([]ast.Node, 1+len(loweredRest))
	allArgNodes[0] = loweredTarget
	copy(allArgNodes[1:], loweredRest)

	allArgTypes := make([]ast.TypeAsserter, 1+len(restArgTypes))
	allArgTypes[0] = recvType
	copy(allArgTypes[1:], restArgTypes)

	retType, impl, err := c.checkProtocolCallWithImpl(callTok, pf, allArgNodes, allArgTypes, env)
	if err != nil {
		return nil, nil, err
	}
	ref := buildProtocolResolvedRef(dotTok, pf, &ast.ProtocolFnType{Fn: pf}, impl, true, env)
	return makeCallList(outTok, ref, allArgNodes), retType, nil
}

func (c *Checker) checkCallableTypeWithExpected(callTok *tokens.Token, callName string, calleeType ast.TypeAsserter, rest *ast.List, expected ast.TypeAsserter, env *TypeEnv) ([]ast.Node, ast.TypeAsserter, error) {
	switch ct := calleeType.(type) {
	case *ast.FnType:
		if ct.IsGeneric() {
			loweredArgs, argTypes, err := c.checkCallArgsDeferringUnannotatedFns(rest.Value, env)
			if err != nil {
				return nil, nil, err
			}
			retType, dictArgs, err := c.checkGenericCallWithExpectedDicts(callTok, callName, ct, loweredArgs, argTypes, expected, env)
			if err != nil {
				return nil, nil, err
			}
			if len(dictArgs) > 0 {
				all := make([]ast.Node, 0, len(dictArgs)+len(loweredArgs))
				all = append(all, dictArgs...)
				all = append(all, loweredArgs...)
				return all, retType, nil
			}
			return loweredArgs, retType, nil
		}
		loweredArgs, argTypes, err := c.checkCallArgsWithExpected(ct, rest.Value, env)
		if err != nil {
			return nil, nil, err
		}
		if err := c.checkCallArgs(callTok, callName, ct, loweredArgs, argTypes, env); err != nil {
			return nil, nil, err
		}
		return loweredArgs, ct.ReturnType, nil

	case *ast.ProtocolFnType:
		loweredArgs, argTypes, err := c.checkCallArgsDeferringUnannotatedFns(rest.Value, env)
		if err != nil {
			return nil, nil, err
		}
		retType, err := c.checkProtocolCall(callTok, ct.Fn, loweredArgs, argTypes, env)
		if err != nil {
			return nil, nil, err
		}
		return loweredArgs, retType, nil

	case *ast.StructType:
		return nil, nil, typeErr(callTok, "%s is not callable; use (:field s) for field access", callName)

	case *ast.NominalType:
		if ct.Def.IsStruct {
			return nil, nil, typeErr(callTok, "%s is not callable; use (:field s) for field access", callName)
		}
		return nil, nil, typeErr(callTok, "%s is not callable", callName)

	case *ast.KeywordType:
		return nil, nil, typeErr(callTok, "struct field access requires a keyword literal (e.g. (:field s))")

	case *ast.ErrorType:
		return rest.Value, ast.AErrorType, nil

	default:
		return nil, nil, typeErr(callTok, "%s is not callable", callName)
	}
}
