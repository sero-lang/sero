package typechecker

import (
	"sort"

	"github.com/sero-lang/sero/ast"
)

type boundPatternVar struct {
	sym *ast.Symbol
	typ ast.TypeAsserter
}

func (c *Checker) checkDef(form *ast.List, first ast.Node, rest *ast.List, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	doc, docTok, hasDoc, err := consumePendingDoc(env, "def", "")
	if err != nil {
		return nil, nil, err
	}
	if len(rest.Value) != 2 {
		return nil, nil, typeErr(first.GetToken(), "def requires a binding pattern and a value expression")
	}
	loweredVal, valType, err := c.Check(rest.Value[1], env)
	if err != nil {
		if c.CollectErrors {
			c.recordError(err)
			loweredVal = rest.Value[1]
			valType = ast.AErrorType
		} else {
			return nil, nil, err
		}
	}
	vars, err := checkIrrefutablePattern(rest.Value[0], valType, env, make(map[string]bool))
	if err != nil {
		if c.CollectErrors {
			c.recordError(err)
			if sym, ok := rest.Value[0].(*ast.Symbol); ok && sym.Value != "_" {
				vars = []boundPatternVar{{sym: sym, typ: ast.AErrorType}}
			} else {
				return form, ast.AErrorType, nil
			}
		} else {
			return nil, nil, err
		}
	}
	if hasDoc && len(vars) == 0 {
		return nil, nil, typeErr(docTok, "doc comment cannot attach to wildcard def binding")
	}
	c.observePatternRefs(rest.Value[0], valType, env)
	var defNode ast.Node
	if len(vars) == 1 {
		if enumDef, variant, isVar, rErr := resolveEnumVariantRef(rest.Value[1], env); rErr == nil && isVar {
			defNode = enumDef.VariantValue(variant, rest.Value[1].GetToken())
		}
	}
	defModKey := ""
	if env.ScopeID() == 0 {
		defModKey = c.CurrentModuleKey
	}
	isLit := isObviousLiteral(rest.Value[1])
	for _, bv := range vars {
		if err := env.Set(bv.sym.Value, Binding{
			Kind:    BindValue,
			Type:    bv.typ,
			Def:     defNode,
			DefTok:  bv.sym.GetToken(),
			ScopeID: env.ScopeID(),
			Doc:     doc,
			ModKey:  defModKey,
		}); err != nil {
			if c.CollectErrors {
				c.recordError(typeErr(bv.sym.GetToken(), "%v", err))
				continue
			}
			return nil, nil, typeErr(bv.sym.GetToken(), "%v", err)
		}
		if c.Observer != nil {
			c.observeDef(DefEvent{
				Kind:         DefVar,
				Name:         bv.sym.Value,
				Token:        bv.sym.GetToken(),
				FormToken:    first.GetToken(),
				EndToken:     formLastToken(rest),
				Type:         bv.typ,
				Doc:          doc,
				OwnerKey:     defModKey,
				ScopeID:      env.ScopeID(),
				DefNode:      defNode,
				IsLiteralRHS: isLit && len(vars) == 1,
			})
		}
	}
	return rebuildListWithHead(form, first, []ast.Node{rest.Value[0], loweredVal}), valType, nil
}

func (c *Checker) checkLet(form *ast.List, first ast.Node, rest *ast.List, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	return c.checkLetWithExpected(form, first, rest, nil, env)
}

func (c *Checker) checkLetWithExpected(form *ast.List, first ast.Node, rest *ast.List, expected ast.TypeAsserter, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	if len(rest.Value) < 2 {
		return nil, nil, typeErr(first.GetToken(), "let requires a binding vector and at least one body expression")
	}
	bindVec, ok := rest.Value[0].(*ast.Vector)
	if !ok {
		return nil, nil, typeErr(rest.Value[0].GetToken(), "let requires a binding vector [...], got %T", rest.Value[0])
	}
	if len(bindVec.Value)%2 != 0 {
		return nil, nil, typeErr(bindVec.GetToken(), "let binding vector requires an even number of forms (pattern/value pairs)")
	}

	letEnv := env.Extend()
	letEnv.SetScopeID(c.nextScopeID())
	loweredBindings := make([]ast.Node, len(bindVec.Value))
	bindingsChanged := false
	for i := 0; i < len(bindVec.Value); i += 2 {
		pat := bindVec.Value[i]
		expr := bindVec.Value[i+1]
		loweredExpr, valType, err := c.Check(expr, letEnv)
		if err != nil {
			if c.CollectErrors {
				c.recordError(err)
				loweredExpr = expr
				valType = ast.AErrorType
			} else {
				return nil, nil, err
			}
		}
		loweredBindings[i] = pat
		loweredBindings[i+1] = loweredExpr
		if loweredExpr != expr {
			bindingsChanged = true
		}
		vars, err := checkIrrefutablePattern(pat, valType, letEnv, make(map[string]bool))
		if err != nil {
			if c.CollectErrors {
				c.recordError(err)
				if sym, ok := pat.(*ast.Symbol); ok && sym.Value != "_" {
					vars = []boundPatternVar{{sym: sym, typ: ast.AErrorType}}
				} else {
					continue
				}
			} else {
				return nil, nil, err
			}
		}
		c.observePatternRefs(pat, valType, letEnv)
		isLit := isObviousLiteral(expr)
		for _, bv := range vars {
			if err := letEnv.Set(bv.sym.Value, Binding{
				Kind:    BindValue,
				Type:    bv.typ,
				DefTok:  bv.sym.GetToken(),
				ScopeID: letEnv.ScopeID(),
			}); err != nil {
				if c.CollectErrors {
					c.recordError(typeErr(bv.sym.GetToken(), "%v", err))
					continue
				}
				return nil, nil, typeErr(bv.sym.GetToken(), "%v", err)
			}
			if c.Observer != nil {
				c.observeDef(DefEvent{
					Kind:         DefVar,
					Name:         bv.sym.Value,
					Token:        bv.sym.GetToken(),
					FormToken:    bv.sym.GetToken(),
					Type:         bv.typ,
					ScopeID:      letEnv.ScopeID(),
					IsLiteralRHS: isLit && len(vars) == 1,
				})
			}
		}
	}

	outBindVec := ast.Node(bindVec)
	if bindingsChanged {
		outBindVec = &ast.Vector{Token: bindVec.Token, Value: loweredBindings, Type: bindVec.Type}
	}

	body := rest.Value[1:]
	loweredBody := make([]ast.Node, len(body))
	var last ast.TypeAsserter = ast.ANilType
	for i, exp := range body {
		var le ast.Node
		var t ast.TypeAsserter
		var err error
		if i == len(body)-1 {
			le, t, err = c.checkExprWithExpected(exp, expected, letEnv)
		} else {
			le, t, err = c.Check(exp, letEnv)
		}
		if err != nil {
			if c.CollectErrors {
				c.recordError(err)
				letEnv.ClearPendingDoc()
				loweredBody[i] = exp
				last = ast.AErrorType
				continue
			}
			return nil, nil, err
		}
		loweredBody[i] = le
		last = t
	}
	c.observeScope(first.GetToken(), formLastToken(rest), letEnv.ScopeID(), letEnv)
	if err := checkNoDanglingDoc(letEnv, "block"); err != nil {
		if c.CollectErrors {
			c.recordError(err)
			letEnv.ClearPendingDoc()
		} else {
			return nil, nil, err
		}
	}
	tail := make([]ast.Node, 1+len(loweredBody))
	tail[0] = outBindVec
	copy(tail[1:], loweredBody)
	return rebuildListWithHead(form, first, tail), last, nil
}

// checkIrrefutablePattern validates a binding pattern for `def` / `let` against valType.
// Only statically guaranteed (irrefutable) patterns are accepted: symbols, wildcards `_`,
// struct patterns `{:field pat ...}`, fixed-length tuple vectors `[p1 p2]`, and exact
// nominal wrappers `(Flags items)` / `(User {:name n})`.
func checkIrrefutablePattern(pattern ast.Node, valType ast.TypeAsserter, env *TypeEnv, seen map[string]bool) ([]boundPatternVar, error) {
	switch p := pattern.(type) {
	case *ast.Symbol:
		if p.Value == "_" {
			return nil, nil
		}
		if seen[p.Value] {
			return nil, typeErr(p.GetToken(), "duplicate binding '%s' in pattern", p.Value)
		}
		seen[p.Value] = true
		// Record concrete inferred type on the binding symbol so Phase 3 can preserve
		// concrete FnType / NominalType / VecType / StructType on values across REPL lines.
		if valType != nil && !ast.ContainsTypeVar(valType) {
			switch vt := valType.(type) {
			case *ast.FnType, *ast.NominalType, *ast.EnumType, *ast.VecType, *ast.MapType,
				*ast.ScopeType, *ast.TaskType, *ast.ChanType, *ast.SelectCaseType, *ast.AtomType:
				p.SetType(valType)
			case *ast.StructType:
				if vt.Entries != nil {
					p.SetType(valType)
				}
			}
		}
		return []boundPatternVar{{sym: p, typ: valType}}, nil

	case *ast.Struct:
		if err := rejectStructFieldDocs(p, "struct patterns"); err != nil {
			return nil, err
		}
		var st *ast.StructType
		switch vt := valType.(type) {
		case *ast.StructType:
			if vt == ast.AAnyStructType {
				return nil, typeErr(p.GetToken(), "cannot destructure struct pattern against %s (field types are unknown)", ast.TypeName(valType))
			}
			st = vt
		case *ast.NominalType:
			if !vt.Def.IsStruct {
				return nil, typeErr(p.GetToken(), "cannot destructure struct pattern against %s", ast.TypeName(valType))
			}
			body, ok := vt.InstantiatedBody().(*ast.StructType)
			if !ok {
				return nil, typeErr(p.GetToken(), "cannot destructure struct pattern against %s", ast.TypeName(valType))
			}
			st = body
		default:
			return nil, typeErr(p.GetToken(), "cannot destructure struct pattern against %s", ast.TypeName(valType))
		}

		keys := sortedStructKeys(p)
		var out []boundPatternVar
		for _, k := range keys {
			entry := p.Entries[k]
			ft, exists := st.Entries[k]
			if !exists {
				return nil, typeErr(entry.Key.GetToken(), "struct %s has no field %s", ast.TypeName(valType), k)
			}
			sub, err := checkIrrefutablePattern(entry.Value, ft.Type, env, seen)
			if err != nil {
				return nil, err
			}
			out = append(out, sub...)
		}
		return out, nil

	case *ast.Vector:
		switch vt := valType.(type) {
		case *ast.VecLiteralType:
			if len(vt.ElementType) != len(p.Value) {
				return nil, typeErr(p.GetToken(), "vector pattern has %d elements, but target tuple has %d", len(p.Value), len(vt.ElementType))
			}
			var out []boundPatternVar
			for i, elem := range p.Value {
				sub, err := checkIrrefutablePattern(elem, vt.ElementType[i], env, seen)
				if err != nil {
					return nil, err
				}
				out = append(out, sub...)
			}
			return out, nil
		case *ast.VecType:
			return nil, typeErr(p.GetToken(), "cannot destructure dynamic %s in def/let; use match to handle length safely", ast.TypeName(valType))
		default:
			return nil, typeErr(p.GetToken(), "cannot destructure vector pattern against %s", ast.TypeName(valType))
		}

	case *ast.List:
		if len(p.Value) >= 1 {
			if isQuotePatternHead(p.Value[0]) {
				return nil, typeErr(nodeToken(p, nil), "cannot use refutable pattern %s in def/let; use match instead", p.String())
			}
			if sym, ok := p.Value[0].(*ast.Symbol); ok && sym.Value == "list" {
				return nil, typeErr(nodeToken(p, nil), "cannot destructure dynamic List in def/let; use match to handle length safely")
			}
		}
		if len(p.Value) != 2 {
			return nil, typeErr(nodeToken(p, nil), "invalid destructuring pattern: expected (Type pattern)")
		}
		nt, isNT := valType.(*ast.NominalType)
		if !isNT {
			return nil, typeErr(nodeToken(p, nil), "cannot destructure nominal pattern %s against %s; use match for unions or non-nominal types", p.Value[0].String(), ast.TypeName(valType))
		}
		if err := checkIrrefutableNominalHead(p.Value[0], nt, env); err != nil {
			return nil, err
		}
		innerType := ast.TypeAsserter(nt)
		if !nt.Def.IsStruct {
			innerType = nt.InstantiatedBody()
		}
		return checkIrrefutablePattern(p.Value[1], innerType, env, seen)

	default:
		return nil, typeErr(pattern.GetToken(), "cannot use refutable pattern %s in def/let; use match instead", pattern.String())
	}
}

func checkIrrefutableNominalHead(head ast.Node, target *ast.NominalType, env *TypeEnv) error {
	if b, found, err := resolveNamedBinding(head, env); err != nil {
		return err
	} else if found {
		switch b.Kind {
		case BindNominalDef:
			def := b.Def.(*ast.NominalDef)
			if def != target.Def {
				return typeErr(nodeToken(head, nil), "nominal pattern %s cannot destructure value of type %s", head.String(), ast.TypeName(target))
			}
			return nil
		case BindType:
			if patNT, ok := b.Type.(*ast.NominalType); ok {
				if patNT.Def != target.Def || !ast.IsAssignableTo(target, patNT) {
					return typeErr(nodeToken(head, nil), "nominal pattern %s cannot destructure value of type %s", head.String(), ast.TypeName(target))
				}
				return nil
			}
		}
	}
	patType, err := EvalTypeExpr(nil, head, env)
	if err != nil {
		return err
	}
	patNT, ok := patType.(*ast.NominalType)
	if !ok {
		return typeErr(nodeToken(head, nil), "destructuring pattern %s expects a nominal type, got %s", head.String(), ast.TypeName(patType))
	}
	if patNT.Def != target.Def || !ast.IsAssignableTo(target, patNT) {
		return typeErr(nodeToken(head, nil), "nominal pattern %s cannot destructure value of type %s", head.String(), ast.TypeName(target))
	}
	return nil
}

// bindParamPatternsToTypeEnv validates each parameter pattern in pats against its
// corresponding type in fnType (sharing one duplicate-binding set across all parameters)
// and binds every extracted variable into bodyEnv.
func bindParamPatternsToTypeEnv(bodyEnv *TypeEnv, pats []ast.Node, fnType *ast.FnType, env *TypeEnv) error {
	seen := make(map[string]bool, len(pats))
	for i, pat := range pats {
		var paramType ast.TypeAsserter
		if vt, isVar := fnType.Args[i].(*ast.VariadicType); isVar {
			paramType = &ast.ListType{Token: vt.Token, ElementType: vt.ElementType}
		} else {
			paramType = fnType.Args[i]
		}
		vars, err := checkIrrefutablePattern(pat, paramType, env, seen)
		if err != nil {
			return err
		}
		for _, bv := range vars {
			bodyEnv.SetReplace(bv.sym.Value, Binding{Kind: BindValue, Type: bv.typ, DefTok: bv.sym.GetToken(), ScopeID: bodyEnv.ScopeID()})
		}
	}
	return nil
}

func (c *Checker) bindParamPatternsObserved(bodyEnv *TypeEnv, pats []ast.Node, fnType *ast.FnType, env *TypeEnv, isAnonFn bool) error {
	seen := make(map[string]bool, len(pats))
	for i, pat := range pats {
		var paramType ast.TypeAsserter
		if vt, isVar := fnType.Args[i].(*ast.VariadicType); isVar {
			paramType = &ast.ListType{Token: vt.Token, ElementType: vt.ElementType}
		} else {
			paramType = fnType.Args[i]
		}
		vars, err := checkIrrefutablePattern(pat, paramType, env, seen)
		if err != nil {
			return err
		}
		c.observePatternRefs(pat, paramType, env)
		for _, bv := range vars {
			bodyEnv.SetReplace(bv.sym.Value, Binding{
				Kind:    BindValue,
				Type:    bv.typ,
				DefTok:  bv.sym.GetToken(),
				ScopeID: bodyEnv.ScopeID(),
			})
			if c.Observer != nil {
				c.observeDef(DefEvent{
					Kind:        DefParam,
					Name:        bv.sym.Value,
					Token:       bv.sym.GetToken(),
					Type:        bv.typ,
					ScopeID:     bodyEnv.ScopeID(),
					IsAnonParam: isAnonFn,
				})
			}
		}
	}
	return nil
}

func sortedStructKeys(s *ast.Struct) []string {
	keys := make([]string, 0, len(s.Entries))
	for k := range s.Entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// resolveStructPatternFields resolves each key's static type for a struct `match` pattern
// against targetType. It returns the per-key field types, the matched struct type (for union
// narrowing when all sub-patterns are exhaustive), and whether targetType is fully covered
// structurally by a struct pattern.
func resolveStructPatternFields(p *ast.Struct, targetType ast.TypeAsserter) (fieldTypes map[string]ast.TypeAsserter, matchedType ast.TypeAsserter, coversTarget bool, err error) {
	if err := rejectStructFieldDocs(p, "struct patterns"); err != nil {
		return nil, nil, false, err
	}
	keys := sortedStructKeys(p)
	if targetType == ast.ExpType || targetType == ast.AAnyStructType {
		ft := make(map[string]ast.TypeAsserter, len(keys))
		for _, k := range keys {
			ft[k] = ast.ExpType
		}
		return ft, nil, false, nil
	}

	switch t := targetType.(type) {
	case *ast.StructType:
		ft := make(map[string]ast.TypeAsserter, len(keys))
		for _, k := range keys {
			entry, exists := t.Entries[k]
			if !exists {
				return nil, nil, false, typeErr(p.Entries[k].Key.GetToken(), "struct %s has no field %s", ast.TypeName(targetType), k)
			}
			ft[k] = entry.Type
		}
		return ft, t, true, nil

	case *ast.NominalType:
		if !t.Def.IsStruct {
			return nil, nil, false, typeErr(p.GetToken(), "struct pattern cannot match type %s", ast.TypeName(targetType))
		}
		st, ok := t.InstantiatedBody().(*ast.StructType)
		if !ok {
			return nil, nil, false, typeErr(p.GetToken(), "struct pattern cannot match type %s", ast.TypeName(targetType))
		}
		ft := make(map[string]ast.TypeAsserter, len(keys))
		for _, k := range keys {
			entry, exists := st.Entries[k]
			if !exists {
				return nil, nil, false, typeErr(p.Entries[k].Key.GetToken(), "struct %s has no field %s", ast.TypeName(targetType), k)
			}
			ft[k] = entry.Type
		}
		return ft, t, true, nil

	case *ast.Union:
		perKey := make(map[string][]ast.TypeAsserter, len(keys))
		var matchedVariants []ast.TypeAsserter
		for _, v := range t.Variants {
			subFT, subMT, _, subErr := resolveStructPatternFields(p, v)
			if subErr == nil {
				for _, k := range keys {
					perKey[k] = append(perKey[k], subFT[k])
				}
				if subMT != nil {
					matchedVariants = append(matchedVariants, subMT)
				}
			}
		}
		if len(matchedVariants) == 0 && len(perKey) == 0 && len(keys) > 0 {
			return nil, nil, false, typeErr(p.GetToken(), "struct pattern cannot match type %s", ast.TypeName(targetType))
		}
		if len(matchedVariants) == 0 && len(keys) == 0 {
			// Empty struct pattern `{}` matches if any variant is a struct.
			hasStruct := false
			for _, v := range t.Variants {
				if _, _, _, subErr := resolveStructPatternFields(p, v); subErr == nil {
					hasStruct = true
					break
				}
			}
			if !hasStruct {
				return nil, nil, false, typeErr(p.GetToken(), "struct pattern cannot match type %s", ast.TypeName(targetType))
			}
		}
		ft := make(map[string]ast.TypeAsserter, len(keys))
		for _, k := range keys {
			ft[k] = ast.CombineTypes(perKey[k]...)
		}
		var combinedMatched ast.TypeAsserter
		if len(matchedVariants) > 0 {
			combinedMatched = ast.CombineTypes(matchedVariants...)
		}
		return ft, combinedMatched, len(matchedVariants) == len(t.Variants), nil

	default:
		return nil, nil, false, typeErr(p.GetToken(), "struct pattern cannot match type %s", ast.TypeName(targetType))
	}
}
