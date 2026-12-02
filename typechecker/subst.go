package typechecker

import "github.com/sero-lang/lm/ast"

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
	// If return is `(Union Nil $a)` (e.g. `car '()`, `[].get 0`) and `$a` came from empty container, result is Nil.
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
	return ret
}

func copySubst(src map[string]ast.TypeAsserter) map[string]ast.TypeAsserter {
	dst := make(map[string]ast.TypeAsserter, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
