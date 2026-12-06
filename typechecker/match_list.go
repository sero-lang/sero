package typechecker

import (
	"strings"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

// listPatternCoverage records the length coverage contributed by a single
// `(list ...)` or `'()` pattern whose prefix sub-patterns are all exhaustive
// over the target list's element type.
type listPatternCoverage struct {
	length   int
	isSpread bool
}

// listCoverageTracker aggregates exact-length and trailing-spread coverage
// across clauses of a single `match` expression.
type listCoverageTracker struct {
	exact     map[int]bool
	minSpread int
}

func newListCoverageTracker() listCoverageTracker {
	return listCoverageTracker{minSpread: -1}
}

func (t *listCoverageTracker) record(cov *listPatternCoverage) {
	if cov == nil {
		return
	}
	if cov.isSpread {
		if t.minSpread < 0 || cov.length < t.minSpread {
			t.minSpread = cov.length
		}
		return
	}
	if t.exact == nil {
		t.exact = make(map[int]bool)
	}
	t.exact[cov.length] = true
}

func (t *listCoverageTracker) isEmpty() bool {
	return len(t.exact) == 0 && t.minSpread < 0
}

func (t *listCoverageTracker) isExhaustive() bool {
	if t.minSpread < 0 {
		return false
	}
	for i := 0; i < t.minSpread; i++ {
		if !t.exact[i] {
			return false
		}
	}
	return true
}

func (t *listCoverageTracker) missingPatterns() []string {
	if t.isExhaustive() {
		return nil
	}
	var out []string
	if t.minSpread > 0 {
		for i := 0; i < t.minSpread; i++ {
			if !t.exact[i] {
				out = append(out, formatListWildcard(i, false))
			}
		}
		return out
	}
	maxExact := -1
	for k := range t.exact {
		if k > maxExact {
			maxExact = k
		}
	}
	if maxExact < 0 {
		return []string{"(list)", "(list _ .._)"}
	}
	for i := 0; i <= maxExact; i++ {
		if !t.exact[i] {
			out = append(out, formatListWildcard(i, false))
		}
	}
	out = append(out, formatListWildcard(maxExact+1, true))
	return out
}

func formatListWildcard(prefixCount int, spread bool) string {
	if prefixCount == 0 && !spread {
		return "(list)"
	}
	parts := make([]string, 0, prefixCount+2)
	parts = append(parts, "list")
	for i := 0; i < prefixCount; i++ {
		parts = append(parts, "_")
	}
	if spread {
		parts = append(parts, ".._")
	}
	return "(" + strings.Join(parts, " ") + ")"
}

// isQuotePatternHead reports whether node begins a shorthand `'x` or longhand `(quote x)` pattern.
func isQuotePatternHead(node ast.Node) bool {
	if _, ok := node.(*ast.Quote); ok {
		return true
	}
	sym, ok := node.(*ast.Symbol)
	return ok && sym.Value == "quote"
}

// checkQuotePattern validates `'sym`, `'..`, `'()`, and their `(quote ...)` longhand forms.
func checkQuotePattern(p *ast.List, targetType ast.TypeAsserter) (patternMatchInfo, error) {
	tok := nodeToken(p, nil)
	if len(p.Value) != 2 {
		return patternMatchInfo{}, typeErr(tok, "invalid quote pattern: expected a single quoted symbol, '..', or '()")
	}
	switch q := p.Value[1].(type) {
	case *ast.Symbol:
		b, err := checkLiteralPattern(tok, ast.ASymbolType, targetType)
		return patternMatchInfo{bindings: b}, err
	case *ast.Spread:
		if !isSpreadCompatibleWithTarget(targetType) {
			return patternMatchInfo{}, typeErr(tok, "match literal '..' cannot match target of type %s", ast.TypeName(targetType))
		}
		return patternMatchInfo{bindings: map[string]ast.TypeAsserter{}}, nil
	case *ast.List:
		if len(q.Value) == 0 {
			if _, _, _, _, err := resolveListPatternTypes(tok, targetType); err != nil {
				return patternMatchInfo{}, err
			}
			return patternMatchInfo{
				bindings: map[string]ast.TypeAsserter{},
				listCov:  &listPatternCoverage{length: 0, isSpread: false},
			}, nil
		}
		return patternMatchInfo{}, typeErr(tok, "quoted list patterns are not supported; use (list ...)")
	default:
		return patternMatchInfo{}, typeErr(tok, "unsupported quote pattern: expected a quoted symbol, '..', or '()")
	}
}

func isSpreadCompatibleWithTarget(targetType ast.TypeAsserter) bool {
	if targetType == ast.AAnyType || targetType == ast.ExpType {
		return true
	}
	if u, ok := targetType.(*ast.Union); ok {
		for _, v := range u.Variants {
			if isSpreadCompatibleWithTarget(v) {
				return true
			}
		}
	}
	return false
}

// checkListPattern validates `(list p1 p2 ... [..rest])` against targetType.
// Spread `..` is strictly trailing and accepts only a lowercase binding symbol or `_`.
func checkListPattern(p *ast.List, targetType ast.TypeAsserter, env *TypeEnv, seen map[string]bool) (patternMatchInfo, error) {
	tok := nodeToken(p, nil)
	prefixPats := make([]ast.Node, 0, len(p.Value)-1)
	var restSym *ast.Symbol
	hasSpread := false

	for i := 1; i < len(p.Value); i++ {
		if spread, isSpread := p.Value[i].(*ast.Spread); isSpread {
			if i+1 >= len(p.Value) {
				return patternMatchInfo{}, typeErr(spread.GetToken(), "expected a binding name or '_' after '..'")
			}
			if i+2 != len(p.Value) {
				return patternMatchInfo{}, typeErr(spread.GetToken(), "spread pattern '..' must be the last element in list pattern")
			}
			sym, isSym := p.Value[i+1].(*ast.Symbol)
			if !isSym || (sym.Value != "_" && (strings.ContainsRune(sym.Value, '/') || !ast.IsLowercaseIdent(sym.Value))) {
				return patternMatchInfo{}, typeErr(nodeToken(p.Value[i+1], spread.GetToken()), "spread pattern '..' requires a lowercase binding name or '_'")
			}
			restSym = sym
			hasSpread = true
			break
		}
		prefixPats = append(prefixPats, p.Value[i])
	}

	elemType, restType, matchedList, coversTarget, err := resolveListPatternTypes(tok, targetType)
	if err != nil {
		return patternMatchInfo{}, err
	}

	bindings := make(map[string]ast.TypeAsserter)
	allSubExh := true
	for _, elemPat := range prefixPats {
		sub, err := checkPatternRec(elemPat, elemType, env, seen)
		if err != nil {
			return patternMatchInfo{}, err
		}
		if !patternCoversType(sub, elemType) {
			allSubExh = false
		}
		for k, v := range sub.bindings {
			bindings[k] = v
		}
	}

	if hasSpread && restSym.Value != "_" {
		if seen[restSym.Value] {
			return patternMatchInfo{}, typeErr(restSym.GetToken(), "duplicate binding '%s' in pattern", restSym.Value)
		}
		seen[restSym.Value] = true
		bindings[restSym.Value] = restType
	}

	if allSubExh && hasSpread && len(prefixPats) == 0 {
		return patternMatchInfo{
			bindings:    bindings,
			matchedType: matchedList,
			exhaustive:  coversTarget,
		}, nil
	}

	var cov *listPatternCoverage
	if allSubExh {
		cov = &listPatternCoverage{length: len(prefixPats), isSpread: hasSpread}
	}
	return patternMatchInfo{
		bindings: bindings,
		listCov:  cov,
	}, nil
}

// patternCoversType reports whether a single sub-pattern irrefutably matches every
// value of targetType (not merely one variant of a union or enum).
func patternCoversType(info patternMatchInfo, targetType ast.TypeAsserter) bool {
	if !info.exhaustive {
		return false
	}
	if info.listCov != nil {
		return false
	}
	if info.enumDef != nil {
		if len(info.enumDef.Variants) != 1 {
			return false
		}
		full := resolveEnumDefMatchedType(info.enumDef, targetType)
		return full != nil && remainingCovers(targetType, full)
	}
	if info.boolLit != nil {
		return false
	}
	if info.matchedType != nil {
		return remainingCovers(targetType, info.matchedType)
	}
	return true
}

func resolveListPatternTypes(tok *tokens.Token, targetType ast.TypeAsserter) (elemType, restType, matchedList ast.TypeAsserter, coversTarget bool, err error) {
	if targetType == ast.AAnyType {
		return ast.AAnyType, &ast.ListType{Token: tok, ElementType: ast.AAnyType}, nil, false, nil
	}
	if targetType == ast.ExpType {
		return ast.ExpType, ast.AListType, nil, false, nil
	}
	switch t := targetType.(type) {
	case *ast.ListType:
		elem := t.ElementType
		rest := ast.TypeAsserter(t)
		if elem == nil {
			elem = ast.ExpType
			rest = ast.AListType
		}
		return elem, rest, t, true, nil
	case *ast.Union:
		var elems, rests, matched []ast.TypeAsserter
		coveredCount := 0
		for _, v := range t.Variants {
			se, sr, sm, sc, subErr := resolveListPatternTypes(tok, v)
			if subErr == nil {
				elems = append(elems, se)
				rests = append(rests, sr)
				if sm != nil {
					matched = append(matched, sm)
				}
				if sc {
					coveredCount++
				}
			}
		}
		if len(elems) == 0 {
			return nil, nil, nil, false, typeErr(tok, "list pattern cannot match type %s", ast.TypeName(targetType))
		}
		var combinedMatched ast.TypeAsserter
		if len(matched) > 0 {
			combinedMatched = ast.CombineTypes(matched...)
		}
		return ast.CombineTypes(elems...), ast.CombineTypes(rests...), combinedMatched, coveredCount == len(t.Variants), nil
	default:
		return nil, nil, nil, false, typeErr(tok, "list pattern cannot match type %s", ast.TypeName(targetType))
	}
}

func resolveListMatchedType(targetType ast.TypeAsserter) ast.TypeAsserter {
	return narrowContainerPattern(targetType, true)
}
