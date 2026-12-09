package evaluator

import (
	"fmt"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
	"github.com/sero-lang/lm/typechecker"
)

// anno greet [Str] Str
// anno greet (Fn [Str] Str)
// anno pred (Pred a)
func evalAnno(node ast.Node, rest *ast.List, env *ast.Environment) (ast.Node, error) {
	nameSym, fnType, err := typechecker.EvalAnnoFnType(node, rest, typechecker.FromEnvDirect(env))
	if err != nil {
		return nil, err
	}
	if err := env.SetAnno(nameSym.Value, fnType); err != nil {
		return nil, &EvalError{Token: nameSym.GetToken(), ErrorMsg: err.Error()}
	}
	return fnType, nil
}

func evalUnwrap(node ast.Node, rest *ast.List, env *ast.Environment, tc *TaskCtx) (ast.Node, error) {
	if len(rest.Value) != 1 {
		return nil, &EvalError{Token: node.GetToken(), ErrorMsg: "unwrap requires 1 argument"}
	}
	val, err := evalRuntime(rest.Value[0], env, nil, tc, false)
	if err != nil {
		return nil, err
	}
	nv, ok := val.(*ast.NominalValue)
	if !ok {
		return nil, &EvalError{Token: node.GetToken(), ErrorMsg: fmt.Sprintf("unwrap expects a nominal struct or type value, got %s", ast.DescribeValueType(val))}
	}
	return nv.Value, nil
}

func evalFn(form *ast.List, node ast.Node, l *ast.List, env *ast.Environment) (ast.Node, error) {
	if len(l.Value) < 2 {
		return nil, &EvalError{Token: node.GetToken(), ErrorMsg: "fn requires a parameter vector and body"}
	}
	argsNode := l.Value[0]
	paramPats, normArgs, hasSpread, err := ast.ParseParamPatterns(argsNode, nil)
	if err != nil {
		return nil, &EvalError{Token: argsNode.GetToken(), ErrorMsg: fmt.Sprintf("fn: %v", err)}
	}
	var fnType ast.TypeAsserter
	if ft, ok := form.GetType().(*ast.FnType); ok {
		fnType = rebindRuntimeNominalTypes(ft, env)
	}
	return &ast.Fn{
		Token:     node.GetToken(),
		Name:      "",
		Args:      argsNode,
		Body:      ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, ast.Cdr(l)),
		Env:       env,
		Type:      fnType,
		ParamPats: paramPats,
		NormArgs:  normArgs,
		HasSpread: hasSpread,
	}, nil
}

func evalDefn(node ast.Node, l *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	name := ast.Car(l).String()
	typeAsserter, ok := env.PopAnno(name)
	if !ok {
		return nil, &EvalError{
			Token:    node.GetToken(),
			ErrorMsg: fmt.Sprintf("Undeclared function %s, define its type first using 'anno'", name),
		}
	}
	fnType, _ := typeAsserter.(*ast.FnType)
	argsNode := ast.Car(ast.Cdr(l))
	paramPats, normArgs, hasSpread, err := ast.ParseParamPatterns(argsNode, fnType)
	if err != nil {
		return nil, &EvalError{Token: argsNode.GetToken(), ErrorMsg: fmt.Sprintf("defn %s: %v", name, err)}
	}
	fnDef := &ast.Fn{
		Token:     node.GetToken(),
		Name:      name,
		Args:      argsNode,
		Body:      ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, ast.Cdr(ast.Cdr(l))),
		Env:       env,
		Type:      typeAsserter,
		ParamPats: paramPats,
		NormArgs:  normArgs,
		HasSpread: hasSpread,
	}
	if _, err := env.Set(name, fnDef); err != nil {
		return nil, &EvalError{Token: node.GetToken(), ErrorMsg: err.Error()}
	}
	if module != nil {
		module.Exports[name] = fnDef
	}
	return fnDef, nil
}

func evalDefMacro(form *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	macro, err := buildMacroNode(form, env)
	if err != nil {
		return nil, err
	}
	env.Unset(macro.Name.String())
	env.Set(macro.Name.String(), macro)

	// only register top level defs
	if module != nil {
		module.Exports[macro.Name.TokenLiteral()] = macro
	}

	return macro, nil
}

func evalStructDef(node ast.Node, rest *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	def, err := typechecker.BuildStructDef(node, rest, typechecker.FromEnvDirect(env))
	if err != nil {
		return nil, err
	}
	return registerNominalDef(def, env, module)
}

func evalType(node ast.Node, rest *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	def, err := typechecker.BuildNominalTypeDef(node, rest, typechecker.FromEnvDirect(env))
	if err != nil {
		return nil, err
	}
	return registerNominalDef(def, env, module)
}

func evalEnum(node ast.Node, rest *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	def, err := typechecker.BuildEnumDef(node, rest, typechecker.FromEnvDirect(env))
	if err != nil {
		return nil, err
	}
	var bound ast.Node = def
	if def.ZeroType != nil {
		bound = def.ZeroType
	}
	if _, err := env.Set(def.Name.Value, bound); err != nil {
		return nil, &EvalError{Token: def.Name.GetToken(), ErrorMsg: err.Error()}
	}
	if module != nil {
		module.Exports[def.Name.Value] = bound
	}
	for _, v := range def.Variants {
		vv := def.VariantValue(v, v.Token)
		if _, err := env.Set(v.Name, vv); err != nil {
			return nil, &EvalError{Token: v.Token, ErrorMsg: err.Error()}
		}
		if module != nil {
			module.Exports[v.Name] = vv
		}
	}
	return bound, nil
}

func registerNominalDef(def *ast.NominalDef, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	var bound ast.Node = def
	if def.ZeroType != nil {
		bound = def.ZeroType
	}
	if _, err := env.Set(def.Name.Value, bound); err != nil {
		return nil, &EvalError{Token: def.Name.GetToken(), ErrorMsg: err.Error()}
	}
	if module != nil {
		module.Exports[def.Name.Value] = bound
	}
	return bound, nil
}

func evalAlias(node ast.Node, rest *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	al, err := typechecker.BuildAliasDef(node, rest, typechecker.FromEnvDirect(env))
	if err != nil {
		return nil, err
	}
	if _, err := env.Set(al.Name.Value, al); err != nil {
		return nil, &EvalError{Token: al.Name.GetToken(), ErrorMsg: err.Error()}
	}
	if module != nil {
		module.Exports[al.Name.Value] = al
	}
	return al, nil
}
