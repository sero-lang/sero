package typechecker

import (
	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

// IsWhereClause reports whether node is a `(where ...)` constraint list.
func IsWhereClause(node ast.Node) (*ast.List, bool) {
	l, ok := node.(*ast.List)
	if !ok || len(l.Value) == 0 {
		return nil, false
	}
	if ast.Car(l).TokenLiteral() == "where" {
		return l, true
	}
	return nil, false
}

// EvalGenericFnType evaluates a function signature `[ArgTypes...] ReturnType` with optional
// `(where (Proto ...) ...)` constraints, automatically introducing Elm-style lowercase
// type variables. Any names in outerTypeParams (e.g. enclosing protocol type parameters)
// are reused from env rather than added to the returned FnType.TypeParams.
func EvalGenericFnType(
	tok *tokens.Token,
	nameSym *ast.Symbol,
	argsNode ast.Node,
	returnTypeNode ast.Node,
	whereList *ast.List,
	env *TypeEnv,
	outerTypeParams map[string]bool,
) (*ast.FnType, error) {
	seen := make(map[string]bool)
	var discovered []string
	if err := collectLowercaseTypeVars(argsNode, seen, &discovered); err != nil {
		return nil, err
	}
	if err := collectLowercaseTypeVars(returnTypeNode, seen, &discovered); err != nil {
		return nil, err
	}
	if whereList != nil {
		if err := collectWhereTypeVars(whereList, seen, &discovered); err != nil {
			return nil, err
		}
	}

	var localTypeParams []string
	genEnv := env
	if len(discovered) > 0 {
		genEnv = env.Extend()
		for _, name := range discovered {
			if outerTypeParams != nil && outerTypeParams[name] {
				continue
			}
			localTypeParams = append(localTypeParams, name)
			tv := &ast.TypeVar{Token: tok, Name: name}
			genEnv.SetReplace(name, Binding{Kind: BindType, Type: tv, Def: tv})
		}
	}

	fnType, err := EvalFnType(tok, nameSym, argsNode, returnTypeNode, genEnv)
	if err != nil {
		return nil, err
	}
	fnType.TypeParams = localTypeParams

	if whereList != nil {
		constraints, err := ParseWhereClause(whereList, genEnv)
		if err != nil {
			return nil, err
		}
		fnType.Constraints = constraints
	}

	// Verify every local type variable can be inferred from argument types (directly or via
	// output positions of a multi-parameter protocol constraint such as `Merge a b out`).
	if len(localTypeParams) > 0 {
		if err := validateTypeVarsGrounded(tok, nameSym.Value, fnType, outerTypeParams, env); err != nil {
			return nil, err
		}
	}

	return fnType, nil
}

// ParseWhereClause validates and parses a `(where (Proto arg...) ...)` clause in typeEnv.
func ParseWhereClause(whereList *ast.List, typeEnv *TypeEnv) ([]*ast.TypeConstraint, error) {
	if len(whereList.Value) < 2 {
		return nil, typeErr(whereList.GetToken(), "where requires at least one protocol constraint, e.g. (where (Printable a))")
	}
	constraints := make([]*ast.TypeConstraint, 0, len(whereList.Value)-1)
	for _, item := range whereList.Value[1:] {
		clause, ok := item.(*ast.List)
		if !ok || len(clause.Value) < 2 {
			return nil, typeErr(item.GetToken(), "where constraint must be (Protocol TypeArg...), e.g. (Printable a)")
		}
		var proto *ast.Protocol
		if b, found, rErr := resolveNamedBinding(clause.Value[0], typeEnv); rErr != nil {
			return nil, rErr
		} else if found && b.Kind == BindProtocol {
			proto = typeEnv.CloneProtocol(b.Def.(*ast.Protocol))
		} else {
			if _, ok := clause.Value[0].(*ast.Symbol); !ok {
				if _, _, _, isDot := IsDotList(clause.Value[0]); !isDot {
					return nil, typeErr(clause.Value[0].GetToken(), "expected a protocol name in where constraint, got %T", clause.Value[0])
				}
			}
			return nil, typeErr(nodeToken(clause.Value[0], clause.GetToken()), "unknown protocol '%s' in where constraint", clause.Value[0].String())
		}
		argNodes := clause.Value[1:]
		if len(argNodes) != len(proto.TypeParams) {
			return nil, typeErr(clause.GetToken(), "protocol %s expects %d type argument(s) in where constraint, got %d",
				proto.Name.Value, len(proto.TypeParams), len(argNodes))
		}
		args := make([]ast.TypeAsserter, len(argNodes))
		for i, an := range argNodes {
			ta, err := EvalTypeExpr(nil, an, typeEnv)
			if err != nil {
				return nil, err
			}
			args[i] = ta
		}
		constraints = append(constraints, &ast.TypeConstraint{
			Token:        clause.GetToken(),
			ProtocolName: proto.Name.Value,
			Protocol:     proto,
			Args:         args,
		})
	}
	return constraints, nil
}

func collectWhereTypeVars(whereList *ast.List, seen map[string]bool, out *[]string) error {
	for _, item := range whereList.Value[1:] {
		clause, ok := item.(*ast.List)
		if !ok || len(clause.Value) < 2 {
			continue
		}
		for _, arg := range clause.Value[1:] {
			if err := collectLowercaseTypeVars(arg, seen, out); err != nil {
				return err
			}
		}
	}
	return nil
}

func collectLowercaseTypeVars(node ast.Node, seen map[string]bool, out *[]string) error {
	if node == nil {
		return nil
	}
	switch n := node.(type) {
	case *ast.Symbol:
		if ast.IsLowercaseIdent(n.Value) {
			if correct, isTypo := ast.IsBuiltinTypeTypo(n.Value); isTypo {
				return typeErr(n.GetToken(), "unknown lowercase type variable '%s'; did you mean built-in type '%s'?", n.Value, correct)
			}
			if !seen[n.Value] {
				seen[n.Value] = true
				*out = append(*out, n.Value)
			}
		}
	case *ast.Vector:
		for _, elem := range n.Value {
			if _, isSpread := elem.(*ast.Spread); isSpread {
				continue
			}
			if err := collectLowercaseTypeVars(elem, seen, out); err != nil {
				return err
			}
		}
	case *ast.Struct:
		for _, kv := range n.Entries {
			if err := collectLowercaseTypeVars(kv.Value, seen, out); err != nil {
				return err
			}
		}
	case *ast.List:
		if len(n.Value) == 0 {
			return nil
		}
		// Module-qualified types `(. mod Type)` do not introduce lowercase type variables.
		if _, _, _, isDot := IsDotList(n); isDot {
			return nil
		}
		// Skip the type constructor head (List, Vec, Map, Fn, Union, Maybe, Result, etc.).
		for _, elem := range n.Value[1:] {
			if err := collectLowercaseTypeVars(elem, seen, out); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateTypeVarsGrounded(tok *tokens.Token, fnName string, fnType *ast.FnType, outerTypeParams map[string]bool, env *TypeEnv) error {
	grounded := make(map[string]bool)
	for name := range outerTypeParams {
		grounded[name] = true
	}
	for _, arg := range fnType.Args {
		for _, name := range ast.CollectTypeVars(arg) {
			grounded[name] = true
		}
	}

	// Propagate groundedness across multi-parameter protocol constraints whose input/dispatch
	// positions are all grounded (e.g. `Merge a b out` grounds `out` once `a` and `b` are grounded).
	for pass := 0; pass < len(fnType.Constraints); pass++ {
		changed := false
		for _, cs := range fnType.Constraints {
			proto := resolveProtocolInEnv(cs, env)
			if proto == nil {
				continue
			}
			inputIdx := protocolInputParamIndices(proto)
			allInputsGrounded := true
			for i, arg := range cs.Args {
				if !inputIdx[i] {
					continue
				}
				for _, tv := range ast.CollectTypeVars(arg) {
					if !grounded[tv] {
						allInputsGrounded = false
						break
					}
				}
				if !allInputsGrounded {
					break
				}
			}
			if allInputsGrounded {
				for i, arg := range cs.Args {
					if inputIdx[i] {
						continue
					}
					for _, tv := range ast.CollectTypeVars(arg) {
						if !grounded[tv] {
							grounded[tv] = true
							changed = true
						}
					}
				}
			}
		}
		if !changed {
			break
		}
	}

	for _, tp := range fnType.TypeParams {
		if !grounded[tp] {
			return typeErr(tok, "anno %s: type variable '%s' cannot be inferred from argument types", fnName, tp)
		}
	}
	return nil
}

func protocolInputParamIndices(proto *ast.Protocol) map[int]bool {
	inputs := make(map[int]bool)
	for i, tp := range proto.TypeParams {
		set := map[string]bool{tp.Value: true}
		for _, spec := range proto.MethodList {
			indices, _, _, err := ast.FindDispatchIndices(spec.RawArgs, set)
			if err == nil && len(indices) > 0 {
				inputs[i] = true
				break
			}
		}
	}
	return inputs
}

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

// aliasRecCtx tracks an in-progress `alias` definition so recursive union aliases
// (e.g. `alias Tree [a] (Union a (List (Tree a)))`) tie their knot safely while
// rejecting unguarded or non-regular alias cycles.
type aliasRecCtx struct {
	name       string
	typeParams []string
	recUnion   *ast.Union
	guarded    bool
}

func (c *aliasRecCtx) withGuarded() *aliasRecCtx {
	if c == nil || c.guarded {
		return c
	}
	cp := *c
	cp.guarded = true
	return &cp
}

// EvalTypeExpr statically evaluates a type expression AST node into an ast.TypeAsserter.
func EvalTypeExpr(typeName ast.Node, node ast.Node, env *TypeEnv) (ast.TypeAsserter, error) {
	return evalTypeExprRec(typeName, node, env, nil)
}

// evalTypeExprRec recursively evaluates a type expression AST node into an ast.TypeAsserter.
// When expanding a recursive `alias`, rec tracks whether the self-reference is guarded by a
// container (List, Vec, Map, Struct, or Fn) so unguarded infinite cycles are rejected.
func evalTypeExprRec(typeName ast.Node, node ast.Node, env *TypeEnv, rec *aliasRecCtx) (ast.TypeAsserter, error) {
	if node == nil {
		return nil, typeErr(nil, "expected a type expression")
	}

	form, ok := node.(*ast.List)
	if !ok {
		switch n := node.(type) {
		case *ast.Symbol:
			if rec != nil && n.Value == rec.name {
				if rec.recUnion == nil {
					return nil, typeErr(n.GetToken(), "invalid recursive alias '%s': recursive aliases must be guarded unions (or use 'struct'/'type')", rec.name)
				}
				if !rec.guarded {
					return nil, typeErr(n.GetToken(), "invalid recursive alias '%s': cycle must be guarded by a container (List, Vec, Map, Struct, or Fn)", rec.name)
				}
				if len(rec.typeParams) > 0 {
					return nil, typeErr(n.GetToken(), "parameterized alias %s expects %d type argument(s), e.g. %s",
						rec.name, len(rec.typeParams), formatExpectedRecursiveAlias(rec.name, rec.typeParams))
				}
				return rec.recUnion, nil
			}
			b, found := env.Get(n.Value)
			if !found {
				return nil, typeErr(n.GetToken(), "Undeclared symbol %s", n.Value)
			}
			switch b.Kind {
			case BindType:
				return b.Type, nil
			case BindAlias:
				al := b.Def.(*ast.TypeAlias)
				if len(al.TypeParams) > 0 {
					return nil, typeErr(n.GetToken(), "parameterized alias %s expects %d type argument(s)", al.Name.Value, len(al.TypeParams))
				}
				return al.Resolved, nil
			case BindNominalDef:
				def := b.Def.(*ast.NominalDef)
				kind := "type"
				if def.IsStruct {
					kind = "struct"
				}
				return nil, typeErr(n.GetToken(), "generic %s %s expects %d type argument(s)", kind, def.Name.Value, len(def.TypeParams))
			case BindEnumDef:
				def := b.Def.(*ast.EnumDef)
				return nil, typeErr(n.GetToken(), "generic enum %s expects %d type argument(s)", def.Name.Value, len(def.TypeParams))
			case BindProtocol:
				proto := env.CloneProtocol(b.Def.(*ast.Protocol))
				if len(proto.TypeParams) != 1 {
					return nil, typeErr(n.GetToken(), "multi-parameter protocol %s cannot be used as a single-value type", proto.Name.Value)
				}
				return proto, nil
			default:
				return nil, typeErr(n.GetToken(), "Expected a type, got %s", n.Value)
			}
		case *ast.Struct:
			if n == nil {
				return nil, typeErr(nil, "Expected type expression")
			}
			guardedRec := rec.withGuarded()
			structType := &ast.StructType{
				Token:   n.Token,
				Entries: make(map[string]*ast.FieldType, len(n.Entries)),
			}
			for name, kv := range n.Entries {
				typeVal, err := evalTypeExprRec(typeName, kv.Value, env, guardedRec)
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
				ta, err := evalTypeExprRec(typeName, elem, env, rec)
				if err != nil {
					return nil, err
				}
				elementTypes = append(elementTypes, ta)
			}
			return &ast.VecLiteralType{
				Token:       n.GetToken(),
				ElementType: elementTypes,
			}, nil
		case *ast.TypeAlias:
			if len(n.TypeParams) > 0 {
				return nil, typeErr(n.GetToken(), "parameterized alias %s expects %d type argument(s)", n.Name.Value, len(n.TypeParams))
			}
			return n.Resolved, nil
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
	case ".":
		b, isMod, err := ResolveModuleMemberBinding(form, env)
		if err != nil {
			return nil, err
		}
		if !isMod {
			return nil, typeErr(first.GetToken(), "invalid dot type expression %s", form.String())
		}
		switch b.Kind {
		case BindType:
			return b.Type, nil
		case BindAlias:
			al := b.Def.(*ast.TypeAlias)
			if len(al.TypeParams) > 0 {
				return nil, typeErr(first.GetToken(), "parameterized alias %s expects %d type argument(s)", al.Name.Value, len(al.TypeParams))
			}
			return al.Resolved, nil
		case BindNominalDef:
			def := b.Def.(*ast.NominalDef)
			kind := "type"
			if def.IsStruct {
				kind = "struct"
			}
			return nil, typeErr(first.GetToken(), "generic %s %s expects %d type argument(s)", kind, def.Name.Value, len(def.TypeParams))
		case BindEnumDef:
			def := b.Def.(*ast.EnumDef)
			return nil, typeErr(first.GetToken(), "generic enum %s expects %d type argument(s)", def.Name.Value, len(def.TypeParams))
		case BindProtocol:
			proto := env.CloneProtocol(b.Def.(*ast.Protocol))
			if len(proto.TypeParams) != 1 {
				return nil, typeErr(first.GetToken(), "multi-parameter protocol %s cannot be used as a single-value type", proto.Name.Value)
			}
			return proto, nil
		default:
			return nil, typeErr(first.GetToken(), "Expected a type, got %s", form.String())
		}
	case "List":
		if len(rest.Value) != 1 {
			return nil, typeErr(first.GetToken(), "List type requires 1 element type argument")
		}
		elemType, err := evalTypeExprRec(typeName, ast.Car(rest), env, rec.withGuarded())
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
		elemType, err := evalTypeExprRec(typeName, ast.Car(rest), env, rec.withGuarded())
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
		guardedRec := rec.withGuarded()
		keyType, err := evalTypeExprRec(typeName, rest.Value[0], env, guardedRec)
		if err != nil {
			return nil, err
		}
		valType, err := evalTypeExprRec(typeName, rest.Value[1], env, guardedRec)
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
		return evalFnTypeRec(first.GetToken(), typeName, ast.Car(rest), returnTypeNode, env, rec.withGuarded())
	case "Union":
		if len(rest.Value) == 0 {
			return nil, typeErr(first.GetToken(), "Union requires at least 1 variant type")
		}
		union := &ast.Union{
			Token:    first.GetToken(),
			Variants: make([]ast.TypeAsserter, 0, len(rest.Value)),
		}
		for _, variant := range rest.Value {
			vt, err := evalTypeExprRec(typeName, variant, env, rec)
			if err != nil {
				return nil, err
			}
			union.Variants = append(union.Variants, vt)
		}
		return union, nil
	default:
		if sym, ok := first.(*ast.Symbol); ok {
			if rec != nil && sym.Value == rec.name {
				if rec.recUnion == nil {
					return nil, typeErr(first.GetToken(), "invalid recursive alias '%s': recursive aliases must be guarded unions (or use 'struct'/'type')", rec.name)
				}
				if !rec.guarded {
					return nil, typeErr(first.GetToken(), "invalid recursive alias '%s': cycle must be guarded by a container (List, Vec, Map, Struct, or Fn)", rec.name)
				}
				if len(rest.Value) != len(rec.typeParams) {
					return nil, typeErr(first.GetToken(), "alias %s expects %d type argument(s), got %d",
						rec.name, len(rec.typeParams), len(rest.Value))
				}
				for i, argNode := range rest.Value {
					argType, err := evalTypeExprRec(typeName, argNode, env, rec)
					if err != nil {
						return nil, err
					}
					tv, ok := argType.(*ast.TypeVar)
					if !ok || tv.Name != rec.typeParams[i] {
						return nil, typeErr(argNode.GetToken(), "non-regular recursive alias '%s' is not supported (expected %s)",
							rec.name, formatExpectedRecursiveAlias(rec.name, rec.typeParams))
					}
				}
				return rec.recUnion, nil
			}
			b, found, rErr := resolveNamedBinding(first, env)
			if rErr != nil {
				return nil, rErr
			}
			if found {
				switch b.Kind {
				case BindAlias:
					al := b.Def.(*ast.TypeAlias)
					if len(al.TypeParams) == 0 {
						return nil, typeErr(first.GetToken(), "alias %s does not take type arguments", al.Name.Value)
					}
					if len(rest.Value) != len(al.TypeParams) {
						return nil, typeErr(first.GetToken(), "alias %s expects %d type argument(s), got %d",
							al.Name.Value, len(al.TypeParams), len(rest.Value))
					}
					argTypes := make([]ast.TypeAsserter, len(rest.Value))
					for i, argNode := range rest.Value {
						at, err := evalTypeExprRec(typeName, argNode, env, rec)
						if err != nil {
							return nil, err
						}
						argTypes[i] = at
					}
					inst, err := al.Instantiate(argTypes)
					if err != nil {
						return nil, typeErr(first.GetToken(), "%v", err)
					}
					return inst, nil

				case BindNominalDef:
					def := b.Def.(*ast.NominalDef)
					if len(rest.Value) != len(def.TypeParams) {
						kind := "type"
						if def.IsStruct {
							kind = "struct"
						}
						return nil, typeErr(first.GetToken(), "%s %s expects %d type argument(s), got %d",
							kind, def.Name.Value, len(def.TypeParams), len(rest.Value))
					}
					guardedRec := rec.withGuarded()
					argTypes := make([]ast.TypeAsserter, len(rest.Value))
					for i, argNode := range rest.Value {
						at, err := evalTypeExprRec(typeName, argNode, env, guardedRec)
						if err != nil {
							return nil, err
						}
						argTypes[i] = at
					}
					return &ast.NominalType{
						Token:    first.GetToken(),
						Def:      def,
						TypeArgs: argTypes,
					}, nil

				case BindEnumDef:
					def := b.Def.(*ast.EnumDef)
					if len(rest.Value) != len(def.TypeParams) {
						return nil, typeErr(first.GetToken(), "enum %s expects %d type argument(s), got %d",
							def.Name.Value, len(def.TypeParams), len(rest.Value))
					}
					guardedRec := rec.withGuarded()
					argTypes := make([]ast.TypeAsserter, len(rest.Value))
					for i, argNode := range rest.Value {
						at, err := evalTypeExprRec(typeName, argNode, env, guardedRec)
						if err != nil {
							return nil, err
						}
						argTypes[i] = at
					}
					return &ast.EnumType{
						Token:    first.GetToken(),
						Def:      def,
						TypeArgs: argTypes,
					}, nil

				case BindType:
					return nil, typeErr(first.GetToken(), "type %s does not take type arguments", first.String())
				}
			}
		} else if b, isMod, rErr := ResolveModuleMemberBinding(first, env); isMod {
			if rErr != nil {
				return nil, rErr
			}
			switch b.Kind {
			case BindAlias:
				al := b.Def.(*ast.TypeAlias)
				if len(al.TypeParams) == 0 {
					return nil, typeErr(first.GetToken(), "alias %s does not take type arguments", al.Name.Value)
				}
				if len(rest.Value) != len(al.TypeParams) {
					return nil, typeErr(first.GetToken(), "alias %s expects %d type argument(s), got %d",
						al.Name.Value, len(al.TypeParams), len(rest.Value))
				}
				argTypes := make([]ast.TypeAsserter, len(rest.Value))
				for i, argNode := range rest.Value {
					at, err := evalTypeExprRec(typeName, argNode, env, rec)
					if err != nil {
						return nil, err
					}
					argTypes[i] = at
				}
				inst, err := al.Instantiate(argTypes)
				if err != nil {
					return nil, typeErr(first.GetToken(), "%v", err)
				}
				return inst, nil
			case BindNominalDef:
				def := b.Def.(*ast.NominalDef)
				if len(rest.Value) != len(def.TypeParams) {
					kind := "type"
					if def.IsStruct {
						kind = "struct"
					}
					return nil, typeErr(first.GetToken(), "%s %s expects %d type argument(s), got %d",
						kind, def.Name.Value, len(def.TypeParams), len(rest.Value))
				}
				guardedRec := rec.withGuarded()
				argTypes := make([]ast.TypeAsserter, len(rest.Value))
				for i, argNode := range rest.Value {
					at, err := evalTypeExprRec(typeName, argNode, env, guardedRec)
					if err != nil {
						return nil, err
					}
					argTypes[i] = at
				}
				return &ast.NominalType{
					Token:    first.GetToken(),
					Def:      def,
					TypeArgs: argTypes,
				}, nil
			case BindEnumDef:
				def := b.Def.(*ast.EnumDef)
				if len(rest.Value) != len(def.TypeParams) {
					return nil, typeErr(first.GetToken(), "enum %s expects %d type argument(s), got %d",
						def.Name.Value, len(def.TypeParams), len(rest.Value))
				}
				guardedRec := rec.withGuarded()
				argTypes := make([]ast.TypeAsserter, len(rest.Value))
				for i, argNode := range rest.Value {
					at, err := evalTypeExprRec(typeName, argNode, env, guardedRec)
					if err != nil {
						return nil, err
					}
					argTypes[i] = at
				}
				return &ast.EnumType{
					Token:    first.GetToken(),
					Def:      def,
					TypeArgs: argTypes,
				}, nil
			case BindType:
				return nil, typeErr(first.GetToken(), "type %s does not take type arguments", first.String())
			}
		} else if al, ok := first.(*ast.TypeAlias); ok {
			if len(al.TypeParams) == 0 {
				return nil, typeErr(first.GetToken(), "alias %s does not take type arguments", al.Name.Value)
			}
			if len(rest.Value) != len(al.TypeParams) {
				return nil, typeErr(first.GetToken(), "alias %s expects %d type argument(s), got %d",
					al.Name.Value, len(al.TypeParams), len(rest.Value))
			}
			argTypes := make([]ast.TypeAsserter, len(rest.Value))
			for i, argNode := range rest.Value {
				at, err := evalTypeExprRec(typeName, argNode, env, rec)
				if err != nil {
					return nil, err
				}
				argTypes[i] = at
			}
			inst, err := al.Instantiate(argTypes)
			if err != nil {
				return nil, typeErr(first.GetToken(), "%v", err)
			}
			return inst, nil
		} else if def, ok := first.(*ast.NominalDef); ok {
			if len(rest.Value) != len(def.TypeParams) {
				kind := "type"
				if def.IsStruct {
					kind = "struct"
				}
				return nil, typeErr(first.GetToken(), "%s %s expects %d type argument(s), got %d",
					kind, def.Name.Value, len(def.TypeParams), len(rest.Value))
			}
			guardedRec := rec.withGuarded()
			argTypes := make([]ast.TypeAsserter, len(rest.Value))
			for i, argNode := range rest.Value {
				at, err := evalTypeExprRec(typeName, argNode, env, guardedRec)
				if err != nil {
					return nil, err
				}
				argTypes[i] = at
			}
			return &ast.NominalType{
				Token:    first.GetToken(),
				Def:      def,
				TypeArgs: argTypes,
			}, nil
		}
		return nil, typeErr(first.GetToken(), "Unknown type: %s", first.String())
	}
}

func evalFnTypeRec(tok *tokens.Token, typeName ast.Node, argsNode ast.Node, returnTypeNode ast.Node, env *TypeEnv, rec *aliasRecCtx) (*ast.FnType, error) {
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
			elemType, err := evalTypeExprRec(typeName, args.Value[i+1], env, rec)
			if err != nil {
				return nil, err
			}
			argsAsserters = append(argsAsserters, &ast.VariadicType{
				Token:       arg.GetToken(),
				ElementType: elemType,
			})
			break
		}
		ta, err := evalTypeExprRec(typeName, arg, env, rec)
		if err != nil {
			return nil, err
		}
		argsAsserters = append(argsAsserters, ta)
	}
	if returnTypeNode == nil {
		return nil, typeErr(tok, "expected a return type.")
	}
	returnType, err := evalTypeExprRec(typeName, returnTypeNode, env, rec)
	if err != nil {
		return nil, err
	}
	return &ast.FnType{
		Token:      tok,
		Args:       argsAsserters,
		ReturnType: returnType,
	}, nil
}
