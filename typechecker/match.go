package typechecker

import (
	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

func (c *Checker) checkMatch(first ast.Node, rest *ast.List, env *TypeEnv) (ast.TypeAsserter, error) {
	if len(rest.Value) < 2 {
		return nil, typeErr(first.GetToken(), "match requires a target expression and at least one clause")
	}

	targetType, err := c.Check(ast.Car(rest), env)
	if err != nil {
		return nil, err
	}

	clauses := ast.Cdr(rest)
	var branchTypes []ast.TypeAsserter

	for _, clause := range clauses.Value {
		clauseList, ok := clause.(*ast.List)
		if !ok || len(clauseList.Value) < 2 {
			return nil, typeErr(clause.GetToken(), "match clause must have a pattern and a body")
		}
		pattern := ast.Car(clauseList)
		body := ast.Cdr(clauseList)

		bindings, err := checkPattern(pattern, targetType, env)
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
		bt, err := c.Check(bodyWithDo, clauseEnv)
		if err != nil {
			return nil, err
		}
		branchTypes = append(branchTypes, bt)
	}

	if len(branchTypes) == 0 {
		return nil, typeErr(first.GetToken(), "match requires at least one valid clause")
	}
	return ast.CombineTypes(branchTypes...), nil
}

func checkPattern(pattern ast.Node, targetType ast.TypeAsserter, env *TypeEnv) (map[string]ast.TypeAsserter, error) {
	switch p := pattern.(type) {
	// Bare type symbol: Nil, Keyword, Vec, Struct, Printable, MyType
	case *ast.Symbol:
		if _, err := EvalTypeExpr(nil, p, env); err != nil {
			return nil, err
		}
		return map[string]ast.TypeAsserter{}, nil

	// Type + binding: (Int n), (Err e), (StdOut out), (List xs), (Printable p)
	case *ast.List:
		if len(p.Value) < 1 || len(p.Value) > 2 {
			return nil, typeErr(p.GetToken(), "invalid match type pattern: expected (Type) or (Type binding)")
		}
		patType, err := EvalTypeExpr(nil, p.Value[0], env)
		if err != nil {
			return nil, err
		}
		bindings := map[string]ast.TypeAsserter{}
		if len(p.Value) == 2 {
			bindSym, ok := p.Value[1].(*ast.Symbol)
			if !ok {
				return nil, typeErr(p.Value[1].GetToken(), "expected a binding symbol in match pattern, got %T", p.Value[1])
			}
			bindings[bindSym.Value] = patType
		}
		return bindings, nil

	// Vector destructure: [a b]
	case *ast.Vector:
		elemTypes, err := resolveVectorPatternTypes(p, targetType)
		if err != nil {
			return nil, err
		}
		bindings := make(map[string]ast.TypeAsserter, len(p.Value))
		for i, elem := range p.Value {
			sym, ok := elem.(*ast.Symbol)
			if !ok {
				return nil, typeErr(elem.GetToken(), "expected a binding symbol in vector match pattern, got %T", elem)
			}
			bindings[sym.Value] = elemTypes[i]
		}
		return bindings, nil

	// Literal patterns
	case *ast.Number:
		return checkLiteralPattern(p.GetToken(), ast.AIntType, targetType)
	case *ast.String:
		return checkLiteralPattern(p.GetToken(), ast.AStrType, targetType)
	case *ast.Keyword:
		return checkLiteralPattern(p.GetToken(), ast.AKeywordType, targetType)
	case *ast.Boolean:
		return checkLiteralPattern(p.GetToken(), ast.ABoolType, targetType)
	case *ast.Nil:
		return checkLiteralPattern(p.GetToken(), ast.ANilType, targetType)
	default:
		return nil, typeErr(pattern.GetToken(), "unsupported match pattern %T", pattern)
	}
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
	if ast.IsAssignableTo(litType, targetType, false) || ast.IsAssignableTo(targetType, litType, false) {
		return true
	}
	if u, ok := targetType.(*ast.Union); ok {
		for _, v := range u.Variants {
			if isLiteralCompatibleWithTarget(litType, v) {
				return true
			}
		}
	}
	if ct, ok := targetType.(*ast.CustomType); ok {
		return isLiteralCompatibleWithTarget(litType, ct.Def)
	}
	return false
}

func resolveVectorPatternTypes(vec *ast.Vector, targetType ast.TypeAsserter) ([]ast.TypeAsserter, error) {
	n := len(vec.Value)
	if targetType == ast.ExpType {
		res := make([]ast.TypeAsserter, n)
		for i := range res {
			res[i] = ast.ExpType
		}
		return res, nil
	}
	if ct, ok := targetType.(*ast.CustomType); ok {
		return resolveVectorPatternTypes(vec, ct.Def)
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
