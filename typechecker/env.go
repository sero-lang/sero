package typechecker

import (
	"fmt"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

// TypeError represents a static type checking error with source location.
type TypeError struct {
	Token    *tokens.Token
	ErrorMsg string
}

func (e *TypeError) Error() string {
	if e.Token != nil {
		return fmt.Sprintf("TypeError: %d:%d: %s\n", e.Token.Line, e.Token.Col, e.ErrorMsg)
	}
	return fmt.Sprintf("TypeError: %s\n", e.ErrorMsg)
}

func typeErr(tok *tokens.Token, format string, args ...any) error {
	return &TypeError{
		Token:    tok,
		ErrorMsg: fmt.Sprintf(format, args...),
	}
}

// nodeToken returns the most specific source token for node, unwrapping indented
// list wrappers to their first element when available, or falling back to fallback.
func nodeToken(node ast.Node, fallback *tokens.Token) *tokens.Token {
	if node == nil {
		return fallback
	}
	if list, ok := node.(*ast.List); ok && list.Token.Type == tokens.INDENT && len(list.Value) > 0 {
		return nodeToken(list.Value[0], fallback)
	}
	if tok := node.GetToken(); tok != nil && (tok.Line > 0 || tok.Col > 0) {
		return tok
	}
	return fallback
}

func argToken(argNodes []ast.Node, index int, fallback *tokens.Token) *tokens.Token {
	if index >= 0 && index < len(argNodes) {
		return nodeToken(argNodes[index], fallback)
	}
	return fallback
}

// ModuleLoader loads a module by name (injected by evaluator to avoid package cycles).
type ModuleLoader func(moduleName string) (*ast.Module, error)

// BindingKind identifies what kind of entity a symbol names in TypeEnv.
type BindingKind int

const (
	BindValue BindingKind = iota
	BindType
	BindNominalDef
	BindAlias
	BindProtocol
	BindModule
)

// Binding is a single entry in the unified static environment namespace.
type Binding struct {
	Kind BindingKind
	Type ast.TypeAsserter // static type (for BindValue, BindType, 0-param BindAlias, BindProtocol)
	Def  ast.Node         // underlying definition node (TypeAsserter, NominalDef, TypeAlias, Protocol, Module, ProtocolFn)
}

// TypeEnv maps variable names to their static types / type definitions across lexical scopes.
type TypeEnv struct {
	bindings    map[string]Binding
	annotations map[string]ast.TypeAsserter
	constraints []*ast.TypeConstraint
	outer       *TypeEnv
}

// NewTypeEnv creates a root static environment pre-populated with built-in types.
func NewTypeEnv() *TypeEnv {
	ast.ConnectCircularReferences()
	return &TypeEnv{
		bindings: map[string]Binding{
			"Int":     {Kind: BindType, Type: ast.AIntType, Def: ast.AIntType},
			"Str":     {Kind: BindType, Type: ast.AStrType, Def: ast.AStrType},
			"Bool":    {Kind: BindType, Type: ast.ABoolType, Def: ast.ABoolType},
			"Nil":     {Kind: BindType, Type: ast.ANilType, Def: ast.ANilType},
			"Symbol":  {Kind: BindType, Type: ast.ASymbolType, Def: ast.ASymbolType},
			"Keyword": {Kind: BindType, Type: ast.AKeywordType, Def: ast.AKeywordType},
			"Expr":    {Kind: BindType, Type: ast.ExpType, Def: ast.ExpType},
			"Any":     {Kind: BindType, Type: ast.AAnyType, Def: ast.AAnyType},
			"List":    {Kind: BindType, Type: ast.AListType, Def: ast.AListType},
			"Vec":     {Kind: BindType, Type: ast.AVecType, Def: ast.AVecType},
			"Struct":  {Kind: BindType, Type: ast.AAnyStructType, Def: ast.AAnyStructType},
		},
	}
}

// Extend creates a child lexical scope.
func (e *TypeEnv) Extend() *TypeEnv {
	return &TypeEnv{
		bindings: make(map[string]Binding),
		outer:    e,
	}
}

func (e *TypeEnv) Get(name string) (Binding, bool) {
	if b, ok := e.bindings[name]; ok {
		return b, true
	}
	if e.outer != nil {
		return e.outer.Get(name)
	}
	return Binding{}, false
}

func (e *TypeEnv) GetLocal(name string) (Binding, bool) {
	b, ok := e.bindings[name]
	return b, ok
}

func (e *TypeEnv) Set(name string, b Binding) error {
	if _, exists := e.bindings[name]; exists {
		return fmt.Errorf("redefinition of '%s'", name)
	}
	e.bindings[name] = b
	return nil
}

func (e *TypeEnv) SetReplace(name string, b Binding) {
	e.bindings[name] = b
}

func (e *TypeEnv) Unset(name string) {
	delete(e.bindings, name)
}

func (e *TypeEnv) SetAnno(name string, t ast.TypeAsserter) error {
	if e.annotations == nil {
		e.annotations = make(map[string]ast.TypeAsserter)
	}
	if _, exists := e.annotations[name]; exists {
		return fmt.Errorf("duplicate unconsumed annotation for '%s'", name)
	}
	e.annotations[name] = t
	return nil
}

func (e *TypeEnv) PopAnno(name string) (ast.TypeAsserter, bool) {
	if e.annotations == nil {
		return nil, false
	}
	t, ok := e.annotations[name]
	if ok {
		delete(e.annotations, name)
		return t, true
	}
	return nil, false
}

// AddConstraints records active protocol constraints (from `where` clauses) in this scope.
func (e *TypeEnv) AddConstraints(cs ...*ast.TypeConstraint) {
	e.constraints = append(e.constraints, cs...)
}

// Constraints returns all active protocol constraints visible from this scope outward.
func (e *TypeEnv) Constraints() []*ast.TypeConstraint {
	var out []*ast.TypeConstraint
	for cur := e; cur != nil; cur = cur.outer {
		out = append(out, cur.constraints...)
	}
	return out
}

// FromEnv constructs an isolated TypeEnv snapshot from a runtime ast.Environment.
// All *ast.Protocol and *ast.ProtocolFn dispatch tables are cloned so static type
// checking never mutates runtime state (transactional isolation on type errors).
func FromEnv(env *ast.Environment) *TypeEnv {
	return fromEnv(env, true)
}

// FromEnvDirect constructs a read-only TypeEnv view over a runtime ast.Environment
// without cloning *ast.Protocol pointers, so Phase 3 runtime evaluation can reuse
// typechecker type-expression evaluation while preserving live protocol identities.
func FromEnvDirect(env *ast.Environment) *TypeEnv {
	return fromEnv(env, false)
}

func fromEnv(env *ast.Environment, cloneProtocols bool) *TypeEnv {
	if env == nil {
		return NewTypeEnv()
	}
	ast.ConnectCircularReferences()

	var clonedProtos map[*ast.Protocol]*ast.Protocol
	frames := env.Frames()

	if cloneProtocols {
		clonedProtos = make(map[*ast.Protocol]*ast.Protocol)
		// Pre-clone all Protocols visible across all frames so ProtocolFns link to the cloned Protocol.
		for _, f := range frames {
			for _, node := range f.LocalStore() {
				switch n := node.(type) {
				case *ast.Protocol:
					if _, ok := clonedProtos[n]; !ok {
						clonedProtos[n] = n.Clone()
					}
				case *ast.ProtocolFn:
					if _, ok := clonedProtos[n.Protocol]; !ok {
						clonedProtos[n.Protocol] = n.Protocol.Clone()
					}
				}
			}
		}
	}

	var cur *TypeEnv
	for _, f := range frames {
		if cur == nil {
			cur = &TypeEnv{bindings: make(map[string]Binding, len(f.LocalStore()))}
		} else {
			cur = cur.Extend()
		}
		for name, node := range f.LocalStore() {
			if b, ok := BindingFromNode(node, clonedProtos); ok {
				cur.bindings[name] = b
			}
		}
		if annos := f.LocalAnnos(); len(annos) > 0 {
			cur.annotations = make(map[string]ast.TypeAsserter, len(annos))
			for name, t := range annos {
				cur.annotations[name] = t
			}
		}
	}
	if cur == nil {
		return NewTypeEnv()
	}
	return cur
}

// BindingFromNode converts a runtime ast.Node into its static TypeEnv Binding.
// Returns (Binding{}, false) for compile-time-only nodes like *ast.Macro.
func BindingFromNode(node ast.Node, clonedProtos map[*ast.Protocol]*ast.Protocol) (Binding, bool) {
	if node == nil {
		return Binding{}, false
	}
	switch n := node.(type) {
	case *ast.Macro:
		return Binding{}, false
	case *ast.Protocol:
		p := n
		if clonedProtos != nil {
			if cp, ok := clonedProtos[n]; ok {
				p = cp
			} else {
				p = n.Clone()
				clonedProtos[n] = p
			}
		}
		return Binding{Kind: BindProtocol, Type: p, Def: p}, true
	case *ast.ProtocolFn:
		pf := n
		if clonedProtos != nil {
			cp, ok := clonedProtos[n.Protocol]
			if !ok {
				cp = n.Protocol.Clone()
				clonedProtos[n.Protocol] = cp
			}
			if clonedPF, ok := cp.Fns[n.Name]; ok {
				pf = clonedPF
			}
		}
		return Binding{Kind: BindValue, Type: &ast.ProtocolMethodType{Fn: pf}, Def: pf}, true
	case *ast.NominalDef:
		if len(n.TypeParams) == 0 && n.ZeroType != nil {
			return Binding{Kind: BindType, Type: n.ZeroType, Def: n.ZeroType}, true
		}
		return Binding{Kind: BindNominalDef, Def: n}, true
	case *ast.TypeAlias:
		var resolved ast.TypeAsserter
		if len(n.TypeParams) == 0 {
			resolved = n.Resolved
		}
		return Binding{Kind: BindAlias, Type: resolved, Def: n}, true
	case *ast.Module:
		return Binding{Kind: BindModule, Def: n}, true
	case *ast.Fn:
		return Binding{Kind: BindValue, Type: n.Type, Def: n}, true
	case *ast.BuiltIn:
		return Binding{Kind: BindValue, Type: n.Type, Def: n}, true
	default:
		if ta, ok := node.(ast.TypeAsserter); ok {
			return Binding{Kind: BindType, Type: ta, Def: node}, true
		}
		return Binding{Kind: BindValue, Type: inferRuntimeValueType(node), Def: node}, true
	}
}

func inferRuntimeValueType(n ast.Node) ast.TypeAsserter {
	if n == nil {
		return ast.ANilType
	}
	switch v := n.(type) {
	case *ast.NominalValue:
		if v.Type != nil {
			return v.Type
		}
		if v.Def.ZeroType != nil {
			return v.Def.ZeroType
		}
		// Reconstruct concrete type arguments for an erased generic nominal value (e.g. across REPL lines).
		return inferNominalValueTypeArgs(v)
	case *ast.Number:
		return ast.AIntType
	case *ast.String:
		return ast.AStrType
	case *ast.Boolean:
		return ast.ABoolType
	case *ast.Nil:
		return ast.ANilType
	case *ast.Keyword:
		return ast.AKeywordType
	case *ast.Symbol:
		return ast.ASymbolType
	case *ast.Vector:
		if v.GetType() != nil && v.GetType() != ast.AVecType {
			return v.GetType()
		}
		elems := make([]ast.TypeAsserter, len(v.Value))
		for i, el := range v.Value {
			elems[i] = inferRuntimeValueType(el)
		}
		return &ast.VecLiteralType{Token: v.Token, ElementType: elems}
	case *ast.Struct:
		if v.GetType() != nil && v.GetType() != ast.AAnyStructType && !ast.ContainsTypeVar(v.GetType()) {
			return v.GetType()
		}
		entries := make(map[string]*ast.FieldType, len(v.Entries))
		for k, field := range v.Entries {
			entries[k] = &ast.FieldType{Field: field.Key, Type: inferRuntimeValueType(field.Value)}
		}
		return &ast.StructType{Token: v.Token, Entries: entries}
	case *ast.List:
		if len(v.Value) == 0 {
			return ast.AEmptyListType
		}
		elemTypes := make([]ast.TypeAsserter, len(v.Value))
		for i, el := range v.Value {
			elemTypes[i] = inferRuntimeValueType(el)
		}
		return &ast.ListType{Token: &v.Token, ElementType: ast.CombineTypes(elemTypes...)}
	default:
		if t := n.GetType(); t != nil {
			return t
		}
		return ast.AAnyType
	}
}

func inferNominalValueTypeArgs(v *ast.NominalValue) ast.TypeAsserter {
	def := v.Def
	freshVars := make(map[string]bool, len(def.TypeParams))
	for _, tp := range def.TypeParams {
		freshVars[tp] = true
	}
	subst := make(map[string]ast.TypeAsserter, len(def.TypeParams))
	innerType := inferRuntimeValueType(v.Value)
	tmp := &Checker{}
	_ = tmp.unify(def.Body, innerType, subst, freshVars, make(map[string]bool), nil)
	resolveSubstTransitive(subst)
	args := make([]ast.TypeAsserter, len(def.TypeParams))
	for i, tp := range def.TypeParams {
		if bound, ok := subst[tp]; ok && !containsAnyFreshVar(bound, freshVars) {
			args[i] = bound
		} else {
			args[i] = ast.AAnyType
		}
	}
	return &ast.NominalType{Token: v.Token, Def: def, TypeArgs: args}
}
