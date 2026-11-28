package typechecker

import (
	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

// EvalFnType evaluates a function type annotation `[ArgTypes...] ReturnType` into *ast.FnType.
func EvalFnType(tok *tokens.Token, typeName ast.Node, argsNode ast.Node, returnTypeNode ast.Node, env *TypeEnv) (*ast.FnType, error) {
	args, ok := argsNode.(*ast.Vector)
	if !ok {
		return nil, typeErr(tok, "Expected a vector of argument types, got %T", argsNode)
	}
	argsAsserters := make([]ast.TypeAsserter, 0, len(args.Value))
	for i := 0; i < len(args.Value); i++ {
		arg := args.Value[i]
		if _, isSpread := arg.(*ast.Spread); isSpread {
			if i+1 >= len(args.Value) {
				return nil, typeErr(arg.GetToken(), "Expected a type after '..'")
			}
			if i+2 != len(args.Value) {
				return nil, typeErr(arg.GetToken(), "Variadic type '..' must be the last argument type")
			}
			elemType, err := EvalTypeExpr(typeName, args.Value[i+1], env)
			if err != nil {
				return nil, err
			}
			argsAsserters = append(argsAsserters, &ast.VariadicType{
				Token:       arg.GetToken(),
				ElementType: elemType,
			})
			break
		}
		ta, err := EvalTypeExpr(typeName, arg, env)
		if err != nil {
			return nil, err
		}
		argsAsserters = append(argsAsserters, ta)
	}
	if returnTypeNode == nil {
		return nil, typeErr(tok, "expected a return type.")
	}
	returnType, err := EvalTypeExpr(typeName, returnTypeNode, env)
	if err != nil {
		return nil, err
	}
	return &ast.FnType{
		Token:      tok,
		Args:       argsAsserters,
		ReturnType: returnType,
	}, nil
}

// EvalTypeExpr statically evaluates a type expression AST node into an ast.TypeAsserter.
func EvalTypeExpr(typeName ast.Node, node ast.Node, env *TypeEnv) (ast.TypeAsserter, error) {
	if node == nil {
		return nil, typeErr(nil, "expected a type expression")
	}

	form, ok := node.(*ast.List)
	if !ok {
		switch n := node.(type) {
		case *ast.Symbol:
			b, found := env.Get(n.Value)
			if !found {
				return nil, typeErr(n.GetToken(), "Undeclared symbol %s", n.Value)
			}
			switch b.Kind {
			case BindType:
				return b.Type, nil
			case BindProtocol:
				proto := b.Def.(*ast.Protocol)
				if len(proto.TypeParams) != 1 {
					return nil, typeErr(n.GetToken(), "multi-parameter protocol %s cannot be used as a single-value type", proto.Name.Value)
				}
				return proto, nil
			default:
				return nil, typeErr(n.GetToken(), "Expected a type, got %s", n.Value)
			}
		case *ast.Struct:
			structType := &ast.StructType{
				Token:   n.Token,
				Entries: make(map[string]*ast.FieldType, len(n.Entries)),
			}
			for name, kv := range n.Entries {
				typeVal, err := EvalTypeExpr(typeName, kv.Value, env)
				if err != nil {
					return nil, err
				}
				structType.Entries[name] = &ast.FieldType{
					Field: kv.Key,
					Type:  typeVal,
				}
			}
			return structType, nil
		case *ast.Vector:
			elementTypes := make([]ast.TypeAsserter, 0, len(n.Value))
			for _, elem := range n.Value {
				ta, err := EvalTypeExpr(typeName, elem, env)
				if err != nil {
					return nil, err
				}
				elementTypes = append(elementTypes, ta)
			}
			return &ast.VecLiteralType{
				Token:       n.GetToken(),
				ElementType: elementTypes,
			}, nil
		default:
			if ta, ok := n.(ast.TypeAsserter); ok {
				return ta, nil
			}
			return nil, typeErr(n.GetToken(), "Expected a type expression, got %T", n)
		}
	}

	if len(form.Value) == 0 {
		return nil, typeErr(form.GetToken(), "empty type expression")
	}

	first := ast.Car(form)
	rest := ast.Cdr(form)
	switch first.TokenLiteral() {
	case "List":
		if len(rest.Value) != 1 {
			return nil, typeErr(first.GetToken(), "List type requires 1 element type argument")
		}
		elemType, err := EvalTypeExpr(typeName, ast.Car(rest), env)
		if err != nil {
			return nil, err
		}
		return &ast.ListType{
			Token:       first.GetToken(),
			ElementType: elemType,
		}, nil
	case "Vec":
		if len(rest.Value) != 1 {
			return nil, typeErr(first.GetToken(), "Vec type requires 1 element type argument")
		}
		elemType, err := EvalTypeExpr(typeName, ast.Car(rest), env)
		if err != nil {
			return nil, err
		}
		return &ast.VecType{
			Token:       first.GetToken(),
			ElementType: elemType,
		}, nil
	case "Map":
		if len(rest.Value) != 2 {
			return nil, typeErr(first.GetToken(), "Map type requires 2 type arguments (key and value)")
		}
		keyType, err := EvalTypeExpr(typeName, rest.Value[0], env)
		if err != nil {
			return nil, err
		}
		valType, err := EvalTypeExpr(typeName, rest.Value[1], env)
		if err != nil {
			return nil, err
		}
		return &ast.MapType{
			Token:     first.GetToken(),
			KeyType:   keyType,
			ValueType: valType,
		}, nil
	case "Fn":
		var returnTypeNode ast.Node
		if len(rest.Value) >= 2 {
			returnTypeNode = rest.Value[1]
		}
		return EvalFnType(first.GetToken(), typeName, ast.Car(rest), returnTypeNode, env)
	case "Union":
		if len(rest.Value) == 0 {
			return nil, typeErr(first.GetToken(), "Union requires at least 1 variant type")
		}
		union := &ast.Union{
			Token:    first.GetToken(),
			Variants: make([]ast.TypeAsserter, 0, len(rest.Value)),
		}
		// Bind recursive type name in a child scope so we don't collide with outer env.Set.
		unionEnv := env
		if typeName != nil {
			if sym, ok := typeName.(*ast.Symbol); ok {
				unionEnv = env.Extend()
				unionEnv.SetReplace(sym.Value, Binding{Kind: BindType, Type: union, Def: union})
			}
		}
		for _, variant := range rest.Value {
			vt, err := EvalTypeExpr(typeName, variant, unionEnv)
			if err != nil {
				return nil, err
			}
			union.Variants = append(union.Variants, vt)
		}
		return union, nil
	default:
		if sym, ok := first.(*ast.Symbol); ok {
			b, found := env.Get(sym.Value)
			if found && b.Kind == BindTypeFn {
				typeFn := b.Def.(*ast.TypeFn)
				if len(rest.Value) != len(typeFn.Args) {
					return nil, typeErr(first.GetToken(), "typefn %s expects %d type arguments, got %d",
						typeFn.Name.Value, len(typeFn.Args), len(rest.Value))
				}
				typeEnv := env.Extend()
				for i, argSym := range typeFn.Args {
					argType, err := EvalTypeExpr(typeName, rest.Value[i], env)
					if err != nil {
						return nil, err
					}
					argNode, _ := argType.(ast.Node)
					typeEnv.SetReplace(argSym.Value, Binding{Kind: BindType, Type: argType, Def: argNode})
				}
				return EvalTypeExpr(typeName, typeFn.Body, typeEnv)
			}
		}
		return nil, typeErr(first.GetToken(), "Unknown type: %s", first.String())
	}
}
