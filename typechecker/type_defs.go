package typechecker

import (
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

// parseTypeDefHeader validates the common header of `struct`, `type`, and `alias`:
//
//	(kw Name Body)
//	(kw Name [t1 t2 ...] Body)
func parseTypeDefHeader(kw string, first ast.Node, rest *ast.List, env *TypeEnv) (nameSym *ast.Symbol, typeParams []string, bodyNode ast.Node, err error) {
	if len(rest.Value) < 2 || len(rest.Value) > 3 {
		return nil, nil, nil, typeErr(first.GetToken(), "%s requires (%s Name Body) or (%s Name [TypeParams] Body)", kw, kw, kw)
	}
	nameSym, ok := rest.Value[0].(*ast.Symbol)
	if !ok {
		return nil, nil, nil, typeErr(rest.Value[0].GetToken(), "Expected a symbol for %s name, got %T", kw, rest.Value[0])
	}
	if !ast.IsUppercaseIdent(nameSym.Value) {
		return nil, nil, nil, typeErr(nameSym.GetToken(), "%s name '%s' must start with an uppercase letter", kw, nameSym.Value)
	}
	if _, exists := env.GetLocal(nameSym.Value); exists {
		return nil, nil, nil, typeErr(nameSym.GetToken(), "redefinition of '%s'", nameSym.Value)
	}

	if len(rest.Value) == 2 {
		return nameSym, nil, rest.Value[1], nil
	}

	argsVec, ok := rest.Value[1].(*ast.Vector)
	if !ok || len(argsVec.Value) == 0 {
		return nil, nil, nil, typeErr(rest.Value[1].GetToken(), "parameterized %s %s requires a non-empty vector of lowercase type parameters", kw, nameSym.Value)
	}
	seen := make(map[string]bool, len(argsVec.Value))
	typeParams = make([]string, 0, len(argsVec.Value))
	for _, a := range argsVec.Value {
		sym, ok := a.(*ast.Symbol)
		if !ok {
			return nil, nil, nil, typeErr(a.GetToken(), "Expected a symbol in type parameters, got %T", a)
		}
		if !ast.IsLowercaseIdent(sym.Value) {
			return nil, nil, nil, typeErr(sym.GetToken(), "type parameter '%s' must start with a lowercase letter", sym.Value)
		}
		if correct, isTypo := ast.IsBuiltinTypeTypo(sym.Value); isTypo {
			return nil, nil, nil, typeErr(sym.GetToken(), "invalid type parameter '%s'; did you mean built-in type '%s'?", sym.Value, correct)
		}
		if seen[sym.Value] {
			return nil, nil, nil, typeErr(sym.GetToken(), "duplicate type parameter '%s' in %s %s", sym.Value, kw, nameSym.Value)
		}
		seen[sym.Value] = true
		typeParams = append(typeParams, sym.Value)
	}
	return nameSym, typeParams, rest.Value[2], nil
}

// BuildStructDef validates and constructs a nominal struct *ast.NominalDef:
//
//	struct User {:name Str :age Int}
//	struct Box [t] {:value t}
//	struct Node [a] {:val a :next (Maybe (Node a))}
func BuildStructDef(first ast.Node, rest *ast.List, env *TypeEnv) (*ast.NominalDef, error) {
	nameSym, typeParams, bodyNode, err := parseTypeDefHeader("struct", first, rest, env)
	if err != nil {
		return nil, err
	}
	if _, ok := bodyNode.(*ast.Struct); !ok {
		return nil, typeErr(nodeToken(bodyNode, first.GetToken()), "struct %s body must be a struct literal {:field Type ...}", nameSym.Value)
	}

	def := &ast.NominalDef{
		Token:      first.GetToken(),
		Name:       nameSym,
		TypeParams: typeParams,
		IsStruct:   true,
	}
	if len(typeParams) == 0 {
		def.ZeroType = &ast.NominalType{Token: first.GetToken(), Def: def}
	}

	bodyEnv := env.Extend()
	if def.ZeroType != nil {
		bodyEnv.SetReplace(nameSym.Value, Binding{Kind: BindType, Type: def.ZeroType, Def: def.ZeroType})
	} else {
		bodyEnv.SetReplace(nameSym.Value, Binding{Kind: BindNominalDef, Def: def})
	}
	for _, tp := range typeParams {
		tv := &ast.TypeVar{Token: first.GetToken(), Name: tp}
		bodyEnv.SetReplace(tp, Binding{Kind: BindType, Type: tv, Def: tv})
	}

	bodyType, err := EvalTypeExpr(nameSym, bodyNode, bodyEnv)
	if err != nil {
		return nil, err
	}
	st, ok := bodyType.(*ast.StructType)
	if !ok {
		return nil, typeErr(nodeToken(bodyNode, first.GetToken()), "struct %s body must evaluate to a struct type", nameSym.Value)
	}
	def.Body = st

	for fieldName, ft := range st.Entries {
		if hasUnguardedNominalCycle(ft.Type, def, make(map[ast.TypeAsserter]bool)) {
			return nil, typeErr(nodeToken(ft.Field, first.GetToken()),
				"invalid recursive struct '%s': field %s embeds '%s' directly; guard recursion with Option, List, or Vec",
				nameSym.Value, fieldName, nameSym.Value)
		}
	}

	return def, nil
}

// BuildNominalTypeDef validates and constructs a nominal single-value wrapper *ast.NominalDef:
//
//	type MyInt Int
//	type Err [e] e
//	type Json (Union Nil Int Str (List Json))
func BuildNominalTypeDef(first ast.Node, rest *ast.List, env *TypeEnv) (*ast.NominalDef, error) {
	nameSym, typeParams, bodyNode, err := parseTypeDefHeader("type", first, rest, env)
	if err != nil {
		return nil, err
	}
	if _, isStructLit := bodyNode.(*ast.Struct); isStructLit {
		return nil, typeErr(nodeToken(bodyNode, first.GetToken()),
			"use 'struct %s {...}' to define a nominal struct, or 'alias %s {...}' for a structural record alias",
			nameSym.Value, nameSym.Value)
	}

	def := &ast.NominalDef{
		Token:      first.GetToken(),
		Name:       nameSym,
		TypeParams: typeParams,
		IsStruct:   false,
	}
	if len(typeParams) == 0 {
		def.ZeroType = &ast.NominalType{Token: first.GetToken(), Def: def}
	}

	bodyEnv := env.Extend()
	if def.ZeroType != nil {
		bodyEnv.SetReplace(nameSym.Value, Binding{Kind: BindType, Type: def.ZeroType, Def: def.ZeroType})
	} else {
		bodyEnv.SetReplace(nameSym.Value, Binding{Kind: BindNominalDef, Def: def})
	}
	for _, tp := range typeParams {
		tv := &ast.TypeVar{Token: first.GetToken(), Name: tp}
		bodyEnv.SetReplace(tp, Binding{Kind: BindType, Type: tv, Def: tv})
	}

	bodyType, err := EvalTypeExpr(nameSym, bodyNode, bodyEnv)
	if err != nil {
		return nil, err
	}
	def.Body = bodyType

	if hasUnguardedNominalCycle(bodyType, def, make(map[ast.TypeAsserter]bool)) {
		return nil, typeErr(nodeToken(bodyNode, first.GetToken()),
			"invalid recursive type '%s': self-reference must be guarded by a container (List, Vec, Map, or Fn)",
			nameSym.Value)
	}

	return def, nil
}

// BuildAliasDef validates and constructs a transparent *ast.TypeAlias:
//
//	alias Maybe [t] (Union Nil t)
//	alias Result [e t] (Union (Err e) t)
//	alias Tree [a] (Union a (List (Tree a)))
//	alias Handler (Fn [Str] Bool)
//	alias Opts {:dir Str :verbose Bool}
func BuildAliasDef(first ast.Node, rest *ast.List, env *TypeEnv) (*ast.TypeAlias, error) {
	nameSym, typeParams, bodyNode, err := parseTypeDefHeader("alias", first, rest, env)
	if err != nil {
		return nil, err
	}

	bodyEnv := env.Extend()
	for _, tp := range typeParams {
		tv := &ast.TypeVar{Token: first.GetToken(), Name: tp}
		bodyEnv.SetReplace(tp, Binding{Kind: BindType, Type: tv, Def: tv})
	}

	var resolved ast.TypeAsserter
	if bodyList, ok := bodyNode.(*ast.List); ok && len(bodyList.Value) > 0 && ast.Car(bodyList).TokenLiteral() == "Union" {
		unionRest := ast.Cdr(bodyList)
		if len(unionRest.Value) == 0 {
			return nil, typeErr(ast.Car(bodyList).GetToken(), "Union requires at least 1 variant type")
		}
		recUnion := &ast.Union{
			Token:    ast.Car(bodyList).GetToken(),
			Variants: make([]ast.TypeAsserter, 0, len(unionRest.Value)),
		}
		ctx := &aliasRecCtx{
			name:       nameSym.Value,
			typeParams: typeParams,
			recUnion:   recUnion,
			guarded:    false,
		}
		for _, variant := range unionRest.Value {
			vt, err := evalTypeExprRec(nameSym, variant, bodyEnv, ctx)
			if err != nil {
				return nil, err
			}
			recUnion.Variants = append(recUnion.Variants, vt)
		}
		resolved = recUnion
	} else {
		ctx := &aliasRecCtx{
			name:       nameSym.Value,
			typeParams: typeParams,
			recUnion:   nil,
			guarded:    false,
		}
		resolved, err = evalTypeExprRec(nameSym, bodyNode, bodyEnv, ctx)
		if err != nil {
			return nil, err
		}
	}

	return &ast.TypeAlias{
		Token:      first.GetToken(),
		Name:       nameSym,
		TypeParams: typeParams,
		Body:       bodyNode,
		Resolved:   resolved,
	}, nil
}

// EvalAnnoFnType validates and parses an `anno` form into its target symbol and *ast.FnType.
// Supports:
//   - 3-arg: `anno f [ArgTypes...] ReturnType [where ...]`
//   - 2-arg explicit Fn: `anno f (Fn [ArgTypes...] ReturnType) [where ...]`
//   - 2-arg alias / generic alias: `anno f Handler` or `anno f (Pred a) [where ...]`
func EvalAnnoFnType(first ast.Node, rest *ast.List, env *TypeEnv) (*ast.Symbol, *ast.FnType, error) {
	sigParts := rest.Value
	var whereList *ast.List
	if len(sigParts) >= 3 {
		if wl, ok := IsWhereClause(sigParts[len(sigParts)-1]); ok {
			whereList = wl
			sigParts = sigParts[:len(sigParts)-1]
		}
	}

	if len(sigParts) < 2 || len(sigParts) > 3 {
		return nil, nil, typeErr(first.GetToken(), "anno requires 2 arguments (name TypeExpr) or 3 arguments (name [ArgTypes] ReturnType), with optional (where ...)")
	}
	nameSym, ok := sigParts[0].(*ast.Symbol)
	if !ok {
		return nil, nil, typeErr(sigParts[0].GetToken(), "Expected a symbol for function name, got %T", sigParts[0])
	}

	var fnType *ast.FnType
	if len(sigParts) == 3 {
		if _, ok := sigParts[1].(*ast.Vector); !ok {
			return nil, nil, typeErr(sigParts[1].GetToken(), "Expected a vector of argument types in anno, got %T", sigParts[1])
		}
		var err error
		fnType, err = EvalGenericFnType(first.GetToken(), nameSym, sigParts[1], sigParts[2], whereList, env, nil)
		if err != nil {
			return nil, nil, err
		}
		return nameSym, fnType, nil
	}

	// 2-arg form: `anno f (Fn [...] Ret)` or `anno f Alias` / `anno f (Alias a)`
	if fnList, ok := sigParts[1].(*ast.List); ok && len(fnList.Value) == 3 && ast.Car(fnList).TokenLiteral() == "Fn" {
		var err error
		fnType, err = EvalGenericFnType(first.GetToken(), nameSym, fnList.Value[1], fnList.Value[2], whereList, env, nil)
		if err != nil {
			return nil, nil, err
		}
		return nameSym, fnType, nil
	}

	// Collect any lowercase type variables in the 2-arg TypeExpr (e.g. `anno p (Pred a)`) and where clause.
	seen := make(map[string]bool)
	var discovered []string
	if err := collectLowercaseTypeVars(sigParts[1], seen, &discovered); err != nil {
		return nil, nil, err
	}
	if whereList != nil {
		if err := collectWhereTypeVars(whereList, seen, &discovered); err != nil {
			return nil, nil, err
		}
	}

	genEnv := env
	if len(discovered) > 0 {
		genEnv = env.Extend()
		for _, name := range discovered {
			tv := &ast.TypeVar{Token: first.GetToken(), Name: name}
			genEnv.SetReplace(name, Binding{Kind: BindType, Type: tv, Def: tv})
		}
	}

	typeDef, err := EvalTypeExpr(nameSym, sigParts[1], genEnv)
	if err != nil {
		return nil, nil, err
	}
	baseFn, ok := typeDef.(*ast.FnType)
	if !ok {
		return nil, nil, typeErr(nodeToken(sigParts[1], first.GetToken()), "anno requires a function type, got %s", ast.TypeName(typeDef))
	}

	// Clone FnType so attaching TypeParams / Constraints never mutates a shared alias definition.
	cloned := &ast.FnType{
		Token:       baseFn.Token,
		TypeParams:  append([]string(nil), baseFn.TypeParams...),
		Constraints: append([]*ast.TypeConstraint(nil), baseFn.Constraints...),
		Args:        append([]ast.TypeAsserter(nil), baseFn.Args...),
		ReturnType:  baseFn.ReturnType,
	}
	if len(discovered) > 0 {
		existing := make(map[string]bool, len(cloned.TypeParams))
		for _, tp := range cloned.TypeParams {
			existing[tp] = true
		}
		for _, d := range discovered {
			if !existing[d] {
				cloned.TypeParams = append(cloned.TypeParams, d)
			}
		}
	}
	if whereList != nil {
		constraints, err := ParseWhereClause(whereList, genEnv)
		if err != nil {
			return nil, nil, err
		}
		cloned.Constraints = append(cloned.Constraints, constraints...)
	}
	if len(cloned.TypeParams) > 0 {
		if err := validateTypeVarsGrounded(first.GetToken(), nameSym.Value, cloned, nil, env); err != nil {
			return nil, nil, err
		}
	}
	return nameSym, cloned, nil
}

// hasUnguardedNominalCycle reports whether t unconditionally references target without
// passing through a guarding container (List, Vec, Map, Fn, or a Union with a non-cyclic variant).
func hasUnguardedNominalCycle(t ast.TypeAsserter, target *ast.NominalDef, seen map[ast.TypeAsserter]bool) bool {
	if t == nil {
		return false
	}
	if seen[t] {
		return false
	}
	seen[t] = true
	defer delete(seen, t)

	switch v := t.(type) {
	case *ast.NominalType:
		if v.Def == target {
			return true
		}
		return hasUnguardedNominalCycle(v.InstantiatedBody(), target, seen)
	case *ast.VecLiteralType:
		for _, el := range v.ElementType {
			if hasUnguardedNominalCycle(el, target, seen) {
				return true
			}
		}
		return false
	case *ast.StructType:
		for _, ft := range v.Entries {
			if hasUnguardedNominalCycle(ft.Type, target, seen) {
				return true
			}
		}
		return false
	case *ast.Union:
		if len(v.Variants) == 0 {
			return false
		}
		// A Union is unguarded only if EVERY variant is an unguarded cycle (or directly contains target).
		allCyclic := true
		for _, variant := range v.Variants {
			if nt, ok := variant.(*ast.NominalType); ok && nt.Def == target && !target.IsStruct {
				// Direct `type Bad (Union Int Bad)` has an unguarded top-level self-variant.
				return true
			}
			if !hasUnguardedNominalCycle(variant, target, seen) {
				allCyclic = false
			}
		}
		return allCyclic
	default:
		// ListType, VecType, MapType, FnType, primitives, TypeVar all guard recursion.
		return false
	}
}

// formatExpectedRecursiveAlias formats a diagnostic hint like `(Tree a)`.
func formatExpectedRecursiveAlias(name string, params []string) string {
	if len(params) == 0 {
		return name
	}
	return "(" + name + " " + strings.Join(params, " ") + ")"
}

// bindNominalToEnv registers a NominalDef into a TypeEnv (BindType if 0-param, BindNominalDef if generic).
func bindNominalToEnv(def *ast.NominalDef, env *TypeEnv) error {
	if def.ZeroType != nil {
		return env.Set(def.Name.Value, Binding{Kind: BindType, Type: def.ZeroType, Def: def.ZeroType})
	}
	return env.Set(def.Name.Value, Binding{Kind: BindNominalDef, Def: def})
}

// bindAliasToEnv registers a TypeAlias into a TypeEnv.
func bindAliasToEnv(al *ast.TypeAlias, env *TypeEnv) error {
	var resolved ast.TypeAsserter
	if len(al.TypeParams) == 0 {
		resolved = al.Resolved
	}
	return env.Set(al.Name.Value, Binding{Kind: BindAlias, Type: resolved, Def: al})
}

// unused import guard if tokens not directly referenced elsewhere in this file
var _ = (*tokens.Token)(nil)
