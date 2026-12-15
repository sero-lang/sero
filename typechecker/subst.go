package typechecker

import "github.com/sero-lang/sero/ast"

func resolveSubstTransitive(subst map[string]ast.TypeAsserter) {
	for pass := 0; pass < len(subst)+1; pass++ {
		changed := false
		for k, v := range subst {
			nv := ast.SubstituteType(v, subst)
			if nv != v {
				subst[k] = nv
				changed = true
			}
		}
		if !changed {
			break
		}
	}
}

func containsAnyFreshVar(t ast.TypeAsserter, freshVars map[string]bool) bool {
	if len(freshVars) == 0 || t == nil {
		return false
	}
	for _, name := range ast.CollectTypeVars(t) {
		if freshVars[name] {
			return true
		}
	}
	return false
}

func markEmptyContainerVars(t ast.TypeAsserter, freshVars map[string]bool, emptyVars map[string]bool) {
	for _, name := range ast.CollectTypeVars(t) {
		if freshVars[name] {
			emptyVars[name] = true
		}
	}
}

func resolveUnboundEmptyReturn(ret ast.TypeAsserter, freshVars map[string]bool, emptyVars map[string]bool, zeroVariadic bool) ast.TypeAsserter {
	// If return is `(List $a)` and `$a` came from empty list or 0-arg variadic, return AEmptyListType.
	if lt, ok := ret.(*ast.ListType); ok {
		if tv, isTV := lt.ElementType.(*ast.TypeVar); isTV && freshVars[tv.Name] && (emptyVars[tv.Name] || zeroVariadic) {
			return ast.AEmptyListType
		}
	}
	// If return is `(Vec $a)` and `$a` came from empty vector `[]`, return `[]`.
	if vt, ok := ret.(*ast.VecType); ok {
		if tv, isTV := vt.ElementType.(*ast.TypeVar); isTV && freshVars[tv.Name] && (emptyVars[tv.Name] || zeroVariadic) {
			return &ast.VecLiteralType{Token: vt.Token}
		}
	}
	// If return is `(Task $a)` and `$a` came solely from a wildcard container (e.g.
	// `s.spawn (fn [] (Error "boom"))` whose Ok type is unconstrained), resolve to `(Task Nil)`.
	if tt, ok := ret.(*ast.TaskType); ok {
		if tv, isTV := tt.ElementType.(*ast.TypeVar); isTV && freshVars[tv.Name] && emptyVars[tv.Name] {
			return &ast.TaskType{Token: tt.Token, ElementType: ast.ANilType}
		}
	}
	// If return is a Union containing a fresh var from an empty container, resolve it to Nil.
	if u, ok := ret.(*ast.Union); ok {
		fallback := make(map[string]ast.TypeAsserter)
		for _, v := range u.Variants {
			for _, tvName := range ast.CollectTypeVars(v) {
				if freshVars[tvName] && (emptyVars[tvName] || zeroVariadic) {
					fallback[tvName] = ast.ANilType
				}
			}
		}
		if len(fallback) > 0 {
			return ast.SubstituteType(ret, fallback)
		}
	}
	// If return is `(Map $k $v)` with unconstrained fresh vars (e.g. `(Map.empty)` or
	// `(Map.from [])`), replace unbound vars with wildcards (`nil`), yielding empty `Map`.
	if mt, ok := ret.(*ast.MapType); ok {
		k, v := mt.KeyType, mt.ValueType
		changed := false
		if tv, isTV := k.(*ast.TypeVar); isTV && freshVars[tv.Name] {
			k = nil
			changed = true
		}
		if tv, isTV := v.(*ast.TypeVar); isTV && freshVars[tv.Name] {
			v = nil
			changed = true
		}
		if changed {
			return &ast.MapType{Token: mt.Token, KeyType: k, ValueType: v}
		}
	}
	// If return is an EnumType with unconstrained fresh vars (e.g. `(Ok 42)` -> `(Result $e#1 Int)`
	// or `(car '())` -> `(Maybe $a#1)`), replace remaining fresh vars inside EnumType args with
	// wildcards (`nil`), yielding `(Result _ Int)` / `(Maybe _)`.
	if et, ok := ret.(*ast.EnumType); ok && len(et.TypeArgs) > 0 {
		changed := false
		args := make([]ast.TypeAsserter, len(et.TypeArgs))
		for i, a := range et.TypeArgs {
			if tv, isTV := a.(*ast.TypeVar); isTV && freshVars[tv.Name] {
				args[i] = nil
				changed = true
			} else {
				args[i] = resolveUnboundEmptyReturn(a, freshVars, emptyVars, zeroVariadic)
				if args[i] != a {
					changed = true
				}
			}
		}
		if changed {
			return &ast.EnumType{Token: et.Token, Def: et.Def, TypeArgs: args}
		}
	}
	return ret
}

func copySubst(src map[string]ast.TypeAsserter) map[string]ast.TypeAsserter {
	dst := make(map[string]ast.TypeAsserter, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
