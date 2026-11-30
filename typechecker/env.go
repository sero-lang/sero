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

type nominalMethodTable struct {
	methods      map[string]*ast.InherentMethod
	protoMethods map[string][]*ast.ProtocolFn
}

type typeEnvState struct {
	clonedProtos  map[*ast.Protocol]*ast.Protocol // nil in read-only FromEnvDirect views
	nominalTables map[*ast.NominalDef]*nominalMethodTable
}

// TypeEnv maps variable names to their static types / type definitions across lexical scopes.
type TypeEnv struct {
	bindings     map[string]Binding
	annotations  map[string]ast.TypeAsserter
	constraints  []*ast.TypeConstraint
	protocols    []*ast.Protocol
	hiddenProtos map[*ast.Protocol]bool
	state        *typeEnvState
	outer        *TypeEnv
}

// NewTypeEnv creates a root static environment pre-populated with built-in types and protocols.
func NewTypeEnv() *TypeEnv {
	ast.ConnectCircularReferences()
	eqProto := ast.NewBuiltinEqProtocol(nil)
	env := &TypeEnv{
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
			"Eq":      {Kind: BindProtocol, Type: eqProto, Def: eqProto},
		},
		state: &typeEnvState{
			clonedProtos:  map[*ast.Protocol]*ast.Protocol{eqProto: eqProto},
			nominalTables: make(map[*ast.NominalDef]*nominalMethodTable),
		},
	}
	env.RegisterProtocol(eqProto)
	return env
}

// Extend creates a child lexical scope sharing the root transactional method/protocol state.
func (e *TypeEnv) Extend() *TypeEnv {
	return &TypeEnv{
		bindings: make(map[string]Binding),
		state:    e.rootState(),
		outer:    e,
	}
}

func (e *TypeEnv) rootState() *typeEnvState {
	if e == nil {
		return nil
	}
	if e.state != nil {
		return e.state
	}
	for cur := e.outer; cur != nil; cur = cur.outer {
		if cur.state != nil {
			e.state = cur.state
			return cur.state
		}
	}
	st := &typeEnvState{
		clonedProtos:  make(map[*ast.Protocol]*ast.Protocol),
		nominalTables: make(map[*ast.NominalDef]*nominalMethodTable),
	}
	e.state = st
	return st
}

// MarkLocalProtocol records a protocol freshly created during this Phase-2 Check pass
// so CloneProtocol returns it directly without creating a divergent second copy.
func (e *TypeEnv) MarkLocalProtocol(p *ast.Protocol) {
	if p == nil || e == nil {
		return
	}
	st := e.rootState()
	if st != nil && st.clonedProtos != nil {
		st.clonedProtos[p] = p
	}
}

// CloneProtocol returns the Phase-2 isolated clone for proto (or proto itself in FromEnvDirect mode).
func (e *TypeEnv) CloneProtocol(p *ast.Protocol) *ast.Protocol {
	if p == nil || e == nil {
		return p
	}
	st := e.rootState()
	if st == nil || st.clonedProtos == nil {
		return p
	}
	if cp, ok := st.clonedProtos[p]; ok {
		return cp
	}
	// If p is already a clone created in this check, keep it as-is.
	for _, cp := range st.clonedProtos {
		if cp == p {
			return p
		}
	}
	cp := p.Clone()
	st.clonedProtos[p] = cp
	return cp
}

// CloneProtocolFn maps pf onto the Phase-2 isolated clone of pf.Protocol.
func (e *TypeEnv) CloneProtocolFn(pf *ast.ProtocolFn) *ast.ProtocolFn {
	if pf == nil || e == nil {
		return pf
	}
	cp := e.CloneProtocol(pf.Protocol)
	if cp != nil {
		if clonedPF, ok := cp.Fns[pf.Name]; ok {
			return clonedPF
		}
	}
	return pf
}

func (e *TypeEnv) nominalTable(def *ast.NominalDef) *nominalMethodTable {
	if def == nil {
		return nil
	}
	st := e.rootState()
	if tbl, ok := st.nominalTables[def]; ok {
		return tbl
	}
	tbl := &nominalMethodTable{
		methods:      make(map[string]*ast.InherentMethod, len(def.Methods)),
		protoMethods: make(map[string][]*ast.ProtocolFn, len(def.ProtocolMethods)),
	}
	for k, m := range def.Methods {
		tbl.methods[k] = m
	}
	for k, list := range def.ProtocolMethods {
		cp := make([]*ast.ProtocolFn, len(list))
		for i, pf := range list {
			cp[i] = e.CloneProtocolFn(pf)
		}
		tbl.protoMethods[k] = cp
	}
	st.nominalTables[def] = tbl
	return tbl
}

func (e *TypeEnv) GetNominalMethod(def *ast.NominalDef, name string) (*ast.InherentMethod, bool) {
	tbl := e.nominalTable(def)
	if tbl == nil {
		return nil, false
	}
	m, ok := tbl.methods[name]
	return m, ok
}

func (e *TypeEnv) SetNominalMethod(def *ast.NominalDef, m *ast.InherentMethod) {
	tbl := e.nominalTable(def)
	if tbl == nil {
		return
	}
	tbl.methods[m.Name] = m
}

func (e *TypeEnv) GetNominalProtocolFns(def *ast.NominalDef, name string) []*ast.ProtocolFn {
	tbl := e.nominalTable(def)
	if tbl == nil {
		return nil
	}
	return tbl.protoMethods[name]
}

func (e *TypeEnv) AddNominalProtocolFn(def *ast.NominalDef, name string, pf *ast.ProtocolFn) {
	tbl := e.nominalTable(def)
	if tbl == nil || pf == nil {
		return
	}
	pf = e.CloneProtocolFn(pf)
	for _, existing := range tbl.protoMethods[name] {
		if existing == pf {
			return
		}
	}
	tbl.protoMethods[name] = append(tbl.protoMethods[name], pf)
}

func (e *TypeEnv) SnapshotNominalTable(def *ast.NominalDef) *nominalMethodTable {
	tbl := e.nominalTable(def)
	if tbl == nil {
		return nil
	}
	snap := &nominalMethodTable{
		methods:      make(map[string]*ast.InherentMethod, len(tbl.methods)),
		protoMethods: make(map[string][]*ast.ProtocolFn, len(tbl.protoMethods)),
	}
	for k, m := range tbl.methods {
		snap.methods[k] = m
	}
	for k, list := range tbl.protoMethods {
		cp := make([]*ast.ProtocolFn, len(list))
		copy(cp, list)
		snap.protoMethods[k] = cp
	}
	return snap
}

func (e *TypeEnv) RestoreNominalTable(def *ast.NominalDef, snap *nominalMethodTable) {
	if def == nil || snap == nil {
		return
	}
	e.rootState().nominalTables[def] = snap
}

func (e *TypeEnv) RegisterProtocol(p *ast.Protocol) {
	if p == nil || e == nil {
		return
	}
	p = e.CloneProtocol(p)
	for _, existing := range e.protocols {
		if existing == p {
			return
		}
	}
	e.protocols = append(e.protocols, p)
}

func (e *TypeEnv) HideProtocol(p *ast.Protocol) {
	if p == nil || e == nil {
		return
	}
	p = e.CloneProtocol(p)
	if e.hiddenProtos == nil {
		e.hiddenProtos = make(map[*ast.Protocol]bool)
	}
	e.hiddenProtos[p] = true
}

// BuiltinEqProtocol returns the active (Phase-2 cloned) built-in `Eq` protocol in env, if present.
func (e *TypeEnv) BuiltinEqProtocol() *ast.Protocol {
	if e == nil {
		return nil
	}
	if b, ok := e.Get("Eq"); ok && b.Kind == BindProtocol {
		if p, isProto := b.Def.(*ast.Protocol); isProto && p.IsBuiltinEq {
			return e.CloneProtocol(p)
		}
	}
	for _, p := range e.AllProtocols() {
		if p != nil && p.IsBuiltinEq {
			return p
		}
	}
	return nil
}

// MergeModuleProtocols imports protocols from mod into env, merging any built-in
// `Eq` impls into env's cloned `Eq` protocol instead of registering duplicate `Eq` pointers.
func (e *TypeEnv) MergeModuleProtocols(mod *ast.Module) {
	if e == nil || mod == nil {
		return
	}
	for _, p := range mod.Protocols {
		if p == nil {
			continue
		}
		if p.IsBuiltinEq {
			if dst := e.BuiltinEqProtocol(); dst != nil {
				ast.MergeBuiltinProtocolImpls(dst, p)
				continue
			}
		}
		e.RegisterProtocol(p)
	}
}

// AllProtocols returns all distinct protocols visible in this TypeEnv chain
// (bound by name, registered via import, or attached to bound modules).
func (e *TypeEnv) AllProtocols() []*ast.Protocol {
	seen := make(map[*ast.Protocol]bool)
	hidden := make(map[*ast.Protocol]bool)
	seenBuiltinEq := false
	var out []*ast.Protocol
	add := func(p *ast.Protocol) {
		if p == nil {
			return
		}
		p = e.CloneProtocol(p)
		if hidden[p] || seen[p] {
			return
		}
		if p.IsBuiltinEq {
			if seenBuiltinEq {
				return
			}
			seenBuiltinEq = true
		}
		seen[p] = true
		out = append(out, p)
	}
	for cur := e; cur != nil; cur = cur.outer {
		for p := range cur.hiddenProtos {
			hidden[e.CloneProtocol(p)] = true
		}
		for _, p := range cur.protocols {
			add(p)
		}
		for _, b := range cur.bindings {
			if b.Kind == BindProtocol {
				if p, ok := b.Def.(*ast.Protocol); ok {
					add(p)
				}
			}
		}
		for _, b := range cur.bindings {
			if b.Kind == BindModule {
				if mod, ok := b.Def.(*ast.Module); ok {
					for _, p := range mod.Protocols {
						add(p)
					}
				}
			}
		}
	}
	return out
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
			for _, p := range f.LocalProtocols() {
				if p != nil {
					if _, ok := clonedProtos[p]; !ok {
						clonedProtos[p] = p.Clone()
					}
				}
			}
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
				case *ast.Module:
					for _, p := range n.Protocols {
						if p != nil {
							if _, ok := clonedProtos[p]; !ok {
								clonedProtos[p] = p.Clone()
							}
						}
					}
				}
			}
		}
	}

	sharedState := &typeEnvState{
		clonedProtos:  clonedProtos,
		nominalTables: make(map[*ast.NominalDef]*nominalMethodTable),
	}

	var cur *TypeEnv
	for _, f := range frames {
		if cur == nil {
			cur = &TypeEnv{
				bindings: make(map[string]Binding, len(f.LocalStore())),
				state:    sharedState,
			}
		} else {
			cur = cur.Extend()
		}
		for p := range f.LocalHiddenProtocols() {
			cur.HideProtocol(p)
		}
		for _, p := range f.LocalProtocols() {
			cur.RegisterProtocol(p)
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
	case *ast.BoundMethod:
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
	case *ast.Symbol:
		return ast.ASymbolType
	case *ast.Keyword:
		return ast.AKeywordType
	case *ast.BoundMethod:
		return v.Type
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
