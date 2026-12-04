package evaluator

import (
	"fmt"
	"sort"

	"github.com/sero-lang/lm/ast"
)

func evalLet(node *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	pattern := ast.Car(node)
	value, err := evalRuntime(ast.Car(ast.Cdr(node)), env, nil)
	if err != nil {
		return nil, err
	}
	if err := bindIrrefutablePattern(pattern, value, env, module); err != nil {
		return nil, err
	}
	return value, nil
}

func evalLocal(first ast.Node, rest *ast.List, env *ast.Environment) (ast.Node, error) {
	if len(rest.Value) < 2 {
		return nil, &EvalError{Token: first.GetToken(), ErrorMsg: "local requires a binding vector and at least one body expression"}
	}
	bindVec, ok := rest.Value[0].(*ast.Vector)
	if !ok {
		return nil, &EvalError{Token: rest.Value[0].GetToken(), ErrorMsg: fmt.Sprintf("local requires a binding vector [...], got %T", rest.Value[0])}
	}
	if len(bindVec.Value)%2 != 0 {
		return nil, &EvalError{Token: bindVec.GetToken(), ErrorMsg: "local binding vector requires an even number of forms (pattern/value pairs)"}
	}

	localEnv := ast.ExtendEnvironment(env)
	for i := 0; i < len(bindVec.Value); i += 2 {
		pat := bindVec.Value[i]
		val, err := evalRuntime(bindVec.Value[i+1], localEnv, nil)
		if err != nil {
			return nil, err
		}
		if err := bindIrrefutablePattern(pat, val, localEnv, nil); err != nil {
			return nil, err
		}
	}

	var result ast.Node
	for _, exp := range rest.Value[1:] {
		val, err := evalRuntime(exp, localEnv, nil)
		if err != nil {
			return nil, err
		}
		result = val
	}
	return result, nil
}

func bindIrrefutablePattern(pattern ast.Node, value ast.Node, env *ast.Environment, module *ast.Module) error {
	switch p := pattern.(type) {
	case *ast.Symbol:
		if p.Value == "_" {
			return nil
		}
		value = preserveConcreteBindingType(p, value)
		if _, err := env.Set(p.Value, value); err != nil {
			return &EvalError{Token: p.GetToken(), ErrorMsg: err.Error()}
		}
		if module != nil {
			module.Exports[p.Value] = value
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
			if err := bindIrrefutablePattern(p.Entries[k].Value, entry.Value, env, module); err != nil {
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
			if err := bindIrrefutablePattern(elem, vec.Value[i], env, module); err != nil {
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
		return bindIrrefutablePattern(p.Value[1], inner, env, module)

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

// preserveConcreteBindingType preserves concrete static FnType / NominalType / VecType
// inferred in Phase 2 on closure, erased generic nominal values, or vectors stored in
// let/local bindings (e.g. across REPL lines).
func preserveConcreteBindingType(sym *ast.Symbol, value ast.Node) ast.Node {
	if sym.Type == nil || ast.ContainsTypeVar(sym.Type) {
		return value
	}
	switch v := value.(type) {
	case *ast.Fn:
		if ft, isFnT := sym.Type.(*ast.FnType); isFnT && (v.Type == nil || ast.ContainsTypeVar(v.Type)) {
			cp := *v
			cp.Type = ft
			return &cp
		}
	case *ast.BoundMethod:
		if ft, isFnT := sym.Type.(*ast.FnType); isFnT {
			cp := *v
			cp.Type = ft
			return &cp
		}
	case *ast.NominalValue:
		if nt, isNT := sym.Type.(*ast.NominalType); isNT && v.Type == nil && nt.Def == v.Def {
			cp := *v
			cp.Type = nt
			return &cp
		}
	case *ast.Vector:
		if vt, isVecT := sym.Type.(*ast.VecType); isVecT && (v.Type == nil || v.Type == ast.AVecType || ast.ContainsTypeVar(v.Type)) {
			cp := *v
			cp.Type = vt
			return &cp
		}
	}
	return value
}
