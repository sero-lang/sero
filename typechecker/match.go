package typechecker

import (
	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

// checkMatch type-checks a `match` expression without an expected return type,
// delegating to checkMatchWithExpected.
func (c *Checker) checkMatch(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	return c.checkMatchWithExpected(first, rest, nil, env)
}

func (c *Checker) checkMatchWithExpected(first ast.Node, rest *ast.List, expected ast.TypeAsserter, env *TypeEnv) (ast.TypeAsserter, error) {
	if len(rest.Value) < 2 {
		return nil, typeErr(first.GetToken(), "match requires a target expression and at least one clause")
	}

	targetType, err := c.Check(ast.Car(rest), env)
	if err != nil {
		return nil, err
	}

	clauses := ast.Cdr(rest)
	var branchTypes []ast.TypeAsserter
	remaining := targetType

	for _, clause := range clauses.Value {
		clauseList, ok := clause.(*ast.List)
		if !ok || len(clauseList.Value) < 2 {
			return nil, typeErr(nodeToken(clause, first.GetToken()), "match clause must have a pattern and a body")
		}
		pattern := ast.Car(clauseList)
		body := ast.Cdr(clauseList)

		bindings, matchedType, err := checkPattern(pattern, remaining, env)
		if err != nil {
			return nil, err
		}

		clauseEnv := env.Extend()
		for name, t := range bindings {
			clauseEnv.SetReplace(name, Binding{Kind: BindValue, Type: t})
		}

		bodyWithDo := ast.Cons(
			&ast.Symbol{
				Value: "do",
				Token: &tokens.Token{Literal: "do"},
				Type:  ast.ASymbolType,
			},
			body,
		)
		bt, err := c.checkExprWithExpected(bodyWithDo, expected, clauseEnv)
		if err != nil {
			return nil, err
		}
		branchTypes = append(branchTypes, bt)
		if matchedType != nil {
			remaining = subtractMatchedType(remaining, matchedType)
		}
	}

	if len(branchTypes) == 0 {
		return nil, typeErr(first.GetToken(), "match requires at least one valid clause")
	}
	return ast.CombineTypes(branchTypes...), nil
}

// checkPattern validates one match clause pattern against the residual targetType.
// Returns the variable bindings introduced in the clause body and the matched type
// to subtract from subsequent clauses' residual union type (nil for catch-alls/wildcards).
func checkPattern(pattern ast.Node, targetType ast.TypeAsserter, env *TypeEnv) (map[string]ast.TypeAsserter, ast.TypeAsserter, error) {
	switch p := pattern.(type) {
	// Wildcard `_`, lowercase catch-all binding `val`, or bare Capitalized type symbol (`Nil`, `Symbol`, `Printable`, `MyType`, `Ok`, `Box`)
	case *ast.Symbol:
		if p.Value == "_" {
			return map[string]ast.TypeAsserter{}, nil, nil
		}
		if ast.IsLowercaseIdent(p.Value) {
			return map[string]ast.TypeAsserter{p.Value: targetType}, nil, nil
		}
		if b, found := env.Get(p.Value); found && b.Kind == BindNominalDef {
			def := b.Def.(*ast.NominalDef)
			matchedType, _ := resolveNominalDefPatternTypes(def, targetType)
			return map[string]ast.TypeAsserter{}, matchedType, nil
		}
		patType, err := EvalTypeExpr(nil, p, env)
		if err != nil {
			return nil, nil, err
		}
		if tv, ok := patType.(*ast.TypeVar); ok {
			return nil, nil, typeErr(p.GetToken(), "cannot match on erased type variable '%s'; match concrete variants first and use a lowercase catch-all binding", tv.Name)
		}
		return map[string]ast.TypeAsserter{}, patType, nil

	// Type + binding: (Int n), (MyInt n), (Ok val), (User u), (Box b), ((Box Int) b), (Printable p), (m.User u), or bare m.User
	case *ast.List:
		if b, isMod, err := ResolveModuleMemberBinding(p, env); isMod {
			if err != nil {
				return nil, nil, err
			}
			if b.Kind == BindNominalDef {
				def := b.Def.(*ast.NominalDef)
				matchedType, _ := resolveNominalDefPatternTypes(def, targetType)
				return map[string]ast.TypeAsserter{}, matchedType, nil
			}
			patType, err := EvalTypeExpr(nil, p, env)
			if err != nil {
				return nil, nil, err
			}
			return map[string]ast.TypeAsserter{}, patType, nil
		}
		if len(p.Value) < 1 || len(p.Value) > 2 {
			return nil, nil, typeErr(nodeToken(p, nil), "invalid match type pattern: expected (Type) or (Type binding)")
		}
		if sym, ok := p.Value[0].(*ast.Symbol); ok {
			if ast.IsLowercaseIdent(sym.Value) {
				return nil, nil, typeErr(sym.GetToken(), "cannot match on erased type variable '%s'; match concrete variants first and use a lowercase catch-all binding", sym.Value)
			}
		}
		// Bare generic nominal constructor pattern: `(Ok val)`, `(Err e)`, `(Box b)`, `(m.Box b)`
		if b, found, err := resolveNamedBinding(p.Value[0], env); err != nil {
			return nil, nil, err
		} else if found && b.Kind == BindNominalDef {
			def := b.Def.(*ast.NominalDef)
			matchedType, bindType := resolveNominalDefPatternTypes(def, targetType)
			bindings := map[string]ast.TypeAsserter{}
			if len(p.Value) == 2 {
				bindSym, ok := p.Value[1].(*ast.Symbol)
				if !ok {
					return nil, nil, typeErr(p.Value[1].GetToken(), "expected a binding symbol in match pattern, got %T", p.Value[1])
				}
				if bindSym.Value != "_" {
					bindings[bindSym.Value] = bindType
				}
			}
			return bindings, matchedType, nil
		}
		patType, err := EvalTypeExpr(nil, p.Value[0], env)
		if err != nil {
			return nil, nil, err
		}
		if tv, ok := patType.(*ast.TypeVar); ok {
			return nil, nil, typeErr(p.Value[0].GetToken(), "cannot match on erased type variable '%s'; match concrete variants first and use a lowercase catch-all binding", tv.Name)
		}
		bindType := patType
		// Nominal wrapper `type` destructures one wrapper layer: `(MyInt n)` -> `n : Int`, `((Ok Int) n)` -> `n : Int`.
		// Nominal `struct` binds the struct value directly: `(User u)` -> `u : User`, `((Box Int) b)` -> `b : (Box Int)`.
		// Bare container patterns `(List xs)` / `(Vec xs)` narrow to the matching container variant(s) in targetType.
		if nt, ok := patType.(*ast.NominalType); ok && !nt.Def.IsStruct {
			bindType = nt.InstantiatedBody()
		} else if patType == ast.AListType {
			if narrowed := narrowContainerPattern(targetType, true); narrowed != nil {
				bindType = narrowed
				patType = narrowed
			}
		} else if patType == ast.AVecType {
			if narrowed := narrowContainerPattern(targetType, false); narrowed != nil {
				bindType = narrowed
				patType = narrowed
			}
		}
		bindings := map[string]ast.TypeAsserter{}
		if len(p.Value) == 2 {
			bindSym, ok := p.Value[1].(*ast.Symbol)
			if !ok {
				return nil, nil, typeErr(p.Value[1].GetToken(), "expected a binding symbol in match pattern, got %T", p.Value[1])
			}
			if bindSym.Value != "_" {
				bindings[bindSym.Value] = bindType
			}
		}
		return bindings, patType, nil

	// Vector destructure: [a b]
	case *ast.Vector:
		elemTypes, err := resolveVectorPatternTypes(p, targetType)
		if err != nil {
			return nil, nil, err
		}
		bindings := make(map[string]ast.TypeAsserter, len(p.Value))
		for i, elem := range p.Value {
			sym, ok := elem.(*ast.Symbol)
			if !ok {
				return nil, nil, typeErr(elem.GetToken(), "expected a binding symbol in vector match pattern, got %T", elem)
			}
			if sym.Value != "_" {
				bindings[sym.Value] = elemTypes[i]
			}
		}
		return bindings, nil, nil

	// Literal patterns
	case *ast.Number:
		b, err := checkLiteralPattern(p.GetToken(), ast.AIntType, targetType)
		return b, nil, err
	case *ast.String:
		b, err := checkLiteralPattern(p.GetToken(), ast.AStrType, targetType)
		return b, nil, err
	case *ast.Boolean:
		b, err := checkLiteralPattern(p.GetToken(), ast.ABoolType, targetType)
		return b, nil, err
	case *ast.Nil:
		b, err := checkLiteralPattern(p.GetToken(), ast.ANilType, targetType)
		return b, ast.ANilType, err
	case *ast.Keyword:
		b, err := checkLiteralPattern(p.GetToken(), ast.AKeywordType, targetType)
		return b, nil, err
	default:
		return nil, nil, typeErr(pattern.GetToken(), "unsupported match pattern %T", pattern)
	}
}

// narrowContainerPattern extracts concrete *ListType (when isList) or *VecType/*VecLiteralType
// variants from targetType so `(List xs)` on `(Union Int (List (Tree Int)))` binds `xs : (List (Tree Int))`.
func narrowContainerPattern(targetType ast.TypeAsserter, isList bool) ast.TypeAsserter {
	if targetType == nil || targetType == ast.AAnyType || targetType == ast.ExpType {
		return nil
	}
	var matched []ast.TypeAsserter
	var collect func(t ast.TypeAsserter)
	collect = func(t ast.TypeAsserter) {
		switch v := t.(type) {
		case *ast.ListType:
			if isList {
				matched = append(matched, v)
			}
		case *ast.VecType, *ast.VecLiteralType:
			if !isList {
				matched = append(matched, v)
			}
		case *ast.Union:
			if v == ast.ExpType {
				return
			}
			for _, variant := range v.Variants {
				collect(variant)
			}
		}
	}
	collect(targetType)
	if len(matched) == 0 {
		return nil
	}
	return ast.CombineTypes(matched...)
}

// resolveNominalDefPatternTypes infers the matched *NominalType(s) and binding type
// for a bare generic nominal pattern such as `(Ok val)` or `(Box b)` against targetType.
func resolveNominalDefPatternTypes(def *ast.NominalDef, targetType ast.TypeAsserter) (matchedType ast.TypeAsserter, bindType ast.TypeAsserter) {
	var matched []*ast.NominalType
	var collect func(t ast.TypeAsserter)
	collect = func(t ast.TypeAsserter) {
		switch v := t.(type) {
		case *ast.NominalType:
			if v.Def == def {
				matched = append(matched, v)
			}
		case *ast.Union:
			if v == ast.ExpType {
				return
			}
			for _, variant := range v.Variants {
				collect(variant)
			}
		}
	}
	collect(targetType)

	if len(matched) == 0 {
		anyArgs := make([]ast.TypeAsserter, len(def.TypeParams))
		for i := range anyArgs {
			anyArgs[i] = ast.AAnyType
		}
		fallback := &ast.NominalType{Token: def.Token, Def: def, TypeArgs: anyArgs}
		if def.IsStruct {
			return fallback, fallback
		}
		return fallback, fallback.InstantiatedBody()
	}

	matchedAsserters := make([]ast.TypeAsserter, len(matched))
	for i, m := range matched {
		matchedAsserters[i] = m
	}
	matchedType = ast.CombineTypes(matchedAsserters...)
	if def.IsStruct {
		return matchedType, matchedType
	}
	bodies := make([]ast.TypeAsserter, len(matched))
	for i, m := range matched {
		bodies[i] = m.InstantiatedBody()
	}
	return matchedType, ast.CombineTypes(bodies...)
}

// subtractMatchedType removes a matched concrete variant from a Union target so
// subsequent catch-all bindings receive the narrowed residual type (e.g. `(Union Nil a)` minus `Nil` -> `a`).
func subtractMatchedType(remaining, matched ast.TypeAsserter) ast.TypeAsserter {
	if remaining == nil || matched == nil || remaining == ast.ExpType || remaining == ast.AAnyType {
		return remaining
	}
	variants := unwrapUnionVariants(remaining)
	if len(variants) == 0 {
		return remaining
	}
	var kept []ast.TypeAsserter
	matchedKey := ast.TypeKey(matched)
	for _, v := range variants {
		if ast.TypeKey(v) == matchedKey || ast.IsAssignableTo(v, matched) {
			continue
		}
		kept = append(kept, v)
	}
	if len(kept) == 0 {
		return remaining
	}
	return ast.CombineTypes(kept...)
}

func checkLiteralPattern(tok *tokens.Token, litType, targetType ast.TypeAsserter) (map[string]ast.TypeAsserter, error) {
	if isLiteralCompatibleWithTarget(litType, targetType) {
		return map[string]ast.TypeAsserter{}, nil
	}
	return nil, typeErr(tok, "match literal of type %s cannot match target of type %s",
		ast.TypeName(litType), ast.TypeName(targetType))
}

func isLiteralCompatibleWithTarget(litType, targetType ast.TypeAsserter) bool {
	if targetType == ast.AAnyType || targetType == ast.ExpType {
		return true
	}
	if ast.IsAssignableTo(litType, targetType) || ast.IsAssignableTo(targetType, litType) {
		return true
	}
	if u, ok := targetType.(*ast.Union); ok {
		for _, v := range u.Variants {
			if isLiteralCompatibleWithTarget(litType, v) {
				return true
			}
		}
	}
	return false
}

func resolveVectorPatternTypes(vec *ast.Vector, targetType ast.TypeAsserter) ([]ast.TypeAsserter, error) {
	n := len(vec.Value)
	if targetType == ast.AAnyType {
		res := make([]ast.TypeAsserter, n)
		for i := range res {
			res[i] = ast.AAnyType
		}
		return res, nil
	}
	if targetType == ast.ExpType {
		res := make([]ast.TypeAsserter, n)
		for i := range res {
			res[i] = ast.ExpType
		}
		return res, nil
	}
	switch t := targetType.(type) {
	case *ast.VecLiteralType:
		if len(t.ElementType) != n {
			return nil, typeErr(vec.GetToken(), "vector pattern has %d elements, but target tuple has %d", n, len(t.ElementType))
		}
		return t.ElementType, nil
	case *ast.VecType:
		elem := t.ElementType
		if elem == nil {
			elem = ast.ExpType
		}
		res := make([]ast.TypeAsserter, n)
		for i := range res {
			res[i] = elem
		}
		return res, nil
	case *ast.Union:
		// Find vector variants in the union that can match this pattern length.
		var perPos [][]ast.TypeAsserter
		for _, v := range t.Variants {
			sub, err := resolveVectorPatternTypes(vec, v)
			if err == nil {
				if perPos == nil {
					perPos = make([][]ast.TypeAsserter, n)
				}
				for i := 0; i < n; i++ {
					perPos[i] = append(perPos[i], sub[i])
				}
			}
		}
		if perPos != nil {
			res := make([]ast.TypeAsserter, n)
			for i := 0; i < n; i++ {
				res[i] = ast.CombineTypes(perPos[i]...)
			}
			return res, nil
		}
		return nil, typeErr(vec.GetToken(), "vector pattern cannot match type %s", ast.TypeName(targetType))
	default:
		return nil, typeErr(vec.GetToken(), "vector pattern cannot match type %s", ast.TypeName(targetType))
	}
}
