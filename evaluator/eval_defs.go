package evaluator

import (
	"fmt"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
	"github.com/sero-lang/sero/typechecker"
)

func evalDoc(first ast.Node, args []ast.Node, env *ast.Environment) (ast.Node, error) {
	if len(args) != 1 {
		return nil, &EvalError{Token: first.GetToken(), ErrorMsg: "doc requires exactly 1 string literal argument"}
	}
	strNode, ok := args[0].(*ast.String)
	if !ok {
		return nil, &EvalError{Token: args[0].GetToken(), ErrorMsg: "doc argument must be a string literal"}
	}
	env.SetPendingDoc(strNode.Value, first.GetToken())
	return ast.NilValue(), nil
}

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
	env.SetPendingDocTargetAnno(nameSym.Value)
	return fnType, nil
}

func evalUnwrap(node ast.Node, args []ast.Node, env *ast.Environment, tc *TaskCtx) (ast.Node, error) {
	if len(args) != 1 {
		return nil, &EvalError{Token: node.GetToken(), ErrorMsg: "unwrap requires 1 argument"}
	}
	val, err := evalRuntime(args[0], env, nil, tc, false)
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
	body := ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, ast.Cdr(l))
	return &ast.Fn{
		Token:            node.GetToken(),
		Name:             "",
		Args:             argsNode,
		Body:             body,
		Env:              env,
		Type:             fnType,
		ParamPats:        paramPats,
		NormArgs:         normArgs,
		HasSpread:        hasSpread,
		BodyImmutableEnv: !exprMutatesEnv(body),
	}, nil
}

func evalDefn(node ast.Node, l *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	name := ast.Car(l).String()
	pd, hasDoc := env.PopPendingDoc()
	typeAsserter, ok := env.PopAnno(name)
	if !ok {
		return nil, &EvalError{
			Token:    node.GetToken(),
			ErrorMsg: fmt.Sprintf("Undeclared function %s, define its type first using 'anno'", name),
		}
	}
	fnType, _ := typeAsserter.(*ast.FnType)
	argsNode := ast.Car(ast.Cdr(l))
	dictCount := 0
	if fnType != nil {
		dictCount = ast.CountDictConstraints(fnType.Constraints)
	}
	paramPats, normArgs, hasSpread, err := ast.ParseLoweredParamPatterns(argsNode, fnType, dictCount)
	if err != nil {
		return nil, &EvalError{Token: argsNode.GetToken(), ErrorMsg: fmt.Sprintf("defn %s: %v", name, err)}
	}
	var doc string
	if hasDoc {
		doc = pd.Text
	}
	body := ast.Cons(&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}}, ast.Cdr(ast.Cdr(l)))
	var modKey string
	if module != nil {
		modKey = module.ModuleKey
	}
	fnDef := &ast.Fn{
		Token:            node.GetToken(),
		NameToken:        ast.Car(l).GetToken(),
		ModuleKey:        modKey,
		Name:             name,
		Doc:              doc,
		Args:             argsNode,
		Body:             body,
		Env:              env,
		Type:             typeAsserter,
		ParamPats:        paramPats,
		NormArgs:         normArgs,
		HasSpread:        hasSpread,
		BodyImmutableEnv: !exprMutatesEnv(body),
	}
	if _, err := env.Set(name, fnDef); err != nil {
		return nil, &EvalError{Token: node.GetToken(), ErrorMsg: err.Error()}
	}
	if module != nil {
		module.Exports[name] = fnDef
		if hasDoc {
			module.SetDoc(name, doc)
		}
	}
	return fnDef, nil
}

func evalDefMacro(form *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	pd, hasDoc := env.PopPendingDoc()
	macro, err := buildMacroNode(form, env)
	if err != nil {
		return nil, err
	}
	macro.Lowered = true
	if hasDoc {
		macro.Doc = pd.Text
	}
	if module != nil {
		macro.ModuleKey = module.ModuleKey
	}
	env.Unset(macro.Name.String())
	env.Set(macro.Name.String(), macro)

	// only register top level defs
	if module != nil {
		module.Exports[macro.Name.TokenLiteral()] = macro
		if hasDoc {
			module.SetDoc(macro.Name.TokenLiteral(), macro.Doc)
		}
	}

	return macro, nil
}

func currentDefIdentity(module *ast.Module) (pkgID, modKey string) {
	if module != nil {
		return module.PackageID, module.ModuleKey
	}
	return DefaultModuleContext().CurrentPkg, ""
}

func evalStructDef(node ast.Node, rest *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	pd, hasDoc := env.PopPendingDoc()
	def, err := typechecker.BuildStructDef(node, rest, typechecker.FromEnvDirect(env))
	if err != nil {
		return nil, err
	}
	if hasDoc {
		def.Doc = pd.Text
	}
	def.PackageID, def.ModuleKey = currentDefIdentity(module)
	return registerNominalDef(def, env, module, hasDoc)
}

func evalType(node ast.Node, rest *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	pd, hasDoc := env.PopPendingDoc()
	def, err := typechecker.BuildNominalTypeDef(node, rest, typechecker.FromEnvDirect(env))
	if err != nil {
		return nil, err
	}
	if hasDoc {
		def.Doc = pd.Text
	}
	def.PackageID, def.ModuleKey = currentDefIdentity(module)
	return registerNominalDef(def, env, module, hasDoc)
}

func evalEnum(node ast.Node, rest *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	pd, hasDoc := env.PopPendingDoc()
	def, err := typechecker.BuildEnumDef(node, rest, typechecker.FromEnvDirect(env))
	if err != nil {
		return nil, err
	}
	if hasDoc {
		def.Doc = pd.Text
	}
	def.PackageID, def.ModuleKey = currentDefIdentity(module)
	var bound ast.Node = def
	if def.ZeroType != nil {
		bound = def.ZeroType
	}
	if _, err := env.Set(def.Name.Value, bound); err != nil {
		return nil, &EvalError{Token: def.Name.GetToken(), ErrorMsg: err.Error()}
	}
	if module != nil {
		module.Exports[def.Name.Value] = bound
		if hasDoc {
			module.SetDoc(def.Name.Value, def.Doc)
		}
	}
	for _, v := range def.Variants {
		vv := def.VariantValue(v, v.Token)
		if _, err := env.Set(v.Name, vv); err != nil {
			return nil, &EvalError{Token: v.Token, ErrorMsg: err.Error()}
		}
		if module != nil {
			module.Exports[v.Name] = vv
			if v.Doc != "" {
				module.SetDoc(v.Name, v.Doc)
			}
		}
	}
	return bound, nil
}

func registerNominalDef(def *ast.NominalDef, env *ast.Environment, module *ast.Module, hasDoc bool) (ast.Node, error) {
	var bound ast.Node = def
	if def.ZeroType != nil {
		bound = def.ZeroType
	}
	if _, err := env.Set(def.Name.Value, bound); err != nil {
		return nil, &EvalError{Token: def.Name.GetToken(), ErrorMsg: err.Error()}
	}
	if module != nil {
		module.Exports[def.Name.Value] = bound
		if hasDoc {
			module.SetDoc(def.Name.Value, def.Doc)
		}
	}
	return bound, nil
}

func evalAlias(node ast.Node, rest *ast.List, env *ast.Environment, module *ast.Module) (ast.Node, error) {
	pd, hasDoc := env.PopPendingDoc()
	al, err := typechecker.BuildAliasDef(node, rest, typechecker.FromEnvDirect(env))
	if err != nil {
		return nil, err
	}
	if hasDoc {
		al.Doc = pd.Text
	}
	if _, err := env.Set(al.Name.Value, al); err != nil {
		return nil, &EvalError{Token: al.Name.GetToken(), ErrorMsg: err.Error()}
	}
	if module != nil {
		module.Exports[al.Name.Value] = al
		if hasDoc {
			module.SetDoc(al.Name.Value, al.Doc)
		}
	}
	return al, nil
}
