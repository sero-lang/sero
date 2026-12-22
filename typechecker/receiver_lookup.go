package typechecker

import (
	"sort"
	"strings"

	"github.com/sero-lang/sero/ast"
)

// collectProtocolFnsForType returns all candidate *ast.ProtocolFns with methodName
// that could apply to recvType, along with whether the candidate matches recvType.
func collectProtocolFnsForType(recvType ast.TypeAsserter, methodName string, env *TypeEnv) (matched []*ast.ProtocolFn, knownProtoNames []string) {
	seenPF := make(map[*ast.ProtocolFn]bool)
	var allCandidates []*ast.ProtocolFn
	addCandidate := func(pf *ast.ProtocolFn) {
		if pf == nil {
			return
		}
		if pf.Protocol != nil {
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
			case *ast.EnumType:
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
	if p, ok := recvType.(*ast.Protocol); ok && p.SameIdentity(pf.Protocol) {
		return true
	}
	// Active constraint on a rigid TypeVar (`where (Printable a)` or `where (FromJson a)`).
	if ast.ContainsTypeVar(recvType) {
		for _, cs := range expandAllActiveConstraints(env) {
			if !constraintMatchesProtocol(cs, pf.Protocol) || len(cs.Args) != len(pf.Protocol.TypeParams) {
				continue
			}
			if pf.Spec.IsAssociated() {
				if len(cs.Args) == 1 && ast.TypeKey(cs.Args[0]) == ast.TypeKey(recvType) {
					return true
				}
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
			var sig *ast.FnType
			if pf.Spec.TemplateSig != nil {
				sig = instantiateMethodTemplateSig(pf.Spec, pf.Protocol.TypeParams, cs.Args, outerSet)
			} else {
				var err error
				sig, err = EvalGenericFnType(pf.GetToken(), &ast.Symbol{Value: pf.Name}, pf.Spec.RawArgs, pf.Spec.RawReturn, pf.Spec.RawWhere, typeEnv, outerSet)
				if err != nil {
					continue
				}
			}
			if sig == nil || len(sig.Args) == 0 {
				continue
			}
			tmp := &Checker{}
			inst, freshVars := tmp.InstantiateFnType(sig)
			if err := tmp.unify(inst.Args[0], recvType, make(map[string]ast.TypeAsserter), freshVars, make(map[string]bool), env); err == nil {
				return true
			}
		}
	}
	// Built-in protocols (Eq, ToStr) on Unions (including Expr, Tree) and concrete unnamed Structs:
	// Unions match when all variants satisfy proto; concrete unnamed structs match so
	// checkProtocolCall / resolveBoundProtocolSig can report field-level diagnostics.
	if pf.Protocol != nil && pf.Protocol.IsBuiltin() {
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
		if !pf.Spec.IsAssociated() {
			return false
		}
		for _, impl := range pf.AllImpls {
			if len(impl.DispatchTypes) == 0 {
				continue
			}
			pat := impl.DispatchTypes[0]
			if _, isUnion := pat.(*ast.Union); isUnion {
				if ast.TypeKey(t) == ast.TypeKey(pat) {
					return true
				}
				continue
			}
			if ast.MatchesDispatchPattern(t, pat) {
				return true
			}
		}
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
