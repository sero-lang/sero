package typechecker

import (
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

// patternMatchInfo holds the static analysis result for one `match` pattern.
type patternMatchInfo struct {
	bindings    map[string]ast.TypeAsserter
	matchedType ast.TypeAsserter     // concrete type fully matched (for Union subtraction), nil for wildcard/catch-all or partial
	enumDef     *ast.EnumDef         // non-nil when pattern matches a specific enum variant
	enumVariant string               // variant name when enumDef != nil
	boolLit     *bool                // non-nil when pattern is literal `true` or `false`
	listCov     *listPatternCoverage // non-nil when `(list ...)` or `'()` contributes exhaustive prefix length coverage
	exhaustive  bool                 // true when pattern irrefutably covers its matched variant/type/target
}

// checkMatch type-checks and lowers a `match` expression without an expected return type,
// delegating to checkMatchWithExpected.
func (c *Checker) checkMatch(form *ast.List, first ast.Node, rest *ast.List, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	return c.checkMatchWithExpected(form, first, rest, nil, env)
}

func (c *Checker) checkMatchWithExpected(form *ast.List, first ast.Node, rest *ast.List, expected ast.TypeAsserter, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	if len(rest.Value) < 2 {
		return nil, nil, typeErr(first.GetToken(), "match requires a target expression and at least one clause")
	}

	loweredTarget, targetType, err := c.Check(ast.Car(rest), env)
	if err != nil {
		if c.CollectErrors {
			c.recordError(err)
			loweredTarget = ast.Car(rest)
			targetType = ast.AErrorType
		} else {
			return nil, nil, err
		}
	}

	clauses := ast.Cdr(rest)
	loweredClauses := make([]ast.Node, len(clauses.Value))
	var branchTypes []ast.TypeAsserter
	remaining := targetType
	coveredAll := ast.IsErrorType(targetType)
	coveredTrue := false
	coveredFalse := false
	coveredEnumVariants := make(map[*ast.EnumDef]map[string]bool)
	coveredLists := newListCoverageTracker()

	for ci, clause := range clauses.Value {
		clauseList, ok := clause.(*ast.List)
		if !ok || len(clauseList.Value) < 2 {
			err := typeErr(nodeToken(clause, first.GetToken()), "match clause must have a pattern and a body")
			if c.CollectErrors {
				c.recordError(err)
				loweredClauses[ci] = clause
				continue
			}
			return nil, nil, err
		}
		pattern := ast.Car(clauseList)
		body := ast.Cdr(clauseList)

		var info patternMatchInfo
		if ast.IsErrorType(remaining) {
			info = patternMatchInfo{bindings: map[string]ast.TypeAsserter{}, exhaustive: true}
		} else {
			info, err = checkPatternRec(pattern, remaining, env, make(map[string]bool))
			if err != nil {
				if c.CollectErrors {
					c.recordError(err)
					loweredClauses[ci] = clause
					continue
				}
				return nil, nil, err
			}
		}

		clauseEnv := env.Extend()
		clauseEnv.SetScopeID(c.nextScopeID())
		patSyms := make(map[string]*tokens.Token)
		if c.Observer != nil {
			c.observeMatchPattern(pattern, remaining, info.bindings, patSyms, env)
		}
		for name, t := range info.bindings {
			defTok := patSyms[name]
			clauseEnv.SetReplace(name, Binding{
				Kind:    BindValue,
				Type:    t,
				DefTok:  defTok,
				ScopeID: clauseEnv.ScopeID(),
			})
			if c.Observer != nil && defTok != nil {
				c.observeDef(DefEvent{
					Kind:    DefMatchBind,
					Name:    name,
					Token:   defTok,
					Type:    t,
					ScopeID: clauseEnv.ScopeID(),
				})
			}
		}

		bodyWithDo := ast.Cons(
			&ast.Symbol{
				Value: "do",
				Token: &tokens.Token{Literal: "do"},
				Type:  ast.ASymbolType,
			},
			body,
		)
		loweredBody, bt, err := c.checkExprWithExpected(bodyWithDo, expected, clauseEnv)
		c.observeScope(nodeToken(clauseList, first.GetToken()), formLastToken(clauseList), clauseEnv.ScopeID(), clauseEnv)
		if err != nil {
			if c.CollectErrors {
				c.recordError(err)
				clauseEnv.ClearPendingDoc()
				loweredClauses[ci] = clauseList
				branchTypes = append(branchTypes, ast.AErrorType)
				continue
			}
			return nil, nil, err
		}
		if err := checkNoDanglingDoc(clauseEnv, "block"); err != nil {
			if c.CollectErrors {
				c.recordError(err)
				clauseEnv.ClearPendingDoc()
			} else {
				return nil, nil, err
			}
		}
		loweredClauses[ci] = rebuildListWithHead(clauseList, pattern, unwrapDoBody(loweredBody, body))
		branchTypes = append(branchTypes, bt)

		// Update exhaustiveness and residual union narrowing.
		if !coveredAll {
			if info.exhaustive && info.matchedType == nil && info.enumDef == nil && info.boolLit == nil && info.listCov == nil {
				// Wildcard `_`, catch-all binding `x`, or exhaustive structural match on entire remaining target.
				coveredAll = true
			} else if info.listCov != nil {
				coveredLists.record(info.listCov)
				if coveredLists.isExhaustive() {
					if fullList := resolveListMatchedType(remaining); fullList != nil {
						if remainingCovers(remaining, fullList) {
							coveredAll = true
						} else {
							remaining = subtractMatchedType(remaining, fullList)
						}
					}
				}
			} else if info.enumDef != nil && info.exhaustive {
				vset := coveredEnumVariants[info.enumDef]
				if vset == nil {
					vset = make(map[string]bool, len(info.enumDef.Variants))
					coveredEnumVariants[info.enumDef] = vset
				}
				vset[info.enumVariant] = true
				if len(vset) == len(info.enumDef.Variants) {
					fullEnum := resolveEnumDefMatchedType(info.enumDef, remaining)
					if fullEnum != nil {
						if remainingCovers(remaining, fullEnum) {
							coveredAll = true
						} else {
							remaining = subtractMatchedType(remaining, fullEnum)
						}
					}
				}
			} else if info.boolLit != nil {
				if *info.boolLit {
					coveredTrue = true
				} else {
					coveredFalse = true
				}
				if coveredTrue && coveredFalse {
					if remainingCovers(remaining, ast.ABoolType) {
						coveredAll = true
					} else {
						remaining = subtractMatchedType(remaining, ast.ABoolType)
					}
				}
			} else if info.matchedType != nil {
				if remainingCovers(remaining, info.matchedType) {
					coveredAll = true
				} else {
					remaining = subtractMatchedType(remaining, info.matchedType)
				}
			}
		}
	}

	if len(branchTypes) == 0 {
		return nil, nil, typeErr(first.GetToken(), "match requires at least one valid clause")
	}

	if !coveredAll {
		if err := checkMatchExhaustive(first.GetToken(), targetType, remaining, coveredTrue, coveredFalse, coveredEnumVariants, &coveredLists); err != nil {
			return nil, nil, err
		}
	}

	tail := make([]ast.Node, 1+len(loweredClauses))
	tail[0] = loweredTarget
	copy(tail[1:], loweredClauses)
	return rebuildListWithHead(form, first, tail), ast.CombineTypes(branchTypes...), nil
}

func remainingCovers(remaining, matched ast.TypeAsserter) bool {
	if remaining == nil || matched == nil {
		return false
	}
	return ast.IsAssignableTo(remaining, matched)
}

func checkMatchExhaustive(
	tok *tokens.Token,
	origTarget, remaining ast.TypeAsserter,
	coveredTrue, coveredFalse bool,
	coveredEnumVariants map[*ast.EnumDef]map[string]bool,
	coveredLists *listCoverageTracker,
) error {
	collectMissing := func(t ast.TypeAsserter) []string {
		switch v := t.(type) {
		case *ast.EnumType:
			vset := coveredEnumVariants[v.Def]
			var out []string
			for _, ev := range v.Def.Variants {
				if !vset[ev.Name] {
					out = append(out, ev.Name)
				}
			}
			return out
		case *ast.BoolType:
			var out []string
			if !coveredTrue {
				out = append(out, "true")
			}
			if !coveredFalse {
				out = append(out, "false")
			}
			return out
		case *ast.ListType:
			if coveredLists != nil && !coveredLists.isEmpty() {
				return coveredLists.missingPatterns()
			}
			return []string{ast.TypeName(v)}
		default:
			return []string{ast.TypeName(v)}
		}
	}

	switch origTarget.(type) {
	case *ast.EnumType, *ast.BoolType:
		if missing := collectMissing(remaining); len(missing) > 0 {
			return typeErr(tok, "non-exhaustive match on %s: missing %s", ast.TypeName(origTarget), strings.Join(missing, ", "))
		}
	case *ast.ListType:
		if coveredLists != nil {
			if missing := coveredLists.missingPatterns(); len(missing) > 0 {
				return typeErr(tok, "non-exhaustive match on %s: missing %s", ast.TypeName(origTarget), strings.Join(missing, ", "))
			}
		}
	case *ast.Union:
		var missing []string
		seenMissing := make(map[string]bool)
		addMissing := func(items []string) {
			for _, item := range items {
				if !seenMissing[item] {
					seenMissing[item] = true
					missing = append(missing, item)
				}
			}
		}
		if remU, ok := remaining.(*ast.Union); ok {
			for _, v := range remU.Variants {
				addMissing(collectMissing(v))
			}
		} else if remaining != nil {
			addMissing(collectMissing(remaining))
		}
		if len(missing) > 0 {
			return typeErr(tok, "non-exhaustive match on %s: missing %s", ast.TypeName(origTarget), strings.Join(missing, ", "))
		}
	default:
		return typeErr(tok, "non-exhaustive match on %s: add a catch-all '_' or binding clause", ast.TypeName(origTarget))
	}
	return nil
}

func checkPatternRec(pattern ast.Node, targetType ast.TypeAsserter, env *TypeEnv, seen map[string]bool) (patternMatchInfo, error) {
	switch p := pattern.(type) {
	// Wildcard `_`, module-qualified variant/type (`m/Red`, `m/User`, `m/Box`),
	// lowercase catch-all binding `val`, bare 0-payload enum variant (`Red`, `None`),
	// or bare Capitalized type symbol (`Nil`, `Symbol`, `Printable`, `MyType`, `Box`, `Color`).
	case *ast.Symbol:
		if p.Value == "_" {
			return patternMatchInfo{bindings: map[string]ast.TypeAsserter{}, exhaustive: true}, nil
		}
		// Module-qualified symbol (`m/Red`, `m/User`, `m/Box`, `m/Color`) must be checked
		// before lowercase catch-all binding because module aliases are lowercase.
		if b, isMod, err := ResolveModuleMemberBinding(p, env); isMod {
			if err != nil {
				return patternMatchInfo{}, err
			}
			if b.Kind == BindValue {
				switch d := b.Def.(type) {
				case *ast.EnumValue:
					if v := d.Def.Variant(d.Variant); v != nil && len(v.Payloads) == 0 && len(d.Args) == 0 {
						return checkEnumVariantPattern(p.GetToken(), d.Def, v, nil, targetType, env, seen)
					}
				case *ast.EnumConstructor:
					return checkEnumVariantPattern(p.GetToken(), d.Def, d.Variant, nil, targetType, env, seen)
				}
			}
			if b.Kind == BindNominalDef {
				def := b.Def.(*ast.NominalDef)
				matchedType, _, inferred := resolveNominalDefPatternTypes(def, targetType)
				return patternMatchInfo{bindings: map[string]ast.TypeAsserter{}, matchedType: matchedType, exhaustive: inferred}, nil
			}
			if b.Kind == BindEnumDef {
				def := b.Def.(*ast.EnumDef)
				matchedType := resolveEnumDefMatchedType(def, targetType)
				return patternMatchInfo{bindings: map[string]ast.TypeAsserter{}, matchedType: matchedType, exhaustive: matchedType != nil}, nil
			}
			patType, err := EvalTypeExpr(nil, p, env)
			if err != nil {
				return patternMatchInfo{}, err
			}
			return patternMatchInfo{bindings: map[string]ast.TypeAsserter{}, matchedType: patType, exhaustive: true}, nil
		}
		if ast.IsLowercaseIdent(p.Value) {
			if seen[p.Value] {
				return patternMatchInfo{}, typeErr(p.GetToken(), "duplicate binding '%s' in pattern", p.Value)
			}
			seen[p.Value] = true
			return patternMatchInfo{
				bindings:   map[string]ast.TypeAsserter{p.Value: targetType},
				exhaustive: true,
			}, nil
		}
		if enumDef, variant, isVar, err := resolveEnumVariantRef(p, env); isVar {
			if err != nil {
				return patternMatchInfo{}, err
			}
			return checkEnumVariantPattern(p.GetToken(), enumDef, variant, nil, targetType, env, seen)
		}
		if b, found := env.Get(p.Value); found && b.Kind == BindNominalDef {
			def := b.Def.(*ast.NominalDef)
			matchedType, _, inferred := resolveNominalDefPatternTypes(def, targetType)
			return patternMatchInfo{bindings: map[string]ast.TypeAsserter{}, matchedType: matchedType, exhaustive: inferred}, nil
		}
		if b, found := env.Get(p.Value); found && b.Kind == BindEnumDef {
			def := b.Def.(*ast.EnumDef)
			matchedType := resolveEnumDefMatchedType(def, targetType)
			return patternMatchInfo{bindings: map[string]ast.TypeAsserter{}, matchedType: matchedType, exhaustive: matchedType != nil}, nil
		}
		patType, err := EvalTypeExpr(nil, p, env)
		if err != nil {
			return patternMatchInfo{}, err
		}
		if tv, ok := patType.(*ast.TypeVar); ok {
			return patternMatchInfo{}, typeErr(p.GetToken(), "cannot match on erased type variable '%s'; match concrete variants first and use a lowercase catch-all binding", tv.Name)
		}
		return patternMatchInfo{bindings: map[string]ast.TypeAsserter{}, matchedType: patType, exhaustive: true}, nil

	// Quoted literal (`'sym`, `'..`, `'()`, `(quote ...)`), list destructure (`(list p1 p2 ..rest)`),
	// N-payload enum variant (`(Circle r)`, `(Rect w h)`, `(m/Circle r)`, `(Some x)`, `(Ok v)`, `(Err e)`),
	// or Type + sub-pattern (`(Int n)`, `(MyInt n)`, `(TestCase {:name n})`, `(Box b)`, `((Box Int) b)`, `(Printable p)`, `(m/User u)`).
	case *ast.List:
		if len(p.Value) < 1 {
			return patternMatchInfo{}, typeErr(nodeToken(p, nil), "invalid match pattern: empty list")
		}
		if isQuotePatternHead(p.Value[0]) {
			return checkQuotePattern(p, targetType)
		}
		if sym, ok := p.Value[0].(*ast.Symbol); ok && sym.Value == "list" {
			return checkListPattern(p, targetType, env, seen)
		}
		// 1. Payload-bearing enum variant pattern: `(Circle r)`, `(Rect w h)`, `(m/Circle r)`, `(Some x)`, `(Ok v)`.
		if enumDef, variant, isVar, err := resolveEnumVariantRef(p.Value[0], env); isVar {
			if err != nil {
				return patternMatchInfo{}, err
			}
			return checkEnumVariantPattern(nodeToken(p, nil), enumDef, variant, p.Value[1:], targetType, env, seen)
		}
		if len(p.Value) > 2 {
			return patternMatchInfo{}, typeErr(nodeToken(p, nil), "invalid match type pattern: expected (Type) or (Type binding)")
		}
		if sym, ok := p.Value[0].(*ast.Symbol); ok {
			if !strings.ContainsRune(sym.Value, '/') && ast.IsLowercaseIdent(sym.Value) {
				return patternMatchInfo{}, typeErr(sym.GetToken(), "cannot match on erased type variable '%s'; match concrete variants first and use a lowercase catch-all binding", sym.Value)
			}
		}
		// Bare generic nominal constructor pattern: `(Err e)`, `(Box b)`, `(m.Box b)`, `(Err {:kind k})`
		if b, found, err := resolveNamedBinding(p.Value[0], env); err != nil {
			return patternMatchInfo{}, err
		} else if found && b.Kind == BindNominalDef {
			def := b.Def.(*ast.NominalDef)
			matchedType, bindType, inferred := resolveNominalDefPatternTypes(def, targetType)
			if len(p.Value) == 1 {
				return patternMatchInfo{bindings: map[string]ast.TypeAsserter{}, matchedType: matchedType, exhaustive: inferred}, nil
			}
			if !inferred {
				if sym, ok := p.Value[1].(*ast.Symbol); ok && sym.Value == "_" {
					return patternMatchInfo{bindings: map[string]ast.TypeAsserter{}, matchedType: nil, exhaustive: false}, nil
				}
				return patternMatchInfo{}, typeErr(nodeToken(p, nil),
					"cannot infer type arguments for generic %s from %s; use an explicit type like ((%s ...) ...) or wildcard (%s _)",
					def.Name.Value, ast.TypeName(targetType), def.Name.Value, def.Name.Value)
			}
			sub, err := checkPatternRec(p.Value[1], bindType, env, seen)
			if err != nil {
				return patternMatchInfo{}, err
			}
			if sub.exhaustive {
				return patternMatchInfo{bindings: sub.bindings, matchedType: matchedType, exhaustive: true}, nil
			}
			return patternMatchInfo{bindings: sub.bindings, exhaustive: false}, nil
		} else if found && b.Kind == BindEnumDef {
			def := b.Def.(*ast.EnumDef)
			matchedType := resolveEnumDefMatchedType(def, targetType)
			if len(p.Value) == 1 {
				return patternMatchInfo{bindings: map[string]ast.TypeAsserter{}, matchedType: matchedType, exhaustive: matchedType != nil}, nil
			}
			if matchedType == nil {
				if sym, ok := p.Value[1].(*ast.Symbol); ok && sym.Value == "_" {
					return patternMatchInfo{bindings: map[string]ast.TypeAsserter{}, matchedType: nil, exhaustive: false}, nil
				}
				return patternMatchInfo{}, typeErr(nodeToken(p, nil),
					"cannot infer type arguments for generic %s from %s; use an explicit type like ((%s ...) ...) or wildcard (%s _)",
					def.Name.Value, ast.TypeName(targetType), def.Name.Value, def.Name.Value)
			}
			sub, err := checkPatternRec(p.Value[1], matchedType, env, seen)
			if err != nil {
				return patternMatchInfo{}, err
			}
			if sub.exhaustive {
				return patternMatchInfo{bindings: sub.bindings, matchedType: matchedType, exhaustive: true}, nil
			}
			return patternMatchInfo{bindings: sub.bindings, exhaustive: false}, nil
		}
		patType, err := EvalTypeExpr(nil, p.Value[0], env)
		if err != nil {
			return patternMatchInfo{}, err
		}
		if tv, ok := patType.(*ast.TypeVar); ok {
			return patternMatchInfo{}, typeErr(p.Value[0].GetToken(), "cannot match on erased type variable '%s'; match concrete variants first and use a lowercase catch-all binding", tv.Name)
		}
		bindType := patType
		if nt, ok := patType.(*ast.NominalType); ok && !nt.Def.IsStruct {
			bindType = nt.InstantiatedBody()
		} else if patType == ast.AListType || patType == ast.AVecType || patType == ast.AMapType {
			if narrowed := narrowContainerPattern(targetType, patType); narrowed != nil {
				bindType = narrowed
				patType = narrowed
			}
		}
		if len(p.Value) == 1 {
			return patternMatchInfo{bindings: map[string]ast.TypeAsserter{}, matchedType: patType, exhaustive: true}, nil
		}
		sub, err := checkPatternRec(p.Value[1], bindType, env, seen)
		if err != nil {
			return patternMatchInfo{}, err
		}
		if sub.exhaustive {
			return patternMatchInfo{bindings: sub.bindings, matchedType: patType, exhaustive: true}, nil
		}
		return patternMatchInfo{bindings: sub.bindings, exhaustive: false}, nil

	// Vector destructure: [a b], [[a b] {:x x}], [0 y]
	case *ast.Vector:
		elemTypes, fixedExact, err := resolveVectorPatternTypes(p, targetType)
		if err != nil {
			return patternMatchInfo{}, err
		}
		bindings := make(map[string]ast.TypeAsserter)
		allSubExh := true
		for i, elem := range p.Value {
			sub, err := checkPatternRec(elem, elemTypes[i], env, seen)
			if err != nil {
				return patternMatchInfo{}, err
			}
			if !sub.exhaustive {
				allSubExh = false
			}
			for k, v := range sub.bindings {
				bindings[k] = v
			}
		}
		exhaustive := fixedExact && allSubExh
		var matched ast.TypeAsserter
		if exhaustive {
			matched = targetType
		}
		return patternMatchInfo{bindings: bindings, matchedType: matched, exhaustive: exhaustive}, nil

	// Struct destructure: {:name n :age a}, {:code 0 :stdout s}, {:profile {:city c}}
	case *ast.Struct:
		fieldTypes, matchedStruct, coversTarget, err := resolveStructPatternFields(p, targetType)
		if err != nil {
			return patternMatchInfo{}, err
		}
		bindings := make(map[string]ast.TypeAsserter)
		allSubExh := true
		for _, k := range sortedStructKeys(p) {
			sub, err := checkPatternRec(p.Entries[k].Value, fieldTypes[k], env, seen)
			if err != nil {
				return patternMatchInfo{}, err
			}
			if !sub.exhaustive {
				allSubExh = false
			}
			for name, typ := range sub.bindings {
				bindings[name] = typ
			}
		}
		exhaustive := coversTarget && allSubExh
		var matched ast.TypeAsserter
		if allSubExh && matchedStruct != nil {
			matched = matchedStruct
		}
		return patternMatchInfo{bindings: bindings, matchedType: matched, exhaustive: exhaustive}, nil

	// Literal patterns
	case *ast.Number:
		b, err := checkLiteralPattern(p.GetToken(), ast.AIntType, targetType)
		return patternMatchInfo{bindings: b}, err
	case *ast.Float:
		b, err := checkLiteralPattern(p.GetToken(), ast.AFloatType, targetType)
		return patternMatchInfo{bindings: b}, err
	case *ast.String:
		b, err := checkLiteralPattern(p.GetToken(), ast.AStrType, targetType)
		return patternMatchInfo{bindings: b}, err
	case *ast.Boolean:
		b, err := checkLiteralPattern(p.GetToken(), ast.ABoolType, targetType)
		val := p.Value
		return patternMatchInfo{bindings: b, boolLit: &val}, err
	case *ast.Nil:
		b, err := checkLiteralPattern(p.GetToken(), ast.ANilType, targetType)
		return patternMatchInfo{bindings: b, matchedType: ast.ANilType, exhaustive: targetType == ast.ANilType}, err
	case *ast.Keyword:
		b, err := checkLiteralPattern(p.GetToken(), ast.AKeywordType, targetType)
		return patternMatchInfo{bindings: b}, err
	default:
		return patternMatchInfo{}, typeErr(pattern.GetToken(), "unsupported match pattern %T", pattern)
	}
}

func checkEnumVariantPattern(
	tok *tokens.Token,
	def *ast.EnumDef,
	variant *ast.EnumVariant,
	argPats []ast.Node,
	targetType ast.TypeAsserter,
	env *TypeEnv,
	seen map[string]bool,
) (patternMatchInfo, error) {
	if len(argPats) != len(variant.Payloads) {
		return patternMatchInfo{}, typeErr(tok, "enum variant %s.%s expects %d payload pattern(s), got %d",
			def.Name.Value, variant.Name, len(variant.Payloads), len(argPats))
	}

	payloadTypes, err := resolveEnumVariantPayloadTypes(tok, def, variant, targetType)
	if err != nil {
		return patternMatchInfo{}, err
	}

	bindings := make(map[string]ast.TypeAsserter)
	allSubExh := true
	for i, argPat := range argPats {
		if payloadTypes[i] == nil {
			if sym, ok := argPat.(*ast.Symbol); ok && sym.Value == "_" {
				continue
			}
			return patternMatchInfo{}, typeErr(nodeToken(argPat, tok),
				"cannot bind payload of %s.%s: target type %s has wildcard type parameter; use '_' or annotate the target type",
				def.Name.Value, variant.Name, ast.TypeName(targetType))
		}
		sub, err := checkPatternRec(argPat, payloadTypes[i], env, seen)
		if err != nil {
			return patternMatchInfo{}, err
		}
		if !sub.exhaustive {
			allSubExh = false
		}
		for k, v := range sub.bindings {
			bindings[k] = v
		}
	}

	return patternMatchInfo{
		bindings:    bindings,
		enumDef:     def,
		enumVariant: variant.Name,
		exhaustive:  allSubExh,
	}, nil
}

func resolveEnumVariantPayloadTypes(tok *tokens.Token, def *ast.EnumDef, variant *ast.EnumVariant, targetType ast.TypeAsserter) ([]ast.TypeAsserter, error) {
	if targetType == ast.ExpType {
		return def.WildcardType().InstantiatedPayloads(variant), nil
	}
	var matched []*ast.EnumType
	var collect func(t ast.TypeAsserter)
	collect = func(t ast.TypeAsserter) {
		switch v := t.(type) {
		case *ast.EnumType:
			if v.Def == def {
				matched = append(matched, v)
			}
		case *ast.Union:
			if v == ast.ExpType {
				return
			}
			for _, uvar := range v.Variants {
				collect(uvar)
			}
		}
	}
	collect(targetType)
	if len(matched) == 0 {
		return nil, typeErr(tok, "enum variant %s.%s cannot match target of type %s",
			def.Name.Value, variant.Name, ast.TypeName(targetType))
	}
	if len(variant.Payloads) == 0 {
		return nil, nil
	}
	n := len(variant.Payloads)
	perPos := make([][]ast.TypeAsserter, n)
	hasWildcard := make([]bool, n)
	for _, et := range matched {
		ps := et.InstantiatedPayloads(variant)
		for i := 0; i < n; i++ {
			if ps[i] == nil {
				hasWildcard[i] = true
			} else {
				perPos[i] = append(perPos[i], ps[i])
			}
		}
	}
	out := make([]ast.TypeAsserter, n)
	for i := 0; i < n; i++ {
		if hasWildcard[i] {
			out[i] = nil
		} else {
			out[i] = ast.CombineTypes(perPos[i]...)
		}
	}
	return out, nil
}

func resolveEnumDefMatchedType(def *ast.EnumDef, targetType ast.TypeAsserter) ast.TypeAsserter {
	var matched []ast.TypeAsserter
	var collect func(t ast.TypeAsserter)
	collect = func(t ast.TypeAsserter) {
		switch v := t.(type) {
		case *ast.EnumType:
			if v.Def == def {
				matched = append(matched, v)
			}
		case *ast.Union:
			if v == ast.ExpType {
				return
			}
			for _, uvar := range v.Variants {
				collect(uvar)
			}
		}
	}
	collect(targetType)
	if len(matched) == 0 {
		return nil
	}
	return ast.CombineTypes(matched...)
}

// narrowContainerPattern extracts concrete *ListType, *VecType/*VecLiteralType, or *MapType
// variants from targetType so `(List xs)`, `(Vec xs)`, or `(Map m)` on a union such as
// `(Union Int (Map Str Json))` binds `m : (Map Str Json)`.
func narrowContainerPattern(targetType, patType ast.TypeAsserter) ast.TypeAsserter {
	if targetType == nil || targetType == ast.ExpType {
		return nil
	}
	var matched []ast.TypeAsserter
	var collect func(t ast.TypeAsserter)
	collect = func(t ast.TypeAsserter) {
		switch v := t.(type) {
		case *ast.ListType:
			if patType == ast.AListType {
				matched = append(matched, v)
			}
		case *ast.VecType, *ast.VecLiteralType:
			if patType == ast.AVecType {
				matched = append(matched, v)
			}
		case *ast.MapType:
			if patType == ast.AMapType {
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
// for a bare generic nominal pattern such as `(Err e)` or `(Box b)` against targetType.
// When targetType does not constrain def's type arguments (e.g. an existential protocol),
// inferred is false and the caller must require either explicit type arguments or `_`.
func resolveNominalDefPatternTypes(def *ast.NominalDef, targetType ast.TypeAsserter) (matchedType ast.TypeAsserter, bindType ast.TypeAsserter, inferred bool) {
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
		return nil, nil, false
	}

	matchedAsserters := make([]ast.TypeAsserter, len(matched))
	for i, m := range matched {
		matchedAsserters[i] = m
	}
	matchedType = ast.CombineTypes(matchedAsserters...)
	if def.IsStruct {
		return matchedType, matchedType, true
	}
	bodies := make([]ast.TypeAsserter, len(matched))
	for i, m := range matched {
		bodies[i] = m.InstantiatedBody()
	}
	return matchedType, ast.CombineTypes(bodies...), true
}

// subtractMatchedType removes a matched concrete variant from a Union target so
// subsequent catch-all bindings receive the narrowed residual type (e.g. `(Union Nil a)` minus `Nil` -> `a`).
func subtractMatchedType(remaining, matched ast.TypeAsserter) ast.TypeAsserter {
	if remaining == nil || matched == nil || remaining == ast.ExpType {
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
	if targetType == ast.ExpType {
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

func resolveVectorPatternTypes(vec *ast.Vector, targetType ast.TypeAsserter) ([]ast.TypeAsserter, bool, error) {
	n := len(vec.Value)
	if targetType == ast.ExpType {
		res := make([]ast.TypeAsserter, n)
		for i := range res {
			res[i] = ast.ExpType
		}
		return res, false, nil
	}
	switch t := targetType.(type) {
	case *ast.VecLiteralType:
		if len(t.ElementType) != n {
			return nil, false, typeErr(vec.GetToken(), "vector pattern has %d elements, but target tuple has %d", n, len(t.ElementType))
		}
		return t.ElementType, true, nil
	case *ast.VecType:
		elem := t.ElementType
		if elem == nil {
			elem = ast.ExpType
		}
		res := make([]ast.TypeAsserter, n)
		for i := range res {
			res[i] = elem
		}
		return res, false, nil
	case *ast.Union:
		var perPos [][]ast.TypeAsserter
		exactMatches := 0
		for _, v := range t.Variants {
			sub, subExact, err := resolveVectorPatternTypes(vec, v)
			if err == nil {
				if subExact {
					exactMatches++
				}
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
			return res, exactMatches == len(t.Variants), nil
		}
		return nil, false, typeErr(vec.GetToken(), "vector pattern cannot match type %s", ast.TypeName(targetType))
	default:
		return nil, false, typeErr(vec.GetToken(), "vector pattern cannot match type %s", ast.TypeName(targetType))
	}
}
