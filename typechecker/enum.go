package typechecker

import (
	"github.com/sero-lang/sero/ast"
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

	var pendingVariantDoc *ast.PendingDoc
	for _, vn := range variantNodes {
		if dl, isDoc := IsDocForm(vn); isDoc {
			docText, docTok, err := ParseDocForm(dl)
			if err != nil {
				return nil, err
			}
			if pendingVariantDoc != nil {
				return nil, typeErr(docTok, "duplicate doc comment in enum %s", nameSym.Value)
			}
			pendingVariantDoc = &ast.PendingDoc{Text: docText, Token: docTok}
			continue
		}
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
		if vSym.Value == nameSym.Value {
			return nil, typeErr(vSym.GetToken(), "enum %s: variant name '%s' conflicts with enum name", nameSym.Value, vSym.Value)
		}
		if _, exists := env.GetLocal(vSym.Value); exists {
			return nil, typeErr(vSym.GetToken(), "redefinition of '%s'", vSym.Value)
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
		if pendingVariantDoc != nil {
			variant.Doc = pendingVariantDoc.Text
			pendingVariantDoc = nil
		}
		def.Variants = append(def.Variants, variant)
		def.VariantByName[vSym.Value] = variant
	}

	if pendingVariantDoc != nil {
		return nil, typeErr(pendingVariantDoc.Token, "dangling doc comment at end of enum %s", nameSym.Value)
	}
	if len(def.Variants) == 0 {
		return nil, typeErr(first.GetToken(), "enum %s requires at least one variant", nameSym.Value)
	}

	return def, nil
}

// bindEnumToEnv registers an EnumDef (BindType if 0-param, BindEnumDef if generic)
// and all of its variant constructors directly into env (Elm-style module-scoped variants).
func bindEnumToEnv(def *ast.EnumDef, env *TypeEnv) error {
	if def.ZeroType != nil {
		if err := env.Set(def.Name.Value, Binding{Kind: BindType, Type: def.ZeroType, Def: def.ZeroType}); err != nil {
			return err
		}
	} else {
		if err := env.Set(def.Name.Value, Binding{Kind: BindEnumDef, Def: def}); err != nil {
			return err
		}
	}
	for _, v := range def.Variants {
		var varType ast.TypeAsserter
		if len(v.Payloads) == 0 {
			varType = def.WildcardType()
		} else {
			varType = def.VariantConstructorFnType(v)
		}
		if err := env.Set(v.Name, Binding{
			Kind: BindValue,
			Type: varType,
			Def:  def.VariantValue(v, v.Token),
		}); err != nil {
			return err
		}
	}
	return nil
}

// checkEnum statically checks an `enum` definition form and binds it into env.
func (c *Checker) checkEnum(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	doc, _, _, err := consumePendingDoc(env, "enum", "")
	if err != nil {
		return nil, err
	}
	def, err := BuildEnumDef(first, rest, env)
	if err != nil {
		return nil, err
	}
	def.Doc = doc
	def.PackageID = c.CurrentPackageID
	def.ModuleKey = c.CurrentModuleKey
	env.MarkLocalHost(def)
	if err := bindEnumToEnv(def, env); err != nil {
		return nil, typeErr(def.Name.GetToken(), "%v", err)
	}
	if c.Observer != nil {
		var retType ast.TypeAsserter = def.ZeroType
		if retType == nil {
			retType = def.WildcardType()
		}
		c.observeDef(DefEvent{
			Kind:      DefEnum,
			Name:      def.Name.Value,
			Token:     def.Name.GetToken(),
			FormToken: first.GetToken(),
			EndToken:  formLastToken(rest),
			Type:      retType,
			Doc:       doc,
			OwnerKey:  c.CurrentModuleKey,
			ScopeID:   env.ScopeID(),
			DefNode:   def,
		})
		bodyEnv := env.Extend()
		variantStart := 1
		if len(rest.Value) >= 2 {
			if vec, ok := rest.Value[1].(*ast.Vector); ok {
				variantStart = 2
				for _, tpNode := range vec.Value {
					if tpSym, ok := tpNode.(*ast.Symbol); ok {
						tv := &ast.TypeVar{Token: tpSym.GetToken(), Name: tpSym.Value}
						bodyEnv.SetReplace(tpSym.Value, Binding{Kind: BindType, Type: tv, Def: tv, DefTok: tpSym.GetToken()})
						c.observeDef(DefEvent{
							Kind:      DefTypeParam,
							Name:      tpSym.Value,
							Token:     tpSym.GetToken(),
							OwnerKey:  c.CurrentModuleKey,
							OwnerName: def.Name.Value,
							ScopeID:   env.ScopeID(),
						})
					}
				}
			}
		}
		for _, v := range def.Variants {
			var vType ast.TypeAsserter
			if len(v.Payloads) == 0 {
				vType = def.WildcardType()
			} else {
				vType = def.VariantConstructorFnType(v)
			}
			c.observeDef(DefEvent{
				Kind:      DefEnumVariant,
				Name:      v.Name,
				Token:     v.Token,
				FormToken: v.Token,
				Type:      vType,
				Doc:       v.Doc,
				OwnerKey:  c.CurrentModuleKey,
				OwnerName: def.Name.Value,
				ScopeID:   env.ScopeID(),
				DefNode:   def.VariantValue(v, v.Token),
			})
		}
		for i := variantStart; i < len(rest.Value); i++ {
			if l, ok := rest.Value[i].(*ast.List); ok && len(l.Value) > 1 {
				if _, isDoc := IsDocForm(l); !isDoc {
					for _, pNode := range l.Value[1:] {
						c.observeTypeExpr(pNode, bodyEnv)
					}
				}
			}
		}
	}
	if def.ZeroType != nil {
		return def.ZeroType, nil
	}
	return ast.ANilType, nil
}

// resolveEnumVariantRef resolves a bare or module-qualified variant symbol
// (`Red`, `Circle`, `m/Red`, `m/Circle`, `None`, `Some`, `Ok`, `Err`) to its (EnumDef, EnumVariant).
func resolveEnumVariantRef(node ast.Node, env *TypeEnv) (def *ast.EnumDef, variant *ast.EnumVariant, isVariant bool, err error) {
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
