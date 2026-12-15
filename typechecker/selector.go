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

// ResolveModuleMemberBinding resolves `<module>/<member>` (e.g. `os/args`, `m/User`, `core/os/args`)
// when `<module>` is bound as a module in env.
// Returns (binding, true, err) if node is a module-qualified symbol, or (Binding{}, false, nil) otherwise.
func ResolveModuleMemberBinding(node ast.Node, env *TypeEnv) (Binding, bool, error) {
	sym, isSym := node.(*ast.Symbol)
	if !isSym {
		return Binding{}, false, nil
	}
	idx := strings.LastIndexByte(sym.Value, '/')
	if idx <= 0 || idx >= len(sym.Value)-1 {
		return Binding{}, false, nil
	}
	modName := sym.Value[:idx]
	memberName := sym.Value[idx+1:]
	b, found := env.Get(modName)
	if !found || b.Kind != BindModule {
		return Binding{}, false, nil
	}
	mod := b.Def.(*ast.Module)
	exported, exists := mod.Exports[memberName]
	if !exists {
		return Binding{}, true, typeErr(sym.GetToken(), "module %s does not export '%s'", mod.String(), memberName)
	}
	if _, isMacro := exported.(*ast.Macro); isMacro {
		return Binding{}, true, typeErr(sym.GetToken(), "macro '%s' cannot be used as a value", memberName)
	}
	resolved, ok := bindingFromNodeWithState(exported, env.rootState())
	if !ok {
		return Binding{}, true, typeErr(sym.GetToken(), "module export '%s/%s' cannot be used here", mod.String(), memberName)
	}
	return resolved, true, nil
}

func isZeroArgFnType(ft *ast.FnType) bool {
	return ft != nil && len(ft.Args) == 0
}

func isZeroArgUnboundSig(ft *ast.FnType) bool {
	return ft != nil && len(ft.Args) == 1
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

	// Case 1: Type or Protocol unbound function expression (`User.show`, `Box.get`, `(Map Str Int).empty`, `Int.=`, `Printable.show`, `m/User.show`).
	target := rest.Value[0]
	if b, found, err := resolveTypeOrModuleTarget(target, env); err != nil {
		return nil, err
	} else if found && b.Kind == BindModule {
		return nil, typeErr(dotTok, "cannot use '.' on module '%s'; use '%s/%s' instead", target.String(), target.String(), memberSym.Value)
	} else if found {
		t, dotRes, err := c.resolveTypeFnExpr(dotTok, target, b, memberSym, env)
		if err != nil {
			return nil, err
		}
		c.recordDot(form, dotRes)
		return t, nil
	}

	// Case 3: Value receiver (`u.greet`, `u.show`, `1.=`).
	recvType, err := c.Check(target, env)
	if err != nil {
		return nil, err
	}
	if len(c.ambientFrames) > 0 {
		recvType = c.resolveAmbientType(recvType)
	}

	// 3a. Type function on a nominal type or enum.
	if nt, ok := recvType.(*ast.NominalType); ok {
		if m, exists := env.GetNominalMethod(nt.Def, memberSym.Value); exists {
			if m.IsAssociated {
				return nil, typeErr(memberSym.GetToken(), "%s.%s is an associated function; call %s.%s instead of on a value",
					nt.Def.Name.Value, memberSym.Value, nt.Def.Name.Value, memberSym.Value)
			}
			instSig := InstantiateInherentMethodSig(m, nt.TypeArgs)
			boundSig := ast.StripReceiverFnType(instSig)
			c.recordDot(form, &ast.DotResolution{
				Kind:             ast.DotNominalFn,
				IsTypeTarget:     false,
				IsZeroArgPartial: isZeroArgFnType(boundSig),
				Name:             memberSym.Value,
			})
			return boundSig, nil
		}
	}
	if et, ok := recvType.(*ast.EnumType); ok {
		if m, exists := env.GetNominalMethod(et.Def, memberSym.Value); exists {
			if m.IsAssociated {
				return nil, typeErr(memberSym.GetToken(), "%s.%s is an associated function; call %s.%s instead of on a value",
					et.Def.Name.Value, memberSym.Value, et.Def.Name.Value, memberSym.Value)
			}
			instSig := InstantiateInherentMethodSig(m, et.TypeArgs)
			boundSig := ast.StripReceiverFnType(instSig)
			c.recordDot(form, &ast.DotResolution{
				Kind:             ast.DotNominalFn,
				IsTypeTarget:     false,
				IsZeroArgPartial: isZeroArgFnType(boundSig),
				Name:             memberSym.Value,
			})
			return boundSig, nil
		}
	}

	// 3a-builtin. Built-in type function (e.g. Vec: v.count, v.nth, v.assoc, v.conj).
	if tag, ok := builtinMethodTypeTag(recvType); ok {
		if m, exists := env.GetBuiltinMethod(tag, memberSym.Value); exists {
			if m.IsAssociated {
				return nil, typeErr(memberSym.GetToken(), "%s.%s is an associated function; call %s.%s instead of on a value",
					tag, memberSym.Value, tag, memberSym.Value)
			}
			sig, err := c.instantiateBuiltinMethodForReceiver(dotTok, m.Sig, recvType, env)
			if err != nil {
				return nil, err
			}
			boundSig := ast.StripReceiverFnType(sig)
			c.recordDot(form, &ast.DotResolution{
				Kind:             ast.DotBuiltinFn,
				IsTypeTarget:     false,
				IsZeroArgPartial: isZeroArgFnType(boundSig),
				Name:             memberSym.Value,
				BuiltinTag:       tag,
			})
			return boundSig, nil
		}
	}

	// 3b. Protocol function partially applied to receiver value.
	matched, known := collectProtocolFnsForType(recvType, memberSym.Value, env)
	if len(matched) == 0 {
		if len(known) > 0 {
			return nil, typeErr(memberSym.GetToken(), "%s does not implement function '%s' (protocol %s)",
				ast.TypeName(recvType), memberSym.Value, strings.Join(known, ", "))
		}
		return nil, typeErr(memberSym.GetToken(), "type %s has no function '%s'", ast.TypeName(recvType), memberSym.Value)
	}
	if len(matched) > 1 {
		return nil, typeErr(memberSym.GetToken(), "ambiguous function '%s' on %s (implemented by protocols %s); qualify with Protocol.%s",
			memberSym.Value, ast.TypeName(recvType), formatProtoNames(matched), memberSym.Value)
	}

	pf := matched[0]
	sig, impl, err := c.resolveBoundProtocolSig(dotTok, pf, recvType, env)
	if err != nil {
		return nil, err
	}
	boundSig := ast.StripReceiverFnType(sig)
	dotRes := &ast.DotResolution{
		Kind:             ast.DotProtocolFn,
		IsTypeTarget:     false,
		IsZeroArgPartial: isZeroArgFnType(boundSig),
		Name:             memberSym.Value,
		LiveProto:        env.LiveProtocol(pf.Protocol),
		ProtoName:        pf.Protocol.Name.Value,
		ProtoModuleKey:   pf.Protocol.ModuleKey,
		BuiltinProto:     pf.Protocol.BuiltinKind(),
	}
	if impl != nil && isConcreteForStaticImplKey(recvType) {
		dotRes.ExactKey = impl.ExactKey
		dotRes.DispatchKey = impl.DispatchKey
	}
	c.recordDot(form, dotRes)
	return boundSig, nil
}

func (c *Checker) resolveTypeFnExpr(dotTok *tokens.Token, target ast.Node, b Binding, memberSym *ast.Symbol, env *TypeEnv) (ast.TypeAsserter, *ast.DotResolution, error) {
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
		return &ast.ProtocolFnType{Fn: pf}, &ast.DotResolution{
			Kind:           ast.DotProtocolFn,
			IsTypeTarget:   true,
			Name:           memberSym.Value,
			LiveProto:      env.LiveProtocol(proto),
			ProtoName:      proto.Name.Value,
			ProtoModuleKey: proto.ModuleKey,
			BuiltinProto:   proto.BuiltinKind(),
		}, nil

	case BindNominalDef, BindEnumDef:
		host := b.Def.(ast.MethodHost)
		if m, exists := env.GetNominalMethod(host, memberSym.Value); exists {
			return m.Sig, &ast.DotResolution{
				Kind:             ast.DotNominalFn,
				IsTypeTarget:     true,
				IsZeroArgPartial: isZeroArgFnType(m.Sig),
				Name:             memberSym.Value,
				Host:             env.LiveMethodHost(host),
			}, nil
		}
		if host == ast.OptionDef || host == ast.ResultDef {
			if m, exists := env.GetBuiltinMethod(host.DefName().Value, memberSym.Value); exists {
				return m.Sig, &ast.DotResolution{
					Kind:             ast.DotBuiltinFn,
					IsTypeTarget:     true,
					IsZeroArgPartial: isZeroArgFnType(m.Sig),
					Name:             memberSym.Value,
					BuiltinTag:       host.DefName().Value,
				}, nil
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
		dotRes := &ast.DotResolution{
			Kind:           ast.DotProtocolFn,
			IsTypeTarget:   true,
			Name:           memberSym.Value,
			LiveProto:      env.LiveProtocol(pf.Protocol),
			ProtoName:      pf.Protocol.Name.Value,
			ProtoModuleKey: pf.Protocol.ModuleKey,
			BuiltinProto:   pf.Protocol.BuiltinKind(),
		}
		if len(pf.Protocol.TypeParams) == 1 {
			var matching []*ast.ProtocolImpl
			for _, impl := range pf.AllImpls {
				if len(impl.DispatchTypes) > 0 && methodHostOfType(impl.DispatchTypes[0]) == host {
					matching = append(matching, impl)
				}
			}
			if len(matching) == 1 && matching[0].Sig != nil {
				dotRes.ExactKey = matching[0].ExactKey
				dotRes.DispatchKey = matching[0].DispatchKey
				return matching[0].Sig, dotRes, nil
			}
		}
		return &ast.ProtocolFnType{Fn: pf}, dotRes, nil

	case BindType:
		targetType := b.Type
		if tv, isTV := targetType.(*ast.TypeVar); isTV {
			return nil, nil, typeErr(nodeToken(target, dotTok), "Undeclared symbol %s", tv.Name)
		}
		if et, ok := targetType.(*ast.EnumType); ok {
			if m, exists := env.GetNominalMethod(et.Def, memberSym.Value); exists {
				instSig := InstantiateInherentMethodSig(m, et.TypeArgs)
				return instSig, &ast.DotResolution{
					Kind:             ast.DotNominalFn,
					IsTypeTarget:     true,
					IsZeroArgPartial: isZeroArgFnType(instSig),
					Name:             memberSym.Value,
					Host:             env.LiveMethodHost(et.Def),
				}, nil
			}
		}
		if nt, ok := targetType.(*ast.NominalType); ok {
			if m, exists := env.GetNominalMethod(nt.Def, memberSym.Value); exists {
				instSig := InstantiateInherentMethodSig(m, nt.TypeArgs)
				return instSig, &ast.DotResolution{
					Kind:             ast.DotNominalFn,
					IsTypeTarget:     true,
					IsZeroArgPartial: isZeroArgFnType(instSig),
					Name:             memberSym.Value,
					Host:             env.LiveMethodHost(nt.Def),
				}, nil
			}
		}
		if tag, ok := builtinMethodTypeTag(targetType); ok {
			if m, exists := env.GetBuiltinMethod(tag, memberSym.Value); exists {
				dotRes := &ast.DotResolution{
					Kind:             ast.DotBuiltinFn,
					IsTypeTarget:     true,
					IsZeroArgPartial: isZeroArgFnType(m.Sig),
					Name:             memberSym.Value,
					BuiltinTag:       tag,
				}
				if targetType == ast.AVecType || targetType == ast.AListType || targetType == ast.AMapType || isUninstantiatedBuiltinGeneric(targetType) {
					return m.Sig, dotRes, nil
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
				dotRes.IsZeroArgPartial = isZeroArgFnType(sig)
				return sig, dotRes, nil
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
		dotRes := &ast.DotResolution{
			Kind:           ast.DotProtocolFn,
			IsTypeTarget:   true,
			Name:           memberSym.Value,
			LiveProto:      env.LiveProtocol(pf.Protocol),
			ProtoName:      pf.Protocol.Name.Value,
			ProtoModuleKey: pf.Protocol.ModuleKey,
			BuiltinProto:   pf.Protocol.BuiltinKind(),
		}
		if len(pf.Spec.DispatchIndices) == 1 {
			if isBuiltinUnaryProtoFn(pf) && isUnionOrConcreteStruct(targetType) {
				if err := checkConcreteConstraint(pf.Protocol, []ast.TypeAsserter{targetType}, env); err != nil {
					return nil, nil, typeErr(dotTok, "%s: %v", pf.Name, err)
				}
				return &ast.FnType{
					Token:      dotTok,
					Args:       []ast.TypeAsserter{targetType},
					ReturnType: builtinUnaryReturnType(pf),
				}, dotRes, nil
			}
			if impl, err := pf.ResolveStatic([]ast.TypeAsserter{targetType}); err == nil {
				if isConcreteForStaticImplKey(targetType) {
					dotRes.ExactKey = impl.ExactKey
					dotRes.DispatchKey = impl.DispatchKey
				}
				return impl.Sig, dotRes, nil
			}
		} else if len(pf.Protocol.TypeParams) == 1 {
			if isBuiltinBinaryProtoFn(pf) && isUnionOrConcreteStruct(targetType) {
				if err := checkConcreteConstraint(pf.Protocol, []ast.TypeAsserter{targetType}, env); err != nil {
					return nil, nil, typeErr(dotTok, "%s: %v", pf.Name, err)
				}
				return &ast.FnType{
					Token:      dotTok,
					Args:       []ast.TypeAsserter{targetType, targetType},
					ReturnType: builtinBinaryReturnType(pf, targetType),
				}, dotRes, nil
			}
			repeated := make([]ast.TypeAsserter, len(pf.Spec.DispatchIndices))
			for i := range repeated {
				repeated[i] = targetType
			}
			if impl, err := pf.ResolveStatic(repeated); err == nil && impl.Sig != nil {
				if isConcreteForStaticImplKey(targetType) {
					dotRes.ExactKey = impl.ExactKey
					dotRes.DispatchKey = impl.DispatchKey
				}
				return impl.Sig, dotRes, nil
			}
		}
		return &ast.ProtocolFnType{Fn: pf}, dotRes, nil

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
// of protocol function pf when arg 0 has type recvType (used for partial application values like `let f u.describe`).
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
		// Union receiver (e.g. `val : (Union Int Str)` -> `val.show`).
		if variants := unwrapUnionVariants(recvType); len(variants) > 0 {
			var retTypes []ast.TypeAsserter
			var firstSig *ast.FnType
			for _, v := range variants {
				impl, err := pf.ResolveStatic([]ast.TypeAsserter{v})
				if err != nil {
					return nil, nil, typeErr(callTok, "%v", err)
				}
				sig, err := instantiateBlanketSigForReceiver(callTok, impl.Sig, v, env)
				if err != nil {
					return nil, nil, err
				}
				if firstSig == nil {
					firstSig = sig
				}
				retTypes = append(retTypes, sig.ReturnType)
			}
			if firstSig != nil {
				cp := *firstSig
				cp.ReturnType = ast.CombineTypes(retTypes...)
				return &cp, nil, nil
			}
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
	return c.checkDirectDotCallWithExpected(callTok, dotForm, rest, nil, env)
}

func (c *Checker) checkDirectDotCallWithExpected(callTok *tokens.Token, dotForm *ast.List, rest *ast.List, expected ast.TypeAsserter, env *TypeEnv) (ast.TypeAsserter, error) {
	target, memberSym, dotTok, _ := IsDotList(dotForm)

	// 1. Type or Protocol function call (`Printable.show u`, `User.greet u "hi"`, `Box.get b`, `(Map Str Int).empty`, `m/User.greet u "hi"`).
	if b, found, err := resolveTypeOrModuleTarget(target, env); err != nil {
		return nil, err
	} else if found && b.Kind == BindModule {
		return nil, typeErr(dotTok, "cannot use '.' on module '%s'; use '%s/%s' instead", target.String(), target.String(), memberSym.Value)
	} else if found {
		calleeType, dotRes, err := c.resolveTypeFnExpr(dotTok, target, b, memberSym, env)
		if err != nil {
			return nil, err
		}
		if pm, isPM := calleeType.(*ast.ProtocolFnType); isPM {
			argTypes, err := c.checkCallArgsDeferringUnannotatedFns(rest.Value, env)
			if err != nil {
				return nil, err
			}
			retType, impl, err := c.checkProtocolCallWithImpl(callTok, pm.Fn, rest.Value, argTypes, env)
			if err != nil {
				return nil, err
			}
			if dotRes != nil && impl != nil {
				dotRes.ExactKey = impl.ExactKey
				dotRes.DispatchKey = impl.DispatchKey
			}
			c.recordDot(dotForm, dotRes)
			return retType, nil
		}
		retType, err := c.checkCallableTypeWithExpected(callTok, fmt.Sprintf("%s.%s", target.String(), memberSym.Value), calleeType, rest, expected, env)
		if err != nil {
			return nil, err
		}
		c.recordDot(dotForm, dotRes)
		return retType, nil
	}

	// 3. Value receiver call (`u.greet "hi"`, `u.describe "tag"`, `xs.reduce 0 (fn [acc x] ...)`).
	recvType, err := c.Check(target, env)
	if err != nil {
		return nil, err
	}
	if len(c.ambientFrames) > 0 {
		recvType = c.resolveAmbientType(recvType)
	}

	// 3a. Type function on a nominal type or enum.
	if nt, ok := recvType.(*ast.NominalType); ok {
		if m, exists := env.GetNominalMethod(nt.Def, memberSym.Value); exists {
			if m.IsAssociated {
				return nil, typeErr(memberSym.GetToken(), "%s.%s is an associated function; call %s.%s instead of on a value",
					nt.Def.Name.Value, memberSym.Value, nt.Def.Name.Value, memberSym.Value)
			}
			instSig := InstantiateInherentMethodSig(m, nt.TypeArgs)
			boundSig := ast.StripReceiverFnType(instSig)
			retType, err := c.checkCallableTypeWithExpected(callTok, fmt.Sprintf("%s.%s", nt.Def.Name.Value, memberSym.Value), boundSig, rest, expected, env)
			if err != nil {
				return nil, err
			}
			c.recordDot(dotForm, &ast.DotResolution{
				Kind:             ast.DotNominalFn,
				IsTypeTarget:     false,
				IsZeroArgPartial: isZeroArgFnType(boundSig),
				Name:             memberSym.Value,
			})
			return retType, nil
		}
	}
	if et, ok := recvType.(*ast.EnumType); ok {
		if m, exists := env.GetNominalMethod(et.Def, memberSym.Value); exists {
			if m.IsAssociated {
				return nil, typeErr(memberSym.GetToken(), "%s.%s is an associated function; call %s.%s instead of on a value",
					et.Def.Name.Value, memberSym.Value, et.Def.Name.Value, memberSym.Value)
			}
			instSig := InstantiateInherentMethodSig(m, et.TypeArgs)
			boundSig := ast.StripReceiverFnType(instSig)
			retType, err := c.checkCallableTypeWithExpected(callTok, fmt.Sprintf("%s.%s", et.Def.Name.Value, memberSym.Value), boundSig, rest, expected, env)
			if err != nil {
				return nil, err
			}
			c.recordDot(dotForm, &ast.DotResolution{
				Kind:             ast.DotNominalFn,
				IsTypeTarget:     false,
				IsZeroArgPartial: isZeroArgFnType(boundSig),
				Name:             memberSym.Value,
			})
			return retType, nil
		}
	}

	// 3a-builtin. Built-in type function call (e.g. Vec: v.count, v.nth 0, v.assoc 0 1, v.conj 4).
	if tag, ok := builtinMethodTypeTag(recvType); ok {
		if m, exists := env.GetBuiltinMethod(tag, memberSym.Value); exists {
			if m.IsAssociated {
				return nil, typeErr(memberSym.GetToken(), "%s.%s is an associated function; call %s.%s instead of on a value",
					tag, memberSym.Value, tag, memberSym.Value)
			}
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

			callName := fmt.Sprintf("%s.%s", tag, memberSym.Value)
			dotRes := &ast.DotResolution{
				Kind:             ast.DotBuiltinFn,
				IsTypeTarget:     false,
				IsZeroArgPartial: isZeroArgUnboundSig(m.Sig),
				Name:             memberSym.Value,
				BuiltinTag:       tag,
			}
			if m.Sig.IsGeneric() {
				retType, err := c.checkGenericCallWithExpected(callTok, callName, m.Sig, allArgNodes, allArgTypes, expected, env)
				if err != nil {
					return nil, err
				}
				c.recordDot(dotForm, dotRes)
				return retType, nil
			}
			resolvedArgs, err := c.fillDeferredFnArgs(m.Sig, allArgNodes, allArgTypes, env)
			if err != nil {
				return nil, err
			}
			if err := c.checkCallArgs(callTok, callName, m.Sig, allArgNodes, resolvedArgs, env); err != nil {
				return nil, err
			}
			c.recordDot(dotForm, dotRes)
			return m.Sig.ReturnType, nil
		}
	}

	// 3b. Protocol function call — delegate directly to checkProtocolCallWithImpl with arg 0 prepended!
	matched, known := collectProtocolFnsForType(recvType, memberSym.Value, env)
	if len(matched) == 0 {
		if len(known) > 0 {
			return nil, typeErr(memberSym.GetToken(), "%s does not implement function '%s' (protocol %s)",
				ast.TypeName(recvType), memberSym.Value, strings.Join(known, ", "))
		}
		return nil, typeErr(memberSym.GetToken(), "type %s has no function '%s'", ast.TypeName(recvType), memberSym.Value)
	}
	if len(matched) > 1 {
		return nil, typeErr(memberSym.GetToken(), "ambiguous function '%s' on %s (implemented by protocols %s); qualify with Protocol.%s",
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

	retType, impl, err := c.checkProtocolCallWithImpl(callTok, pf, allArgNodes, allArgTypes, env)
	if err != nil {
		return nil, err
	}
	dotRes := &ast.DotResolution{
		Kind:             ast.DotProtocolFn,
		IsTypeTarget:     false,
		IsZeroArgPartial: !pf.Spec.IsVariadic && pf.Spec.MinArity == 1,
		Name:             memberSym.Value,
		LiveProto:        env.LiveProtocol(pf.Protocol),
		ProtoName:        pf.Protocol.Name.Value,
		ProtoModuleKey:   pf.Protocol.ModuleKey,
		BuiltinProto:     pf.Protocol.BuiltinKind(),
	}
	if impl != nil {
		dotRes.ExactKey = impl.ExactKey
		dotRes.DispatchKey = impl.DispatchKey
	}
	c.recordDot(dotForm, dotRes)
	return retType, nil
}

func (c *Checker) checkCallableType(callTok *tokens.Token, callName string, calleeType ast.TypeAsserter, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	return c.checkCallableTypeWithExpected(callTok, callName, calleeType, rest, nil, env)
}

func (c *Checker) checkCallableTypeWithExpected(callTok *tokens.Token, callName string, calleeType ast.TypeAsserter, rest *ast.List, expected ast.TypeAsserter, env *TypeEnv) (ast.TypeAsserter, error) {
	switch ct := calleeType.(type) {
	case *ast.FnType:
		if ct.IsGeneric() {
			argTypes, err := c.checkCallArgsDeferringUnannotatedFns(rest.Value, env)
			if err != nil {
				return nil, err
			}
			return c.checkGenericCallWithExpected(callTok, callName, ct, rest.Value, argTypes, expected, env)
		}
		argTypes, err := c.checkCallArgsWithExpected(ct, rest.Value, env)
		if err != nil {
			return nil, err
		}
		if err := c.checkCallArgs(callTok, callName, ct, rest.Value, argTypes, env); err != nil {
			return nil, err
		}
		return ct.ReturnType, nil

	case *ast.ProtocolFnType:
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

// checkStructAccess validates `s :field` (get) and `s :field val` (immutable shallow copy-on-update).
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
