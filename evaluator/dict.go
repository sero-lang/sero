package evaluator

import (
	"fmt"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

func resolveRuntimeProtocolForDictExpr(de *ast.DictExpr, env *ast.Environment) *ast.Protocol {
	if de == nil {
		return nil
	}
	if de.LiveProto != nil {
		return de.LiveProto
	}
	if de.BuiltinProto != "" {
		if p := resolveRuntimeBuiltinProtocol(env, de.BuiltinProto); p != nil {
			return p
		}
	}
	if de.OwnerName != "" {
		if raw, ok := env.Get(de.OwnerName); ok {
			if p, isProto := raw.(*ast.Protocol); isProto {
				if de.ModuleKey == "" || p.ModuleKey == de.ModuleKey {
					return p
				}
			}
		}
		if de.ModuleKey != "" {
			if mod, ok := moduleRegistery[de.ModuleKey]; ok && mod != nil {
				if exported, exists := mod.Exports[de.OwnerName]; exists {
					if p, isProto := exported.(*ast.Protocol); isProto {
						return p
					}
				}
			}
		}
		for _, p := range env.AllProtocols() {
			if p != nil && p.Name != nil && p.Name.Value == de.OwnerName &&
				(de.ModuleKey == "" || p.ModuleKey == de.ModuleKey) {
				return p
			}
		}
	}
	return nil
}

func lookupProtocolImplByKey(pf *ast.ProtocolFn, exactKey, dispatchKey string) *ast.ProtocolImpl {
	if pf == nil {
		return nil
	}
	if exactKey != "" {
		if impl, ok := pf.ExactImpls[exactKey]; ok {
			return impl
		}
	}
	if dispatchKey != "" {
		if impl, ok := pf.ByDispatchKey[dispatchKey]; ok {
			return impl
		}
	}
	return nil
}

// evalDictExpr evaluates a lowered *ast.DictExpr into a runtime *ast.ProtocolDict.
func evalDictExpr(de *ast.DictExpr, env *ast.Environment, tc *TaskCtx) (*ast.ProtocolDict, error) {
	if de == nil {
		return nil, &EvalError{ErrorMsg: "internal error: nil DictExpr"}
	}
	if de.VarName != "" {
		raw, ok := env.Get(de.VarName)
		if !ok {
			return nil, &EvalError{Token: de.Token, ErrorMsg: fmt.Sprintf("missing witness dictionary %s", de.VarName)}
		}
		dict, ok := raw.(*ast.ProtocolDict)
		if !ok {
			return nil, &EvalError{Token: de.Token, ErrorMsg: fmt.Sprintf("expected ProtocolDict in %s, got %s", de.VarName, ast.DescribeValueType(raw))}
		}
		for _, hop := range de.SuperPath {
			if dict.SuperDicts == nil {
				return nil, &EvalError{Token: de.Token, ErrorMsg: fmt.Sprintf("witness dictionary %s missing super-dictionary %s", dict.String(), hop)}
			}
			next, exists := dict.SuperDicts[hop]
			if !exists || next == nil {
				return nil, &EvalError{Token: de.Token, ErrorMsg: fmt.Sprintf("witness dictionary %s missing super-dictionary %s", dict.String(), hop)}
			}
			dict = next
		}
		return dict, nil
	}

	proto := resolveRuntimeProtocolForDictExpr(de, env)
	if proto == nil {
		return nil, &EvalError{Token: de.Token, ErrorMsg: fmt.Sprintf("cannot resolve protocol %s for witness dictionary", de.OwnerName)}
	}

	var subDictNodes []ast.Node
	if len(de.SubDicts) > 0 {
		subDictNodes = make([]ast.Node, len(de.SubDicts))
		for i, sub := range de.SubDicts {
			sd, err := evalDictExpr(sub, env, tc)
			if err != nil {
				return nil, err
			}
			subDictNodes[i] = sd
		}
	}

	var superDicts map[string]*ast.ProtocolDict
	if len(de.SuperDicts) > 0 {
		superDicts = make(map[string]*ast.ProtocolDict, len(de.SuperDicts))
		for k, sup := range de.SuperDicts {
			sd, err := evalDictExpr(sup, env, tc)
			if err != nil {
				return nil, err
			}
			superDicts[k] = sd
		}
	}

	methods := make(map[string]ast.Node, len(proto.MethodList))
	for _, spec := range proto.MethodList {
		pf := proto.Fns[spec.Name]
		impl := lookupProtocolImplByKey(pf, de.ExactKey, de.DispatchKey)
		if impl == nil {
			// Check env's merged protocol copy in case impl was added in the current module.
			for _, p := range env.AllProtocols() {
				if p != nil && p.SameIdentity(proto) {
					if altImpl := lookupProtocolImplByKey(p.Fns[spec.Name], de.ExactKey, de.DispatchKey); altImpl != nil {
						impl = altImpl
						break
					}
				}
			}
		}
		if impl == nil || impl.Fn == nil {
			return nil, &EvalError{
				Token:    de.Token,
				ErrorMsg: fmt.Sprintf("protocol %s.%s missing implementation for witness key %q", proto.Name.Value, spec.Name, de.DispatchKey),
			}
		}
		var callee ast.Node = impl.Fn
		if len(subDictNodes) > 0 && len(impl.DictConstraints) > 0 {
			prefix := subDictNodes
			if len(prefix) > len(impl.DictConstraints) {
				prefix = prefix[:len(impl.DictConstraints)]
			}
			callee = &ast.BoundArgsFn{
				Token:      de.Token,
				Callee:     impl.Fn,
				PrefixArgs: prefix,
				Type:       impl.Sig,
			}
		}
		methods[spec.Name] = callee
	}

	return &ast.ProtocolDict{
		Token:      de.Token,
		Protocol:   proto,
		Methods:    methods,
		SuperDicts: superDicts,
	}, nil
}

// evalDictMethodExpr evaluates a lowered *ast.DictMethodExpr, returning the callable
// method extracted from its witness dictionary.
func evalDictMethodExpr(dm *ast.DictMethodExpr, env *ast.Environment, tc *TaskCtx) (ast.Node, error) {
	dict, err := evalDictExpr(dm.Dict, env, tc)
	if err != nil {
		return nil, err
	}
	fn, ok := dict.Methods[dm.Method]
	if !ok || fn == nil {
		return nil, &EvalError{Token: dm.Token, ErrorMsg: fmt.Sprintf("witness dictionary %s has no method '%s'", dict.String(), dm.Method)}
	}
	return fn, nil
}

// evalBoundArgsExpr evaluates a lowered *ast.BoundArgsExpr into a *ast.BoundArgsFn.
func evalBoundArgsExpr(be *ast.BoundArgsExpr, env *ast.Environment, module *ast.Module, tc *TaskCtx) (ast.Node, error) {
	callee, err := evalRuntime(be.Callee, env, module, tc, false)
	if err != nil {
		return nil, err
	}
	prefix := make([]ast.Node, len(be.PrefixArgs))
	for i, arg := range be.PrefixArgs {
		val, err := evalRuntime(arg, env, module, tc, false)
		if err != nil {
			return nil, err
		}
		prefix[i] = val
	}
	return &ast.BoundArgsFn{
		Token:      be.Token,
		Callee:     callee,
		PrefixArgs: prefix,
		Type:       be.Type,
	}, nil
}

func applyBoundArgsFn(b *ast.BoundArgsFn, evaledArgs []ast.Node, callTok *tokens.Token, env *ast.Environment, tc *TaskCtx, tail bool) (ast.Node, error) {
	allArgs := make([]ast.Node, 0, len(b.PrefixArgs)+len(evaledArgs))
	allArgs = append(allArgs, b.PrefixArgs...)
	allArgs = append(allArgs, evaledArgs...)
	if fn, ok := b.Callee.(*ast.Fn); ok {
		return callFnOrBounce(fn, allArgs, callTok, env, tc, tail)
	}
	if nested, ok := b.Callee.(*ast.BoundArgsFn); ok {
		return applyBoundArgsFn(nested, allArgs, callTok, env, tc, tail)
	}
	return applyCallable(b.Callee, allArgs, callTok, env, tc)
}
