package evaluator

import (
	"context"
	"fmt"

	"github.com/sero-lang/lm/ast"
)

func boolNode(v bool) *ast.Boolean {
	return &ast.Boolean{Value: v, Type: ast.ABoolType}
}

func intEqNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.Number)
	b, okB := args[1].(*ast.Number)
	if !okA || !okB {
		return boolNode(false), nil
	}
	return boolNode(a.Value == b.Value), nil
}

func strEqNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.String)
	b, okB := args[1].(*ast.String)
	if !okA || !okB {
		return boolNode(false), nil
	}
	return boolNode(a.Value == b.Value), nil
}

func boolEqNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.Boolean)
	b, okB := args[1].(*ast.Boolean)
	if !okA || !okB {
		return boolNode(false), nil
	}
	return boolNode(a.Value == b.Value), nil
}

func nilEqNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	_, okA := args[0].(*ast.Nil)
	_, okB := args[1].(*ast.Nil)
	return boolNode(okA && okB), nil
}

func enumEqNative(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.EnumValue)
	b, okB := args[1].(*ast.EnumValue)
	if !okA || !okB || a.Def != b.Def || a.Variant != b.Variant || len(a.Args) != len(b.Args) {
		return boolNode(false), nil
	}
	for i := range a.Args {
		res, err := applyProtocolFn(pf, []ast.Node{a.Args[i], b.Args[i]}, nil, env, nil, false)
		if err != nil {
			return nil, err
		}
		eqBool, ok := res.(*ast.Boolean)
		if !ok {
			return nil, fmt.Errorf("=: expected Bool from enum payload equality, got %s", ast.DescribeValueType(res))
		}
		if !eqBool.Value {
			return boolNode(false), nil
		}
	}
	return boolNode(true), nil
}

func symbolEqNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.Symbol)
	b, okB := args[1].(*ast.Symbol)
	if !okA || !okB {
		return boolNode(false), nil
	}
	return boolNode(a.Value == b.Value), nil
}

func keywordEqNative(_ *ast.ProtocolFn, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.Keyword)
	b, okB := args[1].(*ast.Keyword)
	if !okA || !okB {
		return boolNode(false), nil
	}
	return boolNode(a.Value == b.Value), nil
}

func listEqNative(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.List)
	b, okB := args[1].(*ast.List)
	if !okA || !okB || len(a.Value) != len(b.Value) {
		return boolNode(false), nil
	}
	for i := range a.Value {
		res, err := applyProtocolFn(pf, []ast.Node{a.Value[i], b.Value[i]}, nil, env, nil, false)
		if err != nil {
			return nil, err
		}
		eqBool, ok := res.(*ast.Boolean)
		if !ok {
			return nil, fmt.Errorf("=: expected Bool from element equality, got %s", ast.DescribeValueType(res))
		}
		if !eqBool.Value {
			return boolNode(false), nil
		}
	}
	return boolNode(true), nil
}

func vecEqNative(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.Vector)
	b, okB := args[1].(*ast.Vector)
	if !okA || !okB || len(a.Value) != len(b.Value) {
		return boolNode(false), nil
	}
	for i := range a.Value {
		res, err := applyProtocolFn(pf, []ast.Node{a.Value[i], b.Value[i]}, nil, env, nil, false)
		if err != nil {
			return nil, err
		}
		eqBool, ok := res.(*ast.Boolean)
		if !ok {
			return nil, fmt.Errorf("=: expected Bool from element equality, got %s", ast.DescribeValueType(res))
		}
		if !eqBool.Value {
			return boolNode(false), nil
		}
	}
	return boolNode(true), nil
}

func structEqNative(pf *ast.ProtocolFn, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	a, okA := args[0].(*ast.Struct)
	b, okB := args[1].(*ast.Struct)
	if !okA || !okB || len(a.Entries) != len(b.Entries) {
		return boolNode(false), nil
	}
	for k, ae := range a.Entries {
		be, exists := b.Entries[k]
		if !exists {
			return boolNode(false), nil
		}
		res, err := applyProtocolFn(pf, []ast.Node{ae.Value, be.Value}, nil, env, nil, false)
		if err != nil {
			return nil, err
		}
		eqBool, ok := res.(*ast.Boolean)
		if !ok {
			return nil, fmt.Errorf("=: expected Bool from field %s equality, got %s", k, ast.DescribeValueType(res))
		}
		if !eqBool.Value {
			return boolNode(false), nil
		}
	}
	return boolNode(true), nil
}

func builtinEqHandlers() *ast.BuiltinEqHandlers {
	return &ast.BuiltinEqHandlers{
		Int:     intEqNative,
		Str:     strEqNative,
		Bool:    boolEqNative,
		Nil:     nilEqNative,
		Symbol:  symbolEqNative,
		Keyword: keywordEqNative,
		List:    listEqNative,
		Vec:     vecEqNative,
		Struct:  structEqNative,
		Option:  enumEqNative,
		Result:  enumEqNative,
	}
}

func resolveRuntimeEqProtocol(env *ast.Environment) *ast.Protocol {
	if env == nil {
		return nil
	}
	if raw, ok := env.Get("Eq"); ok {
		if p, isProto := raw.(*ast.Protocol); isProto && p.IsBuiltinEq {
			return p
		}
	}
	for _, p := range env.AllProtocols() {
		if p != nil && p.IsBuiltinEq {
			return p
		}
	}
	return nil
}

func evalEqBuiltin(defaultEq *ast.Protocol) ast.BuiltInCtxFn {
	return func(ctx context.Context, args []ast.Node, env *ast.Environment) (ast.Node, error) {
		tc := TaskCtxFromContext(ctx)
		eqProto := resolveRuntimeEqProtocol(env)
		if eqProto == nil {
			eqProto = defaultEq
		}
		pf := eqProto.Fns["="]
		if len(args) == 2 {
			return applyProtocolFn(pf, args, nil, env, tc, false)
		}
		for i := 1; i < len(args); i++ {
			res, err := applyProtocolFn(pf, []ast.Node{args[i-1], args[i]}, nil, env, tc, false)
			if err != nil {
				return nil, err
			}
			eqBool, ok := res.(*ast.Boolean)
			if !ok {
				return nil, fmt.Errorf("=: expected Bool, got %s", ast.DescribeValueType(res))
			}
			if !eqBool.Value {
				return boolNode(false), nil
			}
		}
		return boolNode(true), nil
	}
}

// MergeModuleProtocols imports protocols from mod into env, merging any built-in
// `Eq` impls into env's built-in `Eq` protocol rather than registering duplicate `Eq` entries.
func MergeModuleProtocols(env *ast.Environment, mod *ast.Module) {
	if env == nil || mod == nil {
		return
	}
	dstEq := resolveRuntimeEqProtocol(env)
	for _, p := range mod.Protocols {
		if p == nil {
			continue
		}
		if p.IsBuiltinEq && dstEq != nil {
			ast.MergeBuiltinProtocolImpls(dstEq, p)
			continue
		}
		env.RegisterProtocol(p)
	}
}

// ImportCoreModulePresets copies core's auto-imported bindings and clones non-builtin
// protocols into env so REPL sessions and tests never mutate the cached core module.
func ImportCoreModulePresets(env *ast.Environment, coreMod *ast.Module, names []string) {
	if env == nil || coreMod == nil {
		return
	}
	clonedProtos := make(map[*ast.Protocol]*ast.Protocol)
	for _, name := range names {
		exp, ok := coreMod.Exports[name]
		if !ok {
			continue
		}
		if p, isProto := exp.(*ast.Protocol); isProto && !p.IsBuiltinEq {
			cp, seen := clonedProtos[p]
			if !seen {
				cp = p.Clone()
				clonedProtos[p] = cp
			}
			exp = cp
		}
		env.Set(name, exp)
	}
	dstEq := resolveRuntimeEqProtocol(env)
	for _, p := range coreMod.Protocols {
		if p == nil {
			continue
		}
		if p.IsBuiltinEq && dstEq != nil {
			ast.MergeBuiltinProtocolImpls(dstEq, p)
			continue
		}
		if cp, ok := clonedProtos[p]; ok {
			env.RegisterProtocol(cp)
		} else {
			env.RegisterProtocol(p.Clone())
		}
	}
}

func runtimeSameDispatchKind(a, b ast.Node) bool {
	if a == nil || b == nil {
		return a == b
	}
	na, aNom := a.(*ast.NominalValue)
	nb, bNom := b.(*ast.NominalValue)
	if aNom || bNom {
		return aNom && bNom && na.Def == nb.Def
	}
	ea, aEnum := a.(*ast.EnumValue)
	eb, bEnum := b.(*ast.EnumValue)
	if aEnum || bEnum {
		return aEnum && bEnum && ea.Def == eb.Def
	}
	ta, _ := ast.RuntimeTypeTag(a)
	tb, _ := ast.RuntimeTypeTag(b)
	return ta == tb
}
