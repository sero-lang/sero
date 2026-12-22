package evaluator

import (
	"fmt"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/typechecker"
)

// matchPattern tests runtime value against a match pattern (literals, wildcards `_`,
// catch-all lowercase bindings, vector destructuring, bare/typed nominal or protocol
// patterns). Nominal `type` wrappers unwrap one layer; nominal `struct` binds directly.
// Returns the extracted variable bindings and whether the pattern matched.
func matchPattern(value ast.Node, pattern ast.Node, env *ast.Environment) (map[string]ast.Node, bool) {
	switch p := pattern.(type) {

	// Wildcard `_`, module-qualified variant/type (`m/Red`, `m/User`, `m/Box`),
	// lowercase catch-all binding `val`, bare 0-payload enum variant (`Red`, `None`),
	// or bare Capitalized type symbol (`Int`, `Str`, `Nil`, `MyType`, `Box`, `Printable`).
	case *ast.Symbol:
		if p.Value == "_" {
			return map[string]ast.Node{}, true
		}
		switch p.Value {
		case "Vec":
			_, ok := value.(*ast.Vector)
			return map[string]ast.Node{}, ok
		case "List":
			_, ok := value.(*ast.List)
			return map[string]ast.Node{}, ok
		case "Map":
			_, ok := value.(*ast.Map)
			return map[string]ast.Node{}, ok
		}
		if raw, isMod, err := resolveRuntimeModuleMember(p, env); isMod {
			if err != nil {
				return nil, false
			}
			switch d := raw.(type) {
			case *ast.EnumValue:
				v := d.Def.Variant(d.Variant)
				if v != nil && len(v.Payloads) == 0 && len(d.Args) == 0 {
					if ev, isEV := value.(*ast.EnumValue); isEV && ev.Def == d.Def && ev.Variant == d.Variant && len(ev.Args) == 0 {
						return map[string]ast.Node{}, true
					}
					return nil, false
				}
			case *ast.NominalDef:
				if nv, isNV := value.(*ast.NominalValue); isNV && nv.Def == d {
					return map[string]ast.Node{}, true
				}
				return nil, false
			case *ast.EnumDef:
				if ev, isEV := value.(*ast.EnumValue); isEV && ev.Def == d {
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
		if ast.IsLowercaseIdent(p.Value) {
			return map[string]ast.Node{p.Value: value}, true
		}
		if raw, ok := env.Get(p.Value); ok {
			switch d := raw.(type) {
			case *ast.EnumValue:
				v := d.Def.Variant(d.Variant)
				if v != nil && len(v.Payloads) == 0 && len(d.Args) == 0 {
					if ev, isEV := value.(*ast.EnumValue); isEV && ev.Def == d.Def && ev.Variant == d.Variant && len(ev.Args) == 0 {
						return map[string]ast.Node{}, true
					}
					return nil, false
				}
			case *ast.NominalDef:
				if nv, isNV := value.(*ast.NominalValue); isNV && nv.Def == d {
					return map[string]ast.Node{}, true
				}
				return nil, false
			case *ast.EnumDef:
				if ev, isEV := value.(*ast.EnumValue); isEV && ev.Def == d {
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

	// Quoted literal (`'sym`, `'..`, `'()`, `(quote ...)`), list destructure (`(list p1 p2 ..rest)`),
	// N-payload enum variant (`(Circle r)`, `(Rect w h)`, `(m/Circle r)`, `(Some x)`),
	// or Type + binding: (Int num), (MyInt n), (User u), (Box b), ((Box Int) b), (Printable p), (m/User u).
	case *ast.List:
		if len(p.Value) < 1 {
			return nil, false
		}
		if isRuntimeQuotePatternHead(p.Value[0]) {
			return matchQuotePattern(value, p)
		}
		if sym, ok := p.Value[0].(*ast.Symbol); ok {
			switch sym.Value {
			case "list":
				return matchListPattern(value, p, env)
			case "Vec":
				if _, isVec := value.(*ast.Vector); !isVec {
					return nil, false
				}
				if len(p.Value) < 2 {
					return map[string]ast.Node{}, true
				}
				return matchPattern(value, p.Value[1], env)
			case "List":
				if _, isList := value.(*ast.List); !isList {
					return nil, false
				}
				if len(p.Value) < 2 {
					return map[string]ast.Node{}, true
				}
				return matchPattern(value, p.Value[1], env)
			case "Map":
				if _, isMap := value.(*ast.Map); !isMap {
					return nil, false
				}
				if len(p.Value) < 2 {
					return map[string]ast.Node{}, true
				}
				return matchPattern(value, p.Value[1], env)
			}
		}
		if def, variant, ok := resolveRuntimeEnumVariantPattern(p.Value[0], env); ok {
			ev, isEV := value.(*ast.EnumValue)
			if !isEV || ev.Def != def || ev.Variant != variant.Name || len(ev.Args) != len(p.Value)-1 {
				return nil, false
			}
			bindings := map[string]ast.Node{}
			for i, argPat := range p.Value[1:] {
				sub, matched := matchPattern(ev.Args[i], argPat, env)
				if !matched {
					return nil, false
				}
				for k, v := range sub {
					bindings[k] = v
				}
			}
			return bindings, true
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
			if def, isDef := raw.(*ast.EnumDef); isDef {
				ev, isEV := value.(*ast.EnumValue)
				if !isEV || ev.Def != def {
					return nil, false
				}
				if len(p.Value) < 2 {
					return map[string]ast.Node{}, true
				}
				return matchPattern(ev, p.Value[1], env)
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

	case *ast.Float:
		if fl, ok := value.(*ast.Float); ok {
			if fl.Value == p.Value {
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
func evalMatch(args []ast.Node, env *ast.Environment, tc *TaskCtx, tail bool) (ast.Node, error) {
	if len(args) < 2 {
		panic("match requires at least 2 arguments")
	}

	toMatch, err := evalRuntime(args[0], env, nil, tc, false)
	if err != nil {
		return nil, err
	}

	for _, clause := range args[1:] {
		clauseList, ok := clause.(*ast.List)
		if !ok || len(clauseList.Value) == 0 {
			continue
		}
		pattern := clauseList.Value[0]
		body := clauseList.Value[1:]

		if bindings, ok := matchPattern(toMatch, pattern, env); ok {
			immutable := !exprSliceMutatesEnv(body)
			if len(bindings) == 0 && immutable {
				return evalDo(body, env, nil, tc, tail)
			}
			newEnv := ast.ExtendEnvironmentWithCap(env, len(bindings))
			for k, v := range bindings {
				newEnv.SetUnshared(k, v)
			}
			if immutable {
				newEnv.FreezeUnshared()
			}
			return evalDo(body, newEnv, nil, tc, tail)
		}
	}

	panic(fmt.Sprintf("No match found for %s", toMatch.String()))
}

func resolveRuntimeEnumVariantPattern(node ast.Node, env *ast.Environment) (*ast.EnumDef, *ast.EnumVariant, bool) {
	if raw, found, err := resolveRuntimeNamed(node, env); err == nil && found {
		switch d := raw.(type) {
		case *ast.EnumValue:
			v := d.Def.Variant(d.Variant)
			if v != nil && len(v.Payloads) == 0 && len(d.Args) == 0 {
				return d.Def, v, true
			}
		case *ast.EnumConstructor:
			return d.Def, d.Variant, true
		}
	}
	return nil, nil, false
}

func isRuntimeQuotePatternHead(node ast.Node) bool {
	if _, ok := node.(*ast.Quote); ok {
		return true
	}
	sym, ok := node.(*ast.Symbol)
	return ok && sym.Value == "quote"
}

func matchQuotePattern(value ast.Node, p *ast.List) (map[string]ast.Node, bool) {
	if len(p.Value) != 2 {
		return nil, false
	}
	switch q := p.Value[1].(type) {
	case *ast.Symbol:
		if sym, ok := value.(*ast.Symbol); ok && sym.Value == q.Value {
			return map[string]ast.Node{}, true
		}
	case *ast.Spread:
		if _, ok := value.(*ast.Spread); ok {
			return map[string]ast.Node{}, true
		}
	case *ast.List:
		if len(q.Value) == 0 {
			if l, ok := value.(*ast.List); ok && len(l.Value) == 0 {
				return map[string]ast.Node{}, true
			}
		}
	}
	return nil, false
}

func matchListPattern(value ast.Node, p *ast.List, env *ast.Environment) (map[string]ast.Node, bool) {
	list, ok := value.(*ast.List)
	if !ok {
		return nil, false
	}
	prefixPats := make([]ast.Node, 0, len(p.Value)-1)
	var restSym *ast.Symbol
	hasSpread := false
	for i := 1; i < len(p.Value); i++ {
		if _, isSpread := p.Value[i].(*ast.Spread); isSpread {
			if i+2 != len(p.Value) {
				return nil, false
			}
			sym, isSym := p.Value[i+1].(*ast.Symbol)
			if !isSym {
				return nil, false
			}
			restSym = sym
			hasSpread = true
			break
		}
		prefixPats = append(prefixPats, p.Value[i])
	}
	if hasSpread {
		if len(list.Value) < len(prefixPats) {
			return nil, false
		}
	} else if len(list.Value) != len(prefixPats) {
		return nil, false
	}

	bindings := map[string]ast.Node{}
	for i, elemPat := range prefixPats {
		sub, matched := matchPattern(list.Value[i], elemPat, env)
		if !matched {
			return nil, false
		}
		for k, v := range sub {
			bindings[k] = v
		}
	}
	if hasSpread && restSym.Value != "_" {
		tailType := list.Type
		if tailType == nil {
			tailType = ast.AListType
		}
		tailLen := len(list.Value) - len(prefixPats)
		tailElems := make([]ast.Node, tailLen)
		copy(tailElems, list.Value[len(prefixPats):])
		bindings[restSym.Value] = &ast.List{Value: tailElems, Type: tailType}
	}
	return bindings, true
}
