package typechecker

import "github.com/sero-lang/lm/ast"

// FromEnv constructs an isolated TypeEnv snapshot from a runtime ast.Environment.
// All *ast.Protocol and *ast.ProtocolFn dispatch tables are cloned so static type
// checking never mutates runtime state (transactional isolation on type errors).
func FromEnv(env *ast.Environment) *TypeEnv {
	return fromEnv(env, true)
}

// FromEnvDirect constructs a read-only TypeEnv view over a runtime ast.Environment
// without cloning *ast.Protocol pointers, so Phase 3 runtime evaluation can reuse
// typechecker type-expression evaluation while preserving live protocol identities.
func FromEnvDirect(env *ast.Environment) *TypeEnv {
	return fromEnv(env, false)
}

func fromEnv(env *ast.Environment, cloneProtocols bool) *TypeEnv {
	if env == nil {
		return NewTypeEnv()
	}
	ast.ConnectCircularReferences()

	var clonedProtos map[*ast.Protocol]*ast.Protocol
	frames := env.Frames()

	if cloneProtocols {
		clonedProtos = make(map[*ast.Protocol]*ast.Protocol)
		// Pre-clone all Protocols visible across all frames so ProtocolFns link to the cloned Protocol.
		for _, f := range frames {
			for _, p := range f.LocalProtocols() {
				if p != nil {
					if _, ok := clonedProtos[p]; !ok {
						clonedProtos[p] = p.Clone()
					}
				}
			}
			for _, node := range f.LocalStore() {
				switch n := node.(type) {
				case *ast.Protocol:
					if _, ok := clonedProtos[n]; !ok {
						clonedProtos[n] = n.Clone()
					}
				case *ast.ProtocolFn:
					if _, ok := clonedProtos[n.Protocol]; !ok {
						clonedProtos[n.Protocol] = n.Protocol.Clone()
					}
				case *ast.Module:
					for _, p := range n.Protocols {
						if p != nil {
							if _, ok := clonedProtos[p]; !ok {
								clonedProtos[p] = p.Clone()
							}
						}
					}
				}
			}
		}
	}

	sharedState := &typeEnvState{
		clonedProtos:  clonedProtos,
		nominalTables: make(map[ast.MethodHost]*nominalMethodTable),
	}

	var cur *TypeEnv
	for _, f := range frames {
		if cur == nil {
			cur = &TypeEnv{
				bindings: make(map[string]Binding, len(f.LocalStore())),
				state:    sharedState,
			}
		} else {
			cur = cur.Extend()
		}
		for p := range f.LocalHiddenProtocols() {
			cur.HideProtocol(p)
		}
		for _, p := range f.LocalProtocols() {
			cur.RegisterProtocol(p)
		}
		for typeTag, methods := range f.LocalBuiltinMethods() {
			cur.RegisterBuiltinMethods(typeTag, methods)
		}
		for name, node := range f.LocalStore() {
			if b, ok := BindingFromNode(node, clonedProtos); ok {
				cur.bindings[name] = b
			}
		}
		if annos := f.LocalAnnos(); len(annos) > 0 {
			cur.annotations = make(map[string]ast.TypeAsserter, len(annos))
			for name, t := range annos {
				cur.annotations[name] = t
			}
		}
		if pd := f.PendingDoc(); pd != nil {
			cur.SetPendingDocState(pd)
		}
	}
	if cur == nil {
		return NewTypeEnv()
	}
	return cur
}

// BindingFromNode converts a runtime ast.Node into its static TypeEnv Binding.
// Returns (Binding{}, false) for compile-time-only nodes like *ast.Macro.
func BindingFromNode(node ast.Node, clonedProtos map[*ast.Protocol]*ast.Protocol) (Binding, bool) {
	if node == nil {
		return Binding{}, false
	}
	switch n := node.(type) {
	case *ast.Macro:
		return Binding{}, false
	case *ast.Protocol:
		p := n
		if clonedProtos != nil {
			if cp, ok := clonedProtos[n]; ok {
				p = cp
			} else {
				p = n.Clone()
				clonedProtos[n] = p
			}
		}
		return Binding{Kind: BindProtocol, Type: p, Def: p}, true
	case *ast.ProtocolFn:
		pf := n
		if clonedProtos != nil {
			cp, ok := clonedProtos[n.Protocol]
			if !ok {
				cp = n.Protocol.Clone()
				clonedProtos[n.Protocol] = cp
			}
			if clonedPF, ok := cp.Fns[n.Name]; ok {
				pf = clonedPF
			}
		}
		return Binding{Kind: BindValue, Type: &ast.ProtocolMethodType{Fn: pf}, Def: pf}, true
	case *ast.NominalDef:
		if len(n.TypeParams) == 0 && n.ZeroType != nil {
			return Binding{Kind: BindType, Type: n.ZeroType, Def: n.ZeroType}, true
		}
		return Binding{Kind: BindNominalDef, Def: n}, true
	case *ast.EnumDef:
		if len(n.TypeParams) == 0 && n.ZeroType != nil {
			return Binding{Kind: BindType, Type: n.ZeroType, Def: n.ZeroType}, true
		}
		return Binding{Kind: BindEnumDef, Def: n}, true
	case *ast.EnumConstructor:
		return Binding{Kind: BindValue, Type: n.Type, Def: n}, true
	case *ast.TypeAlias:
		var resolved ast.TypeAsserter
		if len(n.TypeParams) == 0 {
			resolved = n.Resolved
		}
		return Binding{Kind: BindAlias, Type: resolved, Def: n}, true
	case *ast.Module:
		return Binding{Kind: BindModule, Def: n}, true
	case *ast.Fn:
		return Binding{Kind: BindValue, Type: n.Type, Def: n}, true
	case *ast.BuiltIn:
		return Binding{Kind: BindValue, Type: n.Type, Def: n}, true
	case *ast.BoundMethod:
		return Binding{Kind: BindValue, Type: n.Type, Def: n}, true
	default:
		if ta, ok := node.(ast.TypeAsserter); ok {
			return Binding{Kind: BindType, Type: ta, Def: node}, true
		}
		return Binding{Kind: BindValue, Type: inferRuntimeValueType(node), Def: node}, true
	}
}

func inferRuntimeValueType(n ast.Node) ast.TypeAsserter {
	if n == nil {
		return ast.ANilType
	}
	switch v := n.(type) {
	case *ast.NominalValue:
		if v.Type != nil {
			return v.Type
		}
		if v.Def.ZeroType != nil {
			return v.Def.ZeroType
		}
		// Reconstruct concrete type arguments for an erased generic nominal value (e.g. across REPL lines).
		return inferNominalValueTypeArgs(v)
	case *ast.EnumValue:
		if v.Type != nil && !ast.HasWildcardTypeArgs(v.Type) {
			return v.Type
		}
		if v.Def.ZeroType != nil {
			return v.Def.ZeroType
		}
		return inferEnumValueTypeArgs(v)
	case *ast.EnumConstructor:
		return v.Type
	case *ast.Number:
		return ast.AIntType
	case *ast.String:
		return ast.AStrType
	case *ast.Bytes:
		return ast.ABytesType
	case *ast.Boolean:
		return ast.ABoolType
	case *ast.Nil:
		return ast.ANilType
	case *ast.Symbol:
		return ast.ASymbolType
	case *ast.Keyword:
		return ast.AKeywordType
	case *ast.BoundMethod:
		return v.Type
	case *ast.Vector:
		if v.GetType() != nil && v.GetType() != ast.AVecType {
			return v.GetType()
		}
		elems := make([]ast.TypeAsserter, len(v.Value))
		for i, el := range v.Value {
			elems[i] = inferRuntimeValueType(el)
		}
		return &ast.VecLiteralType{Token: v.Token, ElementType: elems}
	case *ast.Struct:
		if v.GetType() != nil && v.GetType() != ast.AAnyStructType && !ast.ContainsTypeVar(v.GetType()) {
			return v.GetType()
		}
		entries := make(map[string]*ast.FieldType, len(v.Entries))
		for k, field := range v.Entries {
			entries[k] = &ast.FieldType{Field: field.Key, Type: inferRuntimeValueType(field.Value)}
		}
		return &ast.StructType{Token: v.Token, Entries: entries}
	case *ast.List:
		if len(v.Value) == 0 {
			return ast.AEmptyListType
		}
		elemTypes := make([]ast.TypeAsserter, len(v.Value))
		for i, el := range v.Value {
			elemTypes[i] = inferRuntimeValueType(el)
		}
		return &ast.ListType{Token: &v.Token, ElementType: ast.CombineTypes(elemTypes...)}
	default:
		if t := n.GetType(); t != nil {
			return t
		}
		return ast.ExpType
	}
}

func inferNominalValueTypeArgs(v *ast.NominalValue) ast.TypeAsserter {
	def := v.Def
	freshVars := make(map[string]bool, len(def.TypeParams))
	for _, tp := range def.TypeParams {
		freshVars[tp] = true
	}
	subst := make(map[string]ast.TypeAsserter, len(def.TypeParams))
	innerType := inferRuntimeValueType(v.Value)
	tmp := &Checker{}
	_ = tmp.unify(def.Body, innerType, subst, freshVars, make(map[string]bool), nil)
	resolveSubstTransitive(subst)
	args := make([]ast.TypeAsserter, len(def.TypeParams))
	for i, tp := range def.TypeParams {
		if bound, ok := subst[tp]; ok && !containsAnyFreshVar(bound, freshVars) {
			args[i] = bound
		} else {
			args[i] = ast.ExpType
		}
	}
	return &ast.NominalType{Token: v.Token, Def: def, TypeArgs: args}
}

func inferEnumValueTypeArgs(v *ast.EnumValue) ast.TypeAsserter {
	def := v.Def
	variant := def.Variant(v.Variant)
	if variant == nil || len(v.Args) == 0 {
		return def.WildcardType()
	}
	freshVars := make(map[string]bool, len(def.TypeParams))
	for _, tp := range def.TypeParams {
		freshVars[tp] = true
	}
	subst := make(map[string]ast.TypeAsserter, len(def.TypeParams))
	tmp := &Checker{}
	for i, arg := range v.Args {
		if i < len(variant.Payloads) {
			_ = tmp.unify(variant.Payloads[i], inferRuntimeValueType(arg), subst, freshVars, make(map[string]bool), nil)
		}
	}
	resolveSubstTransitive(subst)
	args := make([]ast.TypeAsserter, len(def.TypeParams))
	for i, tp := range def.TypeParams {
		if bound, ok := subst[tp]; ok && !containsAnyFreshVar(bound, freshVars) {
			args[i] = bound
		} else {
			args[i] = nil // wildcard `_`
		}
	}
	return &ast.EnumType{Token: v.Token, Def: def, TypeArgs: args}
}
