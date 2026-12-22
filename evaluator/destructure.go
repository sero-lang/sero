package evaluator

import (
	"fmt"
	"sort"

	"github.com/sero-lang/sero/ast"
)

func evalDef(args []ast.Node, env *ast.Environment, module *ast.Module, tc *TaskCtx) (ast.Node, error) {
	pd, hasDoc := env.PopPendingDoc()
	var doc string
	if hasDoc {
		doc = pd.Text
	}
	var pattern, valExpr ast.Node
	if len(args) >= 1 {
		pattern = args[0]
	}
	if len(args) >= 2 {
		valExpr = args[1]
	}
	value, err := evalRuntime(valExpr, env, nil, tc, false)
	if err != nil {
		return nil, err
	}
	if err := bindIrrefutablePatternWithDoc(pattern, value, env, module, doc, hasDoc); err != nil {
		return nil, err
	}
	return value, nil
}

func evalLet(first ast.Node, args []ast.Node, env *ast.Environment, tc *TaskCtx, tail bool) (ast.Node, error) {
	if len(args) < 2 {
		return nil, &EvalError{Token: first.GetToken(), ErrorMsg: "let requires a binding vector and at least one body expression"}
	}
	bindVec, ok := args[0].(*ast.Vector)
	if !ok {
		return nil, &EvalError{Token: args[0].GetToken(), ErrorMsg: fmt.Sprintf("let requires a binding vector [...], got %T", args[0])}
	}
	if len(bindVec.Value)%2 != 0 {
		return nil, &EvalError{Token: bindVec.GetToken(), ErrorMsg: "let binding vector requires an even number of forms (pattern/value pairs)"}
	}

	letEnv := ast.ExtendEnvironmentWithCap(env, len(bindVec.Value)/2)
	for i := 0; i < len(bindVec.Value); i += 2 {
		pat := bindVec.Value[i]
		val, err := evalRuntime(bindVec.Value[i+1], letEnv, nil, tc, false)
		if err != nil {
			return nil, err
		}
		if err := bindIrrefutablePattern(pat, val, letEnv, nil); err != nil {
			return nil, err
		}
	}

	body := args[1:]
	if !exprSliceMutatesEnv(body) {
		letEnv.Freeze()
	}
	last := len(body) - 1
	var result ast.Node
	for i, exp := range body {
		val, err := evalRuntime(exp, letEnv, nil, tc, tail && i == last)
		if err != nil {
			return nil, err
		}
		result = val
	}
	return result, nil
}

func bindIrrefutablePattern(pattern ast.Node, value ast.Node, env *ast.Environment, module *ast.Module) error {
	return bindIrrefutablePatternWithDoc(pattern, value, env, module, "", false)
}

func bindIrrefutablePatternWithDoc(pattern ast.Node, value ast.Node, env *ast.Environment, module *ast.Module, doc string, hasDoc bool) error {
	switch p := pattern.(type) {
	case *ast.Symbol:
		if p.Value == "_" {
			return nil
		}
		value = preserveConcreteBindingType(p, value, env)
		if _, err := env.Set(p.Value, value); err != nil {
			return &EvalError{Token: p.GetToken(), ErrorMsg: err.Error()}
		}
		if hasDoc {
			env.SetBindingDoc(p.Value, doc)
		}
		if module != nil {
			module.Exports[p.Value] = value
			if hasDoc {
				module.SetDoc(p.Value, doc)
			}
		}
		return nil

	case *ast.Struct:
		s := unwrapRuntimeStruct(value)
		if s == nil {
			return &EvalError{Token: p.GetToken(), ErrorMsg: fmt.Sprintf("cannot destructure struct pattern against %s", ast.DescribeValueType(value))}
		}
		keys := make([]string, 0, len(p.Entries))
		for k := range p.Entries {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			entry, exists := s.Entries[k]
			if !exists {
				return &EvalError{Token: p.Entries[k].Key.GetToken(), ErrorMsg: fmt.Sprintf("struct has no field %s", k)}
			}
			if err := bindIrrefutablePatternWithDoc(p.Entries[k].Value, entry.Value, env, module, doc, hasDoc); err != nil {
				return err
			}
		}
		return nil

	case *ast.Vector:
		vec, ok := value.(*ast.Vector)
		if !ok || len(vec.Value) != len(p.Value) {
			return &EvalError{Token: p.GetToken(), ErrorMsg: fmt.Sprintf("cannot destructure vector pattern of length %d against %s", len(p.Value), ast.DescribeValueType(value))}
		}
		for i, elem := range p.Value {
			if err := bindIrrefutablePatternWithDoc(elem, vec.Value[i], env, module, doc, hasDoc); err != nil {
				return err
			}
		}
		return nil

	case *ast.List:
		if len(p.Value) != 2 {
			return &EvalError{Token: nodeToken(p, nil), ErrorMsg: "invalid destructuring pattern: expected (Type pattern)"}
		}
		nv, ok := value.(*ast.NominalValue)
		if !ok {
			return &EvalError{Token: nodeToken(p, nil), ErrorMsg: fmt.Sprintf("cannot destructure nominal pattern against %s", ast.DescribeValueType(value))}
		}
		inner := ast.Node(nv)
		if !nv.Def.IsStruct {
			inner = nv.Value
		}
		return bindIrrefutablePatternWithDoc(p.Value[1], inner, env, module, doc, hasDoc)

	default:
		return &EvalError{Token: pattern.GetToken(), ErrorMsg: fmt.Sprintf("unsupported binding pattern %s", pattern.String())}
	}
}

func unwrapRuntimeStruct(value ast.Node) *ast.Struct {
	switch v := value.(type) {
	case *ast.Struct:
		return v
	case *ast.NominalValue:
		if v.Def.IsStruct {
			if s, ok := v.Value.(*ast.Struct); ok {
				return s
			}
		}
	}
	return nil
}

// preserveConcreteBindingType preserves concrete static FnType / NominalType / VecType /
// StructType inferred in Phase 2 on closure, erased generic nominal values, vectors, or
// structs stored in def/let bindings (e.g. across REPL lines).
func preserveConcreteBindingType(sym *ast.Symbol, value ast.Node, env *ast.Environment) ast.Node {
	if sym.Type == nil || ast.ContainsTypeVar(sym.Type) {
		return value
	}
	resolved := rebindRuntimeNominalTypes(sym.Type, env)
	switch v := value.(type) {
	case *ast.Fn:
		if ft, isFnT := resolved.(*ast.FnType); isFnT && (v.Type == nil || ast.ContainsTypeVar(v.Type)) {
			cp := *v
			cp.Type = ft
			return &cp
		}
	case *ast.PartialFn:
		if ft, isFnT := resolved.(*ast.FnType); isFnT {
			cp := *v
			cp.Type = ft
			return &cp
		}
	case *ast.NominalValue:
		if nt, isNT := resolved.(*ast.NominalType); isNT && v.Type == nil && nt.Def == v.Def {
			cp := *v
			cp.Type = nt
			return &cp
		}
	case *ast.EnumValue:
		if et, isET := resolved.(*ast.EnumType); isET && et.Def == v.Def && (v.Type == nil || ast.HasWildcardTypeArgs(v.Type)) {
			cp := *v
			cp.Type = et
			return &cp
		}
	case *ast.Vector:
		if vt, isVecT := resolved.(*ast.VecType); isVecT && (v.Type == nil || v.Type == ast.AVecType || ast.ContainsTypeVar(v.Type)) {
			cp := *v
			cp.Type = vt
			return &cp
		}
	case *ast.Struct:
		if st, isST := resolved.(*ast.StructType); isST && st.Entries != nil && (v.Type == nil || v.Type == ast.AAnyStructType || ast.ContainsTypeVar(v.Type)) {
			cp := *v
			cp.Type = st
			return &cp
		}
	case *ast.Map:
		if mt, isMT := resolved.(*ast.MapType); isMT && (v.Type == nil || v.Type == ast.AMapType || ast.ContainsTypeVar(v.Type)) {
			cp := *v
			cp.Type = mt
			return &cp
		}
	case *ast.AtomValue:
		if at, isAT := resolved.(*ast.AtomType); isAT && at.ElementType != nil && (v.Type == nil || v.Type == ast.AAtomType || ast.ContainsTypeVar(v.Type)) {
			cp := *v
			cp.Type = at
			return &cp
		}
	case *ast.ChanValue:
		if ct, isCT := resolved.(*ast.ChanType); isCT && ct.ElementType != nil && (v.Type == nil || v.Type == ast.AChanType || ast.ContainsTypeVar(v.Type)) {
			cp := *v
			cp.Type = ct
			return &cp
		}
	case *ast.ScopeValue:
		if st, isST := resolved.(*ast.ScopeType); isST && st.ErrorType != nil && (v.Type == nil || v.Type == ast.AScopeType || ast.ContainsTypeVar(v.Type)) {
			cp := *v
			cp.Type = st
			return &cp
		}
	case *ast.TaskValue:
		if tt, isTT := resolved.(*ast.TaskType); isTT && tt.ElementType != nil && (v.Type == nil || v.Type == ast.ATaskType || ast.ContainsTypeVar(v.Type)) {
			cp := *v
			cp.Type = tt
			return &cp
		}
	case *ast.SelectCaseValue:
		if st, isST := resolved.(*ast.SelectCaseType); isST && st.ResultType != nil && (v.Type == nil || v.Type == ast.ASelectCaseType || ast.ContainsTypeVar(v.Type)) {
			cp := *v
			cp.Type = st
			return &cp
		}
	}
	return value
}

// rebindRuntimeNominalTypes replaces any Phase 2 temporary *ast.NominalDef pointers
// stamped onto AST types (e.g. anonymous fn types or binding hints) with Phase 3's
// live *ast.NominalDef from env when both originated from the exact same parsed symbol.
func rebindRuntimeNominalTypes(t ast.TypeAsserter, env *ast.Environment) ast.TypeAsserter {
	if t == nil || env == nil {
		return t
	}
	return rebindRuntimeNominalTypesRec(t, env, make(map[ast.TypeAsserter]bool))
}

func rebindRuntimeNominalTypesRec(t ast.TypeAsserter, env *ast.Environment, seen map[ast.TypeAsserter]bool) ast.TypeAsserter {
	if t == nil {
		return nil
	}
	switch v := t.(type) {
	case *ast.NominalType:
		def := v.Def
		if def != nil && def.Name != nil {
			if raw, ok := env.Get(def.Name.Value); ok {
				switch live := raw.(type) {
				case *ast.NominalType:
					if live.Def != nil && live.Def.Name == def.Name {
						def = live.Def
					}
				case *ast.NominalDef:
					if live.Name == def.Name {
						def = live
					}
				}
			}
		}
		if len(v.TypeArgs) == 0 {
			if def != v.Def && def.ZeroType != nil {
				return def.ZeroType
			}
			return v
		}
		changed := def != v.Def
		args := make([]ast.TypeAsserter, len(v.TypeArgs))
		for i, a := range v.TypeArgs {
			na := rebindRuntimeNominalTypesRec(a, env, seen)
			if na != a {
				changed = true
			}
			args[i] = na
		}
		if !changed {
			return v
		}
		return &ast.NominalType{Token: v.Token, Def: def, TypeArgs: args}

	case *ast.EnumType:
		def := v.Def
		if def != nil && def.Name != nil {
			if raw, ok := env.Get(def.Name.Value); ok {
				switch live := raw.(type) {
				case *ast.EnumType:
					if live.Def != nil && live.Def.Name == def.Name {
						def = live.Def
					}
				case *ast.EnumDef:
					if live.Name == def.Name {
						def = live
					}
				}
			}
		}
		if len(v.TypeArgs) == 0 {
			if def != v.Def && def.ZeroType != nil {
				return def.ZeroType
			}
			return v
		}
		changed := def != v.Def
		args := make([]ast.TypeAsserter, len(v.TypeArgs))
		for i, a := range v.TypeArgs {
			na := rebindRuntimeNominalTypesRec(a, env, seen)
			if na != a {
				changed = true
			}
			args[i] = na
		}
		if !changed {
			return v
		}
		return &ast.EnumType{Token: v.Token, Def: def, TypeArgs: args}

	case *ast.FnType:
		changed := false
		args := make([]ast.TypeAsserter, len(v.Args))
		for i, a := range v.Args {
			na := rebindRuntimeNominalTypesRec(a, env, seen)
			if na != a {
				changed = true
			}
			args[i] = na
		}
		ret := rebindRuntimeNominalTypesRec(v.ReturnType, env, seen)
		if ret != v.ReturnType {
			changed = true
		}
		if !changed {
			return v
		}
		return &ast.FnType{
			Token:       v.Token,
			TypeParams:  v.TypeParams,
			Constraints: v.Constraints,
			Args:        args,
			ReturnType:  ret,
		}

	case *ast.VariadicType:
		el := rebindRuntimeNominalTypesRec(v.ElementType, env, seen)
		if el == v.ElementType {
			return v
		}
		return &ast.VariadicType{Token: v.Token, ElementType: el}

	case *ast.ListType:
		el := rebindRuntimeNominalTypesRec(v.ElementType, env, seen)
		if el == v.ElementType {
			return v
		}
		return &ast.ListType{Token: v.Token, ElementType: el}

	case *ast.VecType:
		el := rebindRuntimeNominalTypesRec(v.ElementType, env, seen)
		if el == v.ElementType {
			return v
		}
		return &ast.VecType{Token: v.Token, ElementType: el}

	case *ast.VecLiteralType:
		changed := false
		elems := make([]ast.TypeAsserter, len(v.ElementType))
		for i, e := range v.ElementType {
			ne := rebindRuntimeNominalTypesRec(e, env, seen)
			if ne != e {
				changed = true
			}
			elems[i] = ne
		}
		if !changed {
			return v
		}
		return &ast.VecLiteralType{Token: v.Token, ElementType: elems}

	case *ast.StructType:
		if v.Entries == nil {
			return v
		}
		changed := false
		entries := make(map[string]*ast.FieldType, len(v.Entries))
		for k, ft := range v.Entries {
			nt := rebindRuntimeNominalTypesRec(ft.Type, env, seen)
			if nt != ft.Type {
				changed = true
				entries[k] = &ast.FieldType{Field: ft.Field, Type: nt, Doc: ft.Doc}
			} else {
				entries[k] = ft
			}
		}
		if !changed {
			return v
		}
		return &ast.StructType{Token: v.Token, Entries: entries}

	case *ast.Union:
		if v == ast.ExpType || seen[v] {
			return v
		}
		seen[v] = true
		defer delete(seen, v)
		changed := false
		variants := make([]ast.TypeAsserter, len(v.Variants))
		for i, vr := range v.Variants {
			nv := rebindRuntimeNominalTypesRec(vr, env, seen)
			if nv != vr {
				changed = true
			}
			variants[i] = nv
		}
		if !changed {
			return v
		}
		return &ast.Union{Token: v.Token, Variants: variants}

	case *ast.MapType:
		k := rebindRuntimeNominalTypesRec(v.KeyType, env, seen)
		val := rebindRuntimeNominalTypesRec(v.ValueType, env, seen)
		if k == v.KeyType && val == v.ValueType {
			return v
		}
		return &ast.MapType{Token: v.Token, KeyType: k, ValueType: val}

	case *ast.AtomType:
		el := rebindRuntimeNominalTypesRec(v.ElementType, env, seen)
		if el == v.ElementType {
			return v
		}
		return &ast.AtomType{Token: v.Token, ElementType: el}

	case *ast.ChanType:
		el := rebindRuntimeNominalTypesRec(v.ElementType, env, seen)
		if el == v.ElementType {
			return v
		}
		return &ast.ChanType{Token: v.Token, ElementType: el}

	case *ast.ScopeType:
		er := rebindRuntimeNominalTypesRec(v.ErrorType, env, seen)
		if er == v.ErrorType {
			return v
		}
		return &ast.ScopeType{Token: v.Token, ErrorType: er}

	case *ast.TaskType:
		el := rebindRuntimeNominalTypesRec(v.ElementType, env, seen)
		if el == v.ElementType {
			return v
		}
		return &ast.TaskType{Token: v.Token, ElementType: el}

	case *ast.SelectCaseType:
		res := rebindRuntimeNominalTypesRec(v.ResultType, env, seen)
		if res == v.ResultType {
			return v
		}
		return &ast.SelectCaseType{Token: v.Token, ResultType: res}

	default:
		return t
	}
}
