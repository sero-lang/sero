package typechecker

import (
	"fmt"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

// ParsedImplHeader holds the validated head of an `impl` form (concrete or blanket/generic):
//
//	impl Printable (List a)
//	    where (Printable a)
//	    defn show [xs] ...
type ParsedImplHeader struct {
	ImplTypeParams  []string
	ArgTypes        []ast.TypeAsserter
	ImplConstraints []*ast.TypeConstraint
	MethodClauses   []ast.Node
	BodySigs        map[string]*ast.FnType // used inside impl defn bodies (impl vars rigid)
	CallSigs        map[string]*ast.FnType // stored on ProtocolImpl.Sig (impl vars quantified)
}

// ParseImplHeader parses and validates the type arguments, optional `where` constraints,
// and method signatures for both concrete and blanket/generic `impl` blocks.
func ParseImplHeader(first ast.Node, rest *ast.List, proto *ast.Protocol, env *TypeEnv) (*ParsedImplHeader, error) {
	numParams := len(proto.TypeParams)
	if len(rest.Value) < 1+numParams {
		return nil, typeErr(first.GetToken(), "impl %s expects %d type argument(s), got %d",
			proto.Name.Value, numParams, len(rest.Value)-1)
	}

	rawTypeArgs := rest.Value[1 : 1+numParams]
	bodyClauses := rest.Value[1+numParams:]

	var whereLists []*ast.List
	for len(bodyClauses) > 0 {
		wl, isWhere := IsWhereClause(bodyClauses[0])
		if !isWhere {
			break
		}
		whereLists = append(whereLists, wl)
		bodyClauses = bodyClauses[1:]
	}

	// Collect lowercase impl-level type variables from head type arguments and where clauses.
	seenHead := make(map[string]bool)
	var headVars []string
	for _, rawArg := range rawTypeArgs {
		if err := collectLowercaseTypeVars(rawArg, seenHead, &headVars); err != nil {
			return nil, err
		}
	}
	seenAll := make(map[string]bool, len(seenHead))
	for k := range seenHead {
		seenAll[k] = true
	}
	implTypeParams := append([]string(nil), headVars...)
	for _, wl := range whereLists {
		if err := collectWhereTypeVars(wl, seenAll, &implTypeParams); err != nil {
			return nil, err
		}
	}
	// Every impl type variable used in `where` must appear in the impl head type args.
	for _, tp := range implTypeParams {
		if !seenHead[tp] {
			return nil, typeErr(first.GetToken(), "impl %s: type variable '%s' in where clause does not appear in impl target type(s)", proto.Name.Value, tp)
		}
	}

	implScopeEnv := env
	if len(implTypeParams) > 0 {
		implScopeEnv = env.Extend()
		for _, tp := range implTypeParams {
			tv := &ast.TypeVar{Token: first.GetToken(), Name: tp}
			implScopeEnv.SetReplace(tp, Binding{Kind: BindType, Type: tv, Def: tv})
		}
	}

	argTypes := make([]ast.TypeAsserter, numParams)
	typeEnv := implScopeEnv.Extend()
	for i := 0; i < numParams; i++ {
		ct, err := EvalTypeExpr(nil, rawTypeArgs[i], implScopeEnv)
		if err != nil {
			return nil, err
		}
		if st, isUnnamedStruct := ct.(*ast.StructType); isUnnamedStruct && st.Entries != nil {
			return nil, typeErr(nodeToken(rawTypeArgs[i], first.GetToken()),
				"cannot implement protocol %s on unnamed struct %s; define a nominal 'struct' instead",
				proto.Name.Value, ast.TypeName(ct))
		}
		argTypes[i] = ct
		ctNode, _ := ct.(ast.Node)
		typeEnv.SetReplace(proto.TypeParams[i].Value, Binding{Kind: BindType, Type: ct, Def: ctNode})
	}

	var implConstraints []*ast.TypeConstraint
	for _, wl := range whereLists {
		cs, err := ParseWhereClause(wl, implScopeEnv)
		if err != nil {
			return nil, err
		}
		implConstraints = append(implConstraints, cs...)
	}

	outerParamSet := make(map[string]bool, numParams+len(implTypeParams))
	for _, tp := range proto.TypeParams {
		outerParamSet[tp.Value] = true
	}
	for _, tp := range implTypeParams {
		outerParamSet[tp] = true
	}

	bodySigs := make(map[string]*ast.FnType, len(proto.MethodList))
	callSigs := make(map[string]*ast.FnType, len(proto.MethodList))
	for _, spec := range proto.MethodList {
		var bodySig *ast.FnType
		if spec.TemplateSig != nil {
			bodySig = instantiateMethodTemplateSig(spec, proto.TypeParams, argTypes, outerParamSet)
		} else {
			var err error
			bodySig, err = EvalGenericFnType(first.GetToken(), &ast.Symbol{Value: spec.Name}, spec.RawArgs, spec.RawReturn, spec.RawWhere, typeEnv, outerParamSet)
			if err != nil {
				return nil, err
			}
		}
		bodySigs[spec.Name] = bodySig

		if len(implTypeParams) == 0 && len(implConstraints) == 0 {
			callSigs[spec.Name] = bodySig
		} else {
			combinedParams := make([]string, 0, len(implTypeParams)+len(bodySig.TypeParams))
			seenCombined := make(map[string]bool, len(implTypeParams)+len(bodySig.TypeParams))
			for _, tp := range implTypeParams {
				if !seenCombined[tp] {
					seenCombined[tp] = true
					combinedParams = append(combinedParams, tp)
				}
			}
			for _, tp := range bodySig.TypeParams {
				if !seenCombined[tp] {
					seenCombined[tp] = true
					combinedParams = append(combinedParams, tp)
				}
			}
			combinedConstraints := make([]*ast.TypeConstraint, 0, len(implConstraints)+len(bodySig.Constraints))
			combinedConstraints = append(combinedConstraints, implConstraints...)
			combinedConstraints = append(combinedConstraints, bodySig.Constraints...)
			callSigs[spec.Name] = &ast.FnType{
				Token:       bodySig.Token,
				TypeParams:  combinedParams,
				Constraints: combinedConstraints,
				Args:        bodySig.Args,
				ReturnType:  bodySig.ReturnType,
			}
		}
	}

	return &ParsedImplHeader{
		ImplTypeParams:  implTypeParams,
		ArgTypes:        argTypes,
		ImplConstraints: implConstraints,
		MethodClauses:   bodyClauses,
		BodySigs:        bodySigs,
		CallSigs:        callSigs,
	}, nil
}

// instantiateMethodTemplateSig substitutes protoParams -> argTypes into a
// protocol method's pre-evaluated TemplateSig (which preserves defining-module
// types such as core/json.Json and core/json.DecodeError even when callers only
// imported the module qualified). Any method-local type parameter colliding with
// outerParamSet is alpha-renamed first to avoid variable capture.
func instantiateMethodTemplateSig(spec *ast.ProtocolMethodSpec, protoParams []*ast.Symbol, argTypes []ast.TypeAsserter, outerParamSet map[string]bool) *ast.FnType {
	tpl := spec.TemplateSig
	subst := make(map[string]ast.TypeAsserter, len(protoParams)+len(tpl.TypeParams))
	localParams := make([]string, len(tpl.TypeParams))
	for i, tp := range tpl.TypeParams {
		name := tp
		if outerParamSet[name] {
			// Avoid capture by impl-level or outer rigid type variables.
			for suffix := 1; ; suffix++ {
				cand := fmt.Sprintf("%s_%d", tp, suffix)
				if !outerParamSet[cand] {
					name = cand
					break
				}
			}
			subst[tp] = &ast.TypeVar{Token: tpl.Token, Name: name}
		}
		localParams[i] = name
	}
	for i, pp := range protoParams {
		if i < len(argTypes) {
			subst[pp.Value] = argTypes[i]
		}
	}
	args := make([]ast.TypeAsserter, len(tpl.Args))
	for i, a := range tpl.Args {
		args[i] = ast.SubstituteType(a, subst)
	}
	var constraints []*ast.TypeConstraint
	if len(tpl.Constraints) > 0 {
		constraints = make([]*ast.TypeConstraint, len(tpl.Constraints))
		for i, cs := range tpl.Constraints {
			constraints[i] = ast.SubstituteConstraint(cs, subst)
		}
	}
	return &ast.FnType{
		Token:       tpl.Token,
		TypeParams:  localParams,
		Constraints: constraints,
		Args:        args,
		ReturnType:  ast.SubstituteType(tpl.ReturnType, subst),
	}
}

// dispatchTuplesOverlap reports whether two protocol dispatch type tuples can unify
// (i.e. both could match the same concrete type tuple), enforcing strict non-overlap coherence.
func dispatchTuplesOverlap(aTypes, bTypes []ast.TypeAsserter) bool {
	return dispatchTuplesOverlapForSpec(aTypes, bTypes, false)
}

// dispatchTuplesOverlapForSpec is like dispatchTuplesOverlap, but when isAssoc is true
// (receiver-less associated protocol methods dispatched strictly on explicit target types),
// Union targets only overlap identical Union types rather than their member variants.
func dispatchTuplesOverlapForSpec(aTypes, bTypes []ast.TypeAsserter, isAssoc bool) bool {
	if len(aTypes) != len(bTypes) {
		return false
	}
	aNorm := renameVarsSlice(aTypes, "$L#")
	bNorm := renameVarsSlice(bTypes, "$R#")
	subst := make(map[string]ast.TypeAsserter)
	for i := range aNorm {
		if !unifyCoherence(aNorm[i], bNorm[i], subst, isAssoc) {
			return false
		}
	}
	return true
}

func renameVarsSlice(types []ast.TypeAsserter, prefix string) []ast.TypeAsserter {
	subst := make(map[string]ast.TypeAsserter)
	for _, t := range types {
		for _, name := range ast.CollectTypeVars(t) {
			if _, ok := subst[name]; !ok {
				subst[name] = &ast.TypeVar{Name: prefix + name}
			}
		}
	}
	if len(subst) == 0 {
		return types
	}
	out := make([]ast.TypeAsserter, len(types))
	for i, t := range types {
		out[i] = ast.SubstituteType(t, subst)
	}
	return out
}

func derefCoherence(t ast.TypeAsserter, subst map[string]ast.TypeAsserter) ast.TypeAsserter {
	for {
		tv, ok := t.(*ast.TypeVar)
		if !ok {
			return ast.SubstituteType(t, subst)
		}
		next, exists := subst[tv.Name]
		if !exists || next == t {
			return t
		}
		t = next
	}
}

func occursInCoherence(varName string, t ast.TypeAsserter, subst map[string]ast.TypeAsserter) bool {
	resolved := derefCoherence(t, subst)
	for _, v := range ast.CollectTypeVars(resolved) {
		if v == varName {
			return true
		}
	}
	return false
}

func unifyCoherence(a, b ast.TypeAsserter, subst map[string]ast.TypeAsserter, exactUnion bool) bool {
	a = derefCoherence(a, subst)
	b = derefCoherence(b, subst)
	if a == nil || b == nil {
		return false
	}
	if a == b {
		return true
	}
	if tv, ok := a.(*ast.TypeVar); ok {
		if occursInCoherence(tv.Name, b, subst) {
			return false
		}
		subst[tv.Name] = b
		return true
	}
	if tv, ok := b.(*ast.TypeVar); ok {
		if occursInCoherence(tv.Name, a, subst) {
			return false
		}
		subst[tv.Name] = a
		return true
	}
	if ua, ok := a.(*ast.Union); ok {
		if exactUnion {
			_, bIsUnion := b.(*ast.Union)
			return bIsUnion && ast.TypeKey(a) == ast.TypeKey(b)
		}
		for _, va := range ua.Variants {
			trial := copySubst(subst)
			if unifyCoherence(va, b, trial, exactUnion) {
				for k, v := range trial {
					subst[k] = v
				}
				return true
			}
		}
		return false
	}
	if ub, ok := b.(*ast.Union); ok {
		if exactUnion {
			return false
		}
		for _, vb := range ub.Variants {
			trial := copySubst(subst)
			if unifyCoherence(a, vb, trial, exactUnion) {
				for k, v := range trial {
					subst[k] = v
				}
				return true
			}
		}
		return false
	}

	switch va := a.(type) {
	case *ast.IntType:
		_, ok := b.(*ast.IntType)
		return ok
	case *ast.FloatType:
		_, ok := b.(*ast.FloatType)
		return ok
	case *ast.StrType:
		_, ok := b.(*ast.StrType)
		return ok
	case *ast.BoolType:
		_, ok := b.(*ast.BoolType)
		return ok
	case *ast.NilType:
		_, ok := b.(*ast.NilType)
		return ok
	case *ast.SymbolType:
		_, ok := b.(*ast.SymbolType)
		return ok
	case *ast.KeywordType:
		_, ok := b.(*ast.KeywordType)
		return ok
	case *ast.NominalType:
		vb, ok := b.(*ast.NominalType)
		if !ok || va.Def != vb.Def || len(va.TypeArgs) != len(vb.TypeArgs) {
			return false
		}
		for i := range va.TypeArgs {
			if !unifyCoherence(va.TypeArgs[i], vb.TypeArgs[i], subst, exactUnion) {
				return false
			}
		}
		return true
	case *ast.EnumType:
		vb, ok := b.(*ast.EnumType)
		if !ok || va.Def != vb.Def || len(va.TypeArgs) != len(vb.TypeArgs) {
			return false
		}
		for i := range va.TypeArgs {
			if va.TypeArgs[i] == nil || vb.TypeArgs[i] == nil {
				continue
			}
			if !unifyCoherence(va.TypeArgs[i], vb.TypeArgs[i], subst, exactUnion) {
				return false
			}
		}
		return true
	case *ast.ListType:
		vb, ok := b.(*ast.ListType)
		if !ok {
			return false
		}
		if va.ElementType == nil || vb.ElementType == nil {
			return true
		}
		return unifyCoherence(va.ElementType, vb.ElementType, subst, exactUnion)
	case *ast.VecType:
		switch vb := b.(type) {
		case *ast.VecType:
			if va.ElementType == nil || vb.ElementType == nil {
				return true
			}
			return unifyCoherence(va.ElementType, vb.ElementType, subst, exactUnion)
		case *ast.VecLiteralType:
			if va.ElementType == nil {
				return true
			}
			for _, el := range vb.ElementType {
				if !unifyCoherence(va.ElementType, el, subst, exactUnion) {
					return false
				}
			}
			return true
		default:
			return false
		}
	case *ast.VecLiteralType:
		switch vb := b.(type) {
		case *ast.VecLiteralType:
			if len(va.ElementType) != len(vb.ElementType) {
				return false
			}
			for i := range va.ElementType {
				if !unifyCoherence(va.ElementType[i], vb.ElementType[i], subst, exactUnion) {
					return false
				}
			}
			return true
		case *ast.VecType:
			return unifyCoherence(vb, va, subst, exactUnion)
		default:
			return false
		}
	case *ast.MapType:
		vb, ok := b.(*ast.MapType)
		if !ok {
			return false
		}
		keyOK := va.KeyType == nil || vb.KeyType == nil || unifyCoherence(va.KeyType, vb.KeyType, subst, exactUnion)
		valOK := va.ValueType == nil || vb.ValueType == nil || unifyCoherence(va.ValueType, vb.ValueType, subst, exactUnion)
		return keyOK && valOK
	case *ast.StructType:
		vb, ok := b.(*ast.StructType)
		if !ok {
			return false
		}
		if va.Entries == nil || vb.Entries == nil {
			return true
		}
		if len(va.Entries) != len(vb.Entries) {
			return false
		}
		for k, fa := range va.Entries {
			fb, exists := vb.Entries[k]
			if !exists || !unifyCoherence(fa.Type, fb.Type, subst, exactUnion) {
				return false
			}
		}
		return true
	case *ast.FnType:
		vb, ok := b.(*ast.FnType)
		if !ok || len(va.Args) != len(vb.Args) {
			return false
		}
		for i := range va.Args {
			if !unifyCoherence(va.Args[i], vb.Args[i], subst, exactUnion) {
				return false
			}
		}
		return unifyCoherence(va.ReturnType, vb.ReturnType, subst, exactUnion)
	case *ast.VariadicType:
		vb, ok := b.(*ast.VariadicType)
		if !ok {
			return false
		}
		return unifyCoherence(va.ElementType, vb.ElementType, subst, exactUnion)
	case *ast.Protocol:
		vb, ok := b.(*ast.Protocol)
		return ok && va.Name.Value == vb.Name.Value
	default:
		return ast.TypeKey(a) == ast.TypeKey(b)
	}
}

// matchRuleUnify unifies a protocol rule's head Args (whose rule.TypeParams are
// alpha-renamed to fresh variables) against targetArgs, returning the substitution
// from original rule.TypeParams names to matched target types and any rule type
// parameters that only matched empty containers (`'()` / `[]`).
func matchRuleUnify(rule *ast.ProtocolImplRule, targetArgs []ast.TypeAsserter) (map[string]ast.TypeAsserter, map[string]bool, bool) {
	if len(rule.Args) != len(targetArgs) {
		return nil, nil, false
	}
	if len(rule.TypeParams) == 0 {
		for i := range targetArgs {
			if !ast.IsAssignableTo(targetArgs[i], rule.Args[i]) {
				return nil, nil, false
			}
		}
		return nil, nil, true
	}

	// Rename rule.TypeParams to fresh names so rigid TypeVars in targetArgs are never captured.
	freshNames := make(map[string]string, len(rule.TypeParams))
	freshSet := make(map[string]bool, len(rule.TypeParams))
	renameSubst := make(map[string]ast.TypeAsserter, len(rule.TypeParams))
	for i, tp := range rule.TypeParams {
		fn := fmt.Sprintf("$rule#%d_%s", i, tp)
		freshNames[tp] = fn
		freshSet[fn] = true
		renameSubst[tp] = &ast.TypeVar{Name: fn}
	}

	tmp := &Checker{}
	subst := make(map[string]ast.TypeAsserter, len(rule.TypeParams))
	emptyVars := make(map[string]bool)
	for i := range rule.Args {
		pat := ast.SubstituteType(rule.Args[i], renameSubst)
		if err := tmp.unify(pat, targetArgs[i], subst, freshSet, emptyVars, nil); err != nil {
			return nil, nil, false
		}
	}
	resolveSubstTransitive(subst)

	out := make(map[string]ast.TypeAsserter, len(rule.TypeParams))
	var emptyRuleVars map[string]bool
	for _, tp := range rule.TypeParams {
		fn := freshNames[tp]
		bound, ok := subst[fn]
		if !ok || containsAnyFreshVar(bound, freshSet) {
			if !ok && emptyVars[fn] {
				if emptyRuleVars == nil {
					emptyRuleVars = make(map[string]bool)
				}
				emptyRuleVars[tp] = true
				continue
			}
			return nil, nil, false
		}
		out[tp] = bound
	}
	return out, emptyRuleVars, true
}

var _ = (*tokens.Token)(nil)
