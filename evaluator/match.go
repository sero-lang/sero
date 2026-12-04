package evaluator

import (
	"fmt"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
	"github.com/sero-lang/lm/typechecker"
)

// matchPattern tests runtime value against a match pattern (literals, wildcards `_`,
// catch-all lowercase bindings, vector destructuring, bare/typed nominal or protocol
// patterns). Nominal `type` wrappers unwrap one layer; nominal `struct` binds directly.
// Returns the extracted variable bindings and whether the pattern matched.
func matchPattern(value ast.Node, pattern ast.Node, env *ast.Environment) (map[string]ast.Node, bool) {
	switch p := pattern.(type) {

	// Wildcard `_`, lowercase catch-all binding `val`, or bare Capitalized type symbol (`Int`, `Str`, `Nil`, `MyType`, `Err`, `Box`, `Printable`)
	case *ast.Symbol:
		if p.Value == "_" {
			return map[string]ast.Node{}, true
		}
		if ast.IsLowercaseIdent(p.Value) {
			return map[string]ast.Node{p.Value: value}, true
		}
		if raw, ok := env.Get(p.Value); ok {
			if def, isDef := raw.(*ast.NominalDef); isDef {
				if nv, isNV := value.(*ast.NominalValue); isNV && nv.Def == def {
					return map[string]ast.Node{}, true
				}
				return nil, false
			}
		}
		typeAsserter, err := typechecker.EvalTypeExpr(nil, p, typechecker.FromEnvDirect(env))
		if err != nil {
			return nil, false
		}
		if ast.MatchesValue(typeAsserter, value) {
			return map[string]ast.Node{}, true
		}
		return nil, false

	// Type + binding: (Int num), (MyInt n), (Err e), (User u), (Box b), ((Box Int) b), (Printable p), (m.User u), or bare m.User
	case *ast.List:
		if len(p.Value) < 1 {
			return nil, false
		}
		if raw, isMod, err := resolveRuntimeNamed(p, env); err == nil && isMod {
			if def, isDef := raw.(*ast.NominalDef); isDef {
				if nv, isNV := value.(*ast.NominalValue); isNV && nv.Def == def {
					return map[string]ast.Node{}, true
				}
				return nil, false
			}
			typeAsserter, err := typechecker.EvalTypeExpr(nil, p, typechecker.FromEnvDirect(env))
			if err != nil {
				return nil, false
			}
			if ast.MatchesValue(typeAsserter, value) {
				return map[string]ast.Node{}, true
			}
			return nil, false
		}
		if raw, exists, err := resolveRuntimeNamed(p.Value[0], env); err == nil && exists {
			if def, isDef := raw.(*ast.NominalDef); isDef {
				nv, isNV := value.(*ast.NominalValue)
				if !isNV || nv.Def != def {
					return nil, false
				}
				if len(p.Value) < 2 {
					return map[string]ast.Node{}, true
				}
				inner := ast.Node(nv)
				if !def.IsStruct {
					inner = nv.Value
				}
				return matchPattern(inner, p.Value[1], env)
			}
		}
		typeAsserter, err := typechecker.EvalTypeExpr(nil, p.Value[0], typechecker.FromEnvDirect(env))
		if err != nil {
			return nil, false
		}
		if ast.MatchesValue(typeAsserter, value) {
			if len(p.Value) < 2 {
				return map[string]ast.Node{}, true
			}
			inner := value
			if nt, isNT := typeAsserter.(*ast.NominalType); isNT && !nt.Def.IsStruct {
				if nv, isNV := value.(*ast.NominalValue); isNV {
					inner = nv.Value
				}
			}
			return matchPattern(inner, p.Value[1], env)
		}
		return nil, false

	// Vector destructure: [x y], [[a b] {:x x}], [0 y]
	case *ast.Vector:
		vec, ok := value.(*ast.Vector)
		if !ok || len(vec.Value) != len(p.Value) {
			return nil, false
		}
		bindings := map[string]ast.Node{}
		for i, elem := range p.Value {
			sub, matched := matchPattern(vec.Value[i], elem, env)
			if !matched {
				return nil, false
			}
			for k, v := range sub {
				bindings[k] = v
			}
		}
		return bindings, true

	// Struct destructure: {:name n :age a}, {:code 0 :stdout s}, {:profile {:city c}}
	case *ast.Struct:
		s := unwrapRuntimeStruct(value)
		if s == nil {
			return nil, false
		}
		bindings := map[string]ast.Node{}
		for k, fieldPat := range p.Entries {
			entry, exists := s.Entries[k]
			if !exists {
				return nil, false
			}
			sub, matched := matchPattern(entry.Value, fieldPat.Value, env)
			if !matched {
				return nil, false
			}
			for name, val := range sub {
				bindings[name] = val
			}
		}
		return bindings, true

	// Literal match: 1, "hello", :keyword, true/false
	case *ast.Number:
		if num, ok := value.(*ast.Number); ok {
			if num.Value == p.Value {
				return map[string]ast.Node{}, true
			}
		}
		return nil, false

	case *ast.String:
		if str, ok := value.(*ast.String); ok {
			if str.Value == p.Value {
				return map[string]ast.Node{}, true
			}
		}
		return nil, false

	case *ast.Boolean:
		if b, ok := value.(*ast.Boolean); ok {
			if b.Value == p.Value {
				return map[string]ast.Node{}, true
			}
		}
		return nil, false

	case *ast.Nil:
		if _, ok := value.(*ast.Nil); ok {
			return map[string]ast.Node{}, true
		}
		return nil, false

	case *ast.Keyword:
		if kw, ok := value.(*ast.Keyword); ok {
			if kw.Value == p.Value {
				return map[string]ast.Node{}, true
			}
		}
		return nil, false
	}

	return nil, false
}

// evalMatch evaluates the target once and tests clauses in order, running the first
// matching clause body in a child environment wrapped in `(do ...)`.
// Invariant: panics (rather than returning an error) if fewer than 2 arguments are
// supplied or if no clause matches at runtime.
func evalMatch(l *ast.List, env *ast.Environment) (ast.Node, error) {
	if len(l.Value) < 2 {
		panic("match requires at least 2 arguments")
	}

	toMatch, err := evalRuntime(ast.Car(l), env, nil)
	if err != nil {
		return nil, err
	}

	clauses := ast.Cdr(l)
	for _, clause := range clauses.Value {
		clauseList, ok := clause.(*ast.List)
		if !ok {
			continue
		}
		pattern := ast.Car(clauseList)
		body := ast.Cdr(clauseList)

		if bindings, ok := matchPattern(toMatch, pattern, env); ok {
			newEnv := ast.ExtendEnvironment(env)
			for k, v := range bindings {
				newEnv.Set(k, v)
			}
			// Wrap body in do block
			bodyWithDo := ast.Cons(
				&ast.Symbol{
					Value: "do",
					Token: &tokens.Token{Literal: "do"},
					Type:  ast.ASymbolType,
				},
				body)
			return evalRuntime(bodyWithDo, newEnv, nil)
		}
	}

	panic(fmt.Sprintf("No match found for %s", toMatch.String()))
}
