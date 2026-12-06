package typechecker

import (
	"github.com/sero-lang/lm/ast"
)

// BuildEnumDef validates and constructs an *ast.EnumDef from an `enum` special form:
//
//	enum Color
//	    Red
//	    Green
//	    Blue
//
//	enum Shape
//	    Point
//	    Circle Int
//	    Rect Int Int
//
//	enum Maybe [a]
//	    None
//	    Some a
func BuildEnumDef(first ast.Node, rest *ast.List, env *TypeEnv) (*ast.EnumDef, error) {
	if len(rest.Value) < 2 {
		return nil, typeErr(first.GetToken(), "enum requires a name and at least one variant")
	}
	nameSym, ok := rest.Value[0].(*ast.Symbol)
	if !ok {
		return nil, typeErr(rest.Value[0].GetToken(), "Expected a symbol for enum name, got %T", rest.Value[0])
	}
	if !ast.IsUppercaseIdent(nameSym.Value) {
		return nil, typeErr(nameSym.GetToken(), "enum name '%s' must start with an uppercase letter", nameSym.Value)
	}
	if _, exists := env.GetLocal(nameSym.Value); exists {
		return nil, typeErr(nameSym.GetToken(), "redefinition of '%s'", nameSym.Value)
	}

	var typeParams []string
	variantNodes := rest.Value[1:]
	if argsVec, isVec := rest.Value[1].(*ast.Vector); isVec {
		if len(argsVec.Value) == 0 {
			return nil, typeErr(argsVec.GetToken(), "parameterized enum %s requires a non-empty vector of lowercase type parameters", nameSym.Value)
		}
		seen := make(map[string]bool, len(argsVec.Value))
		typeParams = make([]string, 0, len(argsVec.Value))
		for _, a := range argsVec.Value {
			sym, ok := a.(*ast.Symbol)
			if !ok {
				return nil, typeErr(a.GetToken(), "Expected a symbol in type parameters, got %T", a)
			}
			if !ast.IsLowercaseIdent(sym.Value) {
				return nil, typeErr(sym.GetToken(), "type parameter '%s' must start with a lowercase letter", sym.Value)
			}
			if correct, isTypo := ast.IsBuiltinTypeTypo(sym.Value); isTypo {
				return nil, typeErr(sym.GetToken(), "invalid type parameter '%s'; did you mean built-in type '%s'?", sym.Value, correct)
			}
			if seen[sym.Value] {
				return nil, typeErr(sym.GetToken(), "duplicate type parameter '%s' in enum %s", sym.Value, nameSym.Value)
			}
			seen[sym.Value] = true
			typeParams = append(typeParams, sym.Value)
		}
		variantNodes = rest.Value[2:]
	}

	if len(variantNodes) == 0 {
		return nil, typeErr(first.GetToken(), "enum %s requires at least one variant", nameSym.Value)
	}

	def := &ast.EnumDef{
		Token:         first.GetToken(),
		Name:          nameSym,
		TypeParams:    typeParams,
		Variants:      make([]*ast.EnumVariant, 0, len(variantNodes)),
		VariantByName: make(map[string]*ast.EnumVariant, len(variantNodes)),
	}
	if len(typeParams) == 0 {
		def.ZeroType = &ast.EnumType{Token: first.GetToken(), Def: def}
	}

	bodyEnv := env.Extend()
	if def.ZeroType != nil {
		bodyEnv.SetReplace(nameSym.Value, Binding{Kind: BindType, Type: def.ZeroType, Def: def.ZeroType})
	} else {
		bodyEnv.SetReplace(nameSym.Value, Binding{Kind: BindEnumDef, Def: def})
	}
	for _, tp := range typeParams {
		tv := &ast.TypeVar{Token: first.GetToken(), Name: tp}
		bodyEnv.SetReplace(tp, Binding{Kind: BindType, Type: tv, Def: tv})
	}

	for _, vn := range variantNodes {
		var vSym *ast.Symbol
		var payloadNodes []ast.Node
		switch n := vn.(type) {
		case *ast.Symbol:
			vSym = n
		case *ast.List:
			if len(n.Value) == 0 {
				return nil, typeErr(nodeToken(n, first.GetToken()), "enum %s: empty variant definition", nameSym.Value)
			}
			sym, ok := n.Value[0].(*ast.Symbol)
			if !ok {
				return nil, typeErr(nodeToken(n.Value[0], first.GetToken()), "enum %s: expected a variant name symbol, got %T", nameSym.Value, n.Value[0])
			}
			vSym = sym
			payloadNodes = n.Value[1:]
		default:
			return nil, typeErr(nodeToken(vn, first.GetToken()), "enum %s: invalid variant definition %s", nameSym.Value, vn.String())
		}

		if !ast.IsUppercaseIdent(vSym.Value) {
			return nil, typeErr(vSym.GetToken(), "enum %s: variant name '%s' must start with an uppercase letter", nameSym.Value, vSym.Value)
		}
		if _, dup := def.VariantByName[vSym.Value]; dup {
			return nil, typeErr(vSym.GetToken(), "enum %s: duplicate variant '%s'", nameSym.Value, vSym.Value)
		}

		payloads := make([]ast.TypeAsserter, len(payloadNodes))
		for i, pn := range payloadNodes {
			pt, err := EvalTypeExpr(nameSym, pn, bodyEnv)
			if err != nil {
				return nil, err
			}
			payloads[i] = pt
		}

		variant := &ast.EnumVariant{
			Token:    vSym.GetToken(),
			Name:     vSym.Value,
			Payloads: payloads,
		}
		def.Variants = append(def.Variants, variant)
		def.VariantByName[vSym.Value] = variant
	}

	return def, nil
}

// bindEnumToEnv registers an EnumDef into a TypeEnv (BindType if 0-param, BindEnumDef if generic).
func bindEnumToEnv(def *ast.EnumDef, env *TypeEnv) error {
	if def.ZeroType != nil {
		return env.Set(def.Name.Value, Binding{Kind: BindType, Type: def.ZeroType, Def: def.ZeroType})
	}
	return env.Set(def.Name.Value, Binding{Kind: BindEnumDef, Def: def})
}

// checkEnum statically checks an `enum` definition form and binds it into env.
func (c *Checker) checkEnum(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	def, err := BuildEnumDef(first, rest, env)
	if err != nil {
		return nil, err
	}
	if err := bindEnumToEnv(def, env); err != nil {
		return nil, typeErr(def.Name.GetToken(), "%v", err)
	}
	if def.ZeroType != nil {
		return def.ZeroType, nil
	}
	return ast.AUnitType, nil
}

// resolveEnumVariantSelection resolves `Enum.Variant` (e.g. `Color.Red`, `Shape.Rect`, `Maybe.Some`).
// Only invoked when memberSym starts with an uppercase letter.
func resolveEnumVariantSelection(def *ast.EnumDef, memberSym *ast.Symbol) (ast.TypeAsserter, error) {
	v := def.Variant(memberSym.Value)
	if v == nil {
		return nil, typeErr(memberSym.GetToken(), "enum %s has no variant '%s'", def.Name.Value, memberSym.Value)
	}
	if len(v.Payloads) == 0 {
		return def.WildcardType(), nil
	}
	return def.VariantConstructorFnType(v), nil
}

// resolveEnumVariantRef resolves a pattern head or bare symbol to an (EnumDef, EnumVariant) pair
// if it refers to either a qualified variant selector (`Color.Red`, `m.Shape.Rect`) or a bare
// variant alias bound in env (`None`, `Some`, `Ok`, `Err`).
func resolveEnumVariantRef(node ast.Node, env *TypeEnv) (def *ast.EnumDef, variant *ast.EnumVariant, isVariant bool, err error) {
	// 1. Qualified selector: `Color.Red`, `Shape.Rect`, `m.Color.Red`.
	if target, memberSym, _, isDot := IsDotList(node); isDot {
		if ast.IsUppercaseIdent(memberSym.Value) {
			b, found, rErr := resolveNamedBinding(target, env)
			if rErr != nil {
				return nil, nil, true, rErr
			}
			if found {
				var enumDef *ast.EnumDef
				switch b.Kind {
				case BindEnumDef:
					enumDef = b.Def.(*ast.EnumDef)
				case BindType:
					if et, ok := b.Type.(*ast.EnumType); ok {
						enumDef = et.Def
					}
				}
				if enumDef != nil {
					v := enumDef.Variant(memberSym.Value)
					if v == nil {
						return nil, nil, true, typeErr(memberSym.GetToken(), "enum %s has no variant '%s'", enumDef.Name.Value, memberSym.Value)
					}
					return enumDef, v, true, nil
				}
			}
		}
	}

	// 2. Bare or module-qualified variant alias (`None`, `Some`, `Ok`, `Err`, `m.Some`).
	if b, found, rErr := resolveNamedBinding(node, env); rErr != nil {
		return nil, nil, false, rErr
	} else if found && b.Kind == BindValue {
		switch d := b.Def.(type) {
		case *ast.EnumValue:
			v := d.Def.Variant(d.Variant)
			if v != nil && len(v.Payloads) == 0 && len(d.Args) == 0 {
				return d.Def, v, true, nil
			}
		case *ast.EnumConstructor:
			return d.Def, d.Variant, true, nil
		}
	}

	return nil, nil, false, nil
}
