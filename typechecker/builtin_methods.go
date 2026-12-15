package typechecker

import (
	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

// builtinMethodTypeTag returns the built-in type tag (e.g. "Vec") for t if t
// is a built-in container type or a non-Expr union whose variants all share the same tag.
// Nominal types (`struct` and `type`) never inherit built-in inherent methods (Option P1).
func builtinMethodTypeTag(t ast.TypeAsserter) (string, bool) {
	return builtinMethodTypeTagRec(t, make(map[*ast.Union]bool))
}

func builtinMethodTypeTagRec(t ast.TypeAsserter, seen map[*ast.Union]bool) (string, bool) {
	if t == nil || t == ast.ExpType {
		return "", false
	}
	switch v := t.(type) {
	case *ast.ListType:
		return "List", true
	case *ast.VecType, *ast.VecLiteralType:
		return "Vec", true
	case *ast.MapType:
		return "Map", true
	case *ast.StrType:
		return "Str", true
	case *ast.BytesType:
		return "Bytes", true
	case *ast.IntType:
		return "Int", true
	case *ast.FloatType:
		return "Float", true
	case *ast.BoolType:
		return "Bool", true
	case *ast.SymbolType:
		return "Symbol", true
	case *ast.KeywordType:
		return "Keyword", true
	case *ast.StructType:
		return "Struct", true
	case *ast.ScopeType:
		return "Scope", true
	case *ast.TaskType:
		return "Task", true
	case *ast.ChanType:
		return "Chan", true
	case *ast.AtomType:
		return "Atom", true
	case *ast.NominalType:
		if v.Def == ast.Utf8ErrorDef {
			return "Utf8Error", true
		}
		return "", false
	case *ast.EnumType:
		if v.Def == ast.OptionDef {
			return "Option", true
		}
		if v.Def == ast.ResultDef {
			return "Result", true
		}
		return "", false
	case *ast.Union:
		if len(v.Variants) == 0 || seen[v] {
			return "", false
		}
		seen[v] = true
		defer delete(seen, v)
		commonTag := ""
		for _, variant := range v.Variants {
			tag, ok := builtinMethodTypeTagRec(variant, seen)
			if !ok {
				return "", false
			}
			if commonTag == "" {
				commonTag = tag
			} else if commonTag != tag {
				return "", false
			}
		}
		if commonTag == "" {
			return "", false
		}
		return commonTag, true
	default:
		return "", false
	}
}

// instantiateBuiltinMethodForReceiver specializes sig against recvType at Args[0],
// restoring clean original names for any quantified parameters still used in Args[1:],
// and resolving empty-container return vars when an empty receiver (`[]`) leaves them
// only in ReturnType (e.g. `[].get` -> `(Fn [Int] Nil)`).
func (c *Checker) instantiateBuiltinMethodForReceiver(callTok *tokens.Token, sig *ast.FnType, recvType ast.TypeAsserter, env *TypeEnv) (*ast.FnType, error) {
	if sig == nil || !sig.IsGeneric() || len(sig.Args) == 0 {
		return sig, nil
	}
	inst, freshVars := c.InstantiateFnType(sig)
	origNames := make(map[string]string, len(sig.TypeParams))
	for i, orig := range sig.TypeParams {
		if i < len(inst.TypeParams) {
			origNames[inst.TypeParams[i]] = orig
		}
	}

	subst := make(map[string]ast.TypeAsserter, len(freshVars))
	emptyVars := make(map[string]bool)
	if err := c.unify(inst.Args[0], recvType, subst, freshVars, emptyVars, env); err != nil {
		return sig, nil
	}
	resolveSubstTransitive(subst)

	// Map any remaining unbound freshVars back to readable original TypeParams
	// unless they belong only to ReturnType from an empty-container receiver.
	argAfterSubst := make([]ast.TypeAsserter, len(inst.Args))
	for i, a := range inst.Args {
		argAfterSubst[i] = ast.SubstituteType(a, subst)
	}
	usedInRestArgs := make(map[string]bool)
	var restArgVars []string
	for _, a := range argAfterSubst[1:] {
		ast.CollectTypeVarsInto(a, usedInRestArgs, &restArgVars)
	}

	cleanSubst := make(map[string]ast.TypeAsserter, len(subst)+len(freshVars))
	for k, v := range subst {
		cleanSubst[k] = v
	}
	var remaining []string
	for _, fv := range inst.TypeParams {
		if _, bound := subst[fv]; bound {
			continue
		}
		if emptyVars[fv] && !usedInRestArgs[fv] {
			continue
		}
		orig := origNames[fv]
		cleanSubst[fv] = &ast.TypeVar{Token: sig.Token, Name: orig}
		remaining = append(remaining, orig)
	}

	instArgs := make([]ast.TypeAsserter, len(inst.Args))
	for i, a := range inst.Args {
		instArgs[i] = ast.SubstituteType(a, cleanSubst)
	}
	instRet := ast.SubstituteType(inst.ReturnType, cleanSubst)
	if containsAnyFreshVar(instRet, freshVars) {
		instRet = resolveUnboundEmptyReturn(instRet, freshVars, emptyVars, false)
	}

	var instConstraints []*ast.TypeConstraint
	for _, cs := range inst.Constraints {
		instCS := ast.SubstituteConstraint(cs, cleanSubst)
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
		ReturnType:  instRet,
	}, nil
}

// instantiateBuiltinAssociatedMethodForType specializes a built-in associated method
// (e.g. `Map.empty : (Fn [] (Map k v))` or `Map.from : (Fn [(Vec [k v])] (Map k v) where (Hash k))`)
// against a concrete parameterized target type (e.g. `(Map Str Int)`), unifying targetType
// with sig.ReturnType and discharging any constraints that become concrete.
func (c *Checker) instantiateBuiltinAssociatedMethodForType(callTok *tokens.Token, sig *ast.FnType, targetType ast.TypeAsserter, env *TypeEnv) (*ast.FnType, error) {
	if sig == nil || !sig.IsGeneric() {
		return sig, nil
	}
	inst, freshVars := c.InstantiateFnType(sig)
	origNames := make(map[string]string, len(sig.TypeParams))
	for i, orig := range sig.TypeParams {
		if i < len(inst.TypeParams) {
			origNames[inst.TypeParams[i]] = orig
		}
	}

	subst := make(map[string]ast.TypeAsserter, len(freshVars))
	emptyVars := make(map[string]bool)
	if err := c.unify(inst.ReturnType, targetType, subst, freshVars, emptyVars, env); err != nil {
		return sig, nil
	}
	resolveSubstTransitive(subst)

	cleanSubst := make(map[string]ast.TypeAsserter, len(subst)+len(freshVars))
	for k, v := range subst {
		cleanSubst[k] = v
	}
	var remaining []string
	for _, fv := range inst.TypeParams {
		if _, bound := subst[fv]; bound {
			continue
		}
		orig := origNames[fv]
		cleanSubst[fv] = &ast.TypeVar{Token: sig.Token, Name: orig}
		remaining = append(remaining, orig)
	}

	instArgs := make([]ast.TypeAsserter, len(inst.Args))
	for i, a := range inst.Args {
		instArgs[i] = ast.SubstituteType(a, cleanSubst)
	}
	instRet := ast.SubstituteType(inst.ReturnType, cleanSubst)

	var instConstraints []*ast.TypeConstraint
	for _, cs := range inst.Constraints {
		instCS := ast.SubstituteConstraint(cs, cleanSubst)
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
		ReturnType:  instRet,
	}, nil
}
