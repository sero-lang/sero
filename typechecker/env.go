package typechecker

import (
	"fmt"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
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
	BindEnumDef
	BindAlias
	BindProtocol
	BindModule
)

// Binding is a single entry in the unified static environment namespace.
type Binding struct {
	Kind    BindingKind
	Type    ast.TypeAsserter // static type (for BindValue, BindType, 0-param BindAlias, BindProtocol)
	Def     ast.Node         // underlying definition node (TypeAsserter, NominalDef, TypeAlias, Protocol, Module, ProtocolFn)
	DefTok  *tokens.Token    // optional identifier token where bound (used by CheckObserver)
	ScopeID int              // lexical scope ID (0 = module/top-level, >0 = child scope)
	Doc     string           // optional attached doc comment
	ModKey  string           // canonical ModuleKey owning this binding (empty for locals/builtins)
}

type nominalMethodTable struct {
	methods      map[string]*ast.TypeFn
	protoMethods map[string][]*ast.ProtocolFn
}

type dictBinding struct {
	Constraint *ast.TypeConstraint
	Proto      *ast.Protocol
	VarName    string
}

type typeEnvState struct {
	clonedProtos  map[*ast.Protocol]*ast.Protocol // nil in read-only FromEnvDirect views
	cloneToOrig   map[*ast.Protocol]*ast.Protocol // reverse map: Phase-2 clone -> live runtime *ast.Protocol
	localHosts    map[ast.MethodHost]bool         // NominalDef/EnumDef created during this Phase-2 Check pass
	nominalTables map[ast.MethodHost]*nominalMethodTable
}

// TypeEnv maps variable names to their static types / type definitions across lexical scopes.
type TypeEnv struct {
	bindings       map[string]Binding
	annotations    map[string]ast.TypeAsserter
	pendingDoc     *ast.PendingDoc
	constraints    []*ast.TypeConstraint
	dictBindings   []dictBinding
	protocols      []*ast.Protocol
	hiddenProtos   map[*ast.Protocol]bool
	builtinMethods map[string]map[string]*ast.TypeFn
	state          *typeEnvState
	scopeID        int
	outer          *TypeEnv
}

// ScopeID returns this lexical frame's scope identifier (0 = module/top-level).
func (e *TypeEnv) ScopeID() int {
	if e == nil {
		return 0
	}
	return e.scopeID
}

// SetScopeID tags this frame with a unique lexical scope ID for CheckObserver.
func (e *TypeEnv) SetScopeID(id int) {
	if e != nil {
		e.scopeID = id
	}
}

// ClearPendingDoc drops any unconsumed pending doc comment on this frame (used during LSP error recovery).
func (e *TypeEnv) ClearPendingDoc() {
	if e != nil {
		e.pendingDoc = nil
	}
}

// NewTypeEnv creates a root static environment pre-populated with built-in types and protocols.
func NewTypeEnv() *TypeEnv {
	ast.ConnectCircularReferences()
	eqProto := ast.NewBuiltinEqProtocol(nil)
	toStrProto := ast.NewBuiltinToStrProtocol(nil)
	ordProto := ast.NewBuiltinOrdProtocol(eqProto, nil)
	hashProto := ast.NewBuiltinHashProtocol(eqProto, nil)
	env := &TypeEnv{
		bindings: map[string]Binding{
			"Int":        {Kind: BindType, Type: ast.AIntType, Def: ast.AIntType},
			"Float":      {Kind: BindType, Type: ast.AFloatType, Def: ast.AFloatType},
			"Str":        {Kind: BindType, Type: ast.AStrType, Def: ast.AStrType},
			"Bytes":      {Kind: BindType, Type: ast.ABytesType, Def: ast.ABytesType},
			"Bool":       {Kind: BindType, Type: ast.ABoolType, Def: ast.ABoolType},
			"Nil":        {Kind: BindType, Type: ast.ANilType, Def: ast.ANilType},
			"Symbol":     {Kind: BindType, Type: ast.ASymbolType, Def: ast.ASymbolType},
			"Keyword":    {Kind: BindType, Type: ast.AKeywordType, Def: ast.AKeywordType},
			"Expr":       {Kind: BindType, Type: ast.ExpType, Def: ast.ExpType},
			"List":       {Kind: BindType, Type: ast.AListType, Def: ast.AListType},
			"Vec":        {Kind: BindType, Type: ast.AVecType, Def: ast.AVecType},
			"Map":        {Kind: BindType, Type: ast.AMapType, Def: ast.AMapType},
			"Struct":     {Kind: BindType, Type: ast.AAnyStructType, Def: ast.AAnyStructType},
			"Option":     {Kind: BindEnumDef, Def: ast.OptionDef},
			"None":       {Kind: BindValue, Type: ast.OptionDef.WildcardType(), Def: ast.NoneValue()},
			"Some":       {Kind: BindValue, Type: ast.SomeConstructor().Type, Def: ast.SomeConstructor()},
			"Result":     {Kind: BindEnumDef, Def: ast.ResultDef},
			"Ok":         {Kind: BindValue, Type: ast.OkConstructor().Type, Def: ast.OkConstructor()},
			"Error":      {Kind: BindValue, Type: ast.ErrorConstructor().Type, Def: ast.ErrorConstructor()},
			"Ordering":   {Kind: BindType, Type: ast.OrderingType(), Def: ast.OrderingType()},
			"Less":       {Kind: BindValue, Type: ast.OrderingType(), Def: ast.LessValue()},
			"Equal":      {Kind: BindValue, Type: ast.OrderingType(), Def: ast.EqualValue()},
			"Greater":    {Kind: BindValue, Type: ast.OrderingType(), Def: ast.GreaterValue()},
			"Utf8Error":  {Kind: BindType, Type: ast.Utf8ErrorType(), Def: ast.Utf8ErrorType()},
			"MacroError": {Kind: BindType, Type: ast.MacroErrorType(), Def: ast.MacroErrorType()},
			"Eq":         {Kind: BindProtocol, Type: eqProto, Def: eqProto},
			"ToStr":      {Kind: BindProtocol, Type: toStrProto, Def: toStrProto},
			"Ord":        {Kind: BindProtocol, Type: ordProto, Def: ordProto},
			"Hash":       {Kind: BindProtocol, Type: hashProto, Def: hashProto},
		},
		state: &typeEnvState{
			clonedProtos:  map[*ast.Protocol]*ast.Protocol{eqProto: eqProto, toStrProto: toStrProto, ordProto: ordProto, hashProto: hashProto},
			cloneToOrig:   make(map[*ast.Protocol]*ast.Protocol),
			localHosts:    make(map[ast.MethodHost]bool),
			nominalTables: make(map[ast.MethodHost]*nominalMethodTable),
		},
	}
	env.RegisterProtocol(eqProto)
	env.RegisterProtocol(toStrProto)
	env.RegisterProtocol(ordProto)
	env.RegisterProtocol(hashProto)
	env.RegisterBuiltinMethods("List", ast.NewBuiltinListMethods(nil))
	env.RegisterBuiltinMethods("Vec", ast.NewBuiltinVecMethods(ordProto, nil))
	env.RegisterBuiltinMethods("Map", ast.NewBuiltinMapMethods(hashProto, nil))
	env.RegisterBuiltinMethods("Str", ast.NewBuiltinStrMethods(nil))
	env.RegisterBuiltinMethods("Bytes", ast.NewBuiltinBytesMethods(nil))
	env.RegisterBuiltinMethods("Utf8Error", ast.NewBuiltinUtf8ErrorMethods(nil))
	env.RegisterBuiltinMethods("Int", ast.NewBuiltinIntMethods(nil))
	env.RegisterBuiltinMethods("Float", ast.NewBuiltinFloatMethods(nil))
	env.RegisterBuiltinMethods("Bool", ast.NewBuiltinBoolMethods(nil))
	env.RegisterBuiltinMethods("Symbol", ast.NewBuiltinSymbolMethods(nil))
	env.RegisterBuiltinMethods("Keyword", ast.NewBuiltinKeywordMethods(nil))
	env.RegisterBuiltinMethods("Struct", ast.NewBuiltinStructMethods(nil))
	env.RegisterBuiltinMethods("Option", ast.NewBuiltinOptionMethods(nil))
	env.RegisterBuiltinMethods("Result", ast.NewBuiltinResultMethods(nil))
	env.RegisterBuiltinMethods("Scope", ast.NewBuiltinScopeMethods(nil))
	env.RegisterBuiltinMethods("Task", ast.NewBuiltinTaskMethods(nil))
	env.RegisterBuiltinMethods("Chan", ast.NewBuiltinChanMethods(nil))
	env.RegisterBuiltinMethods("Atom", ast.NewBuiltinAtomMethods(nil))
	return env
}

// RegisterBuiltinMethods records built-in type function signatures for typeTag on this TypeEnv frame.
func (e *TypeEnv) RegisterBuiltinMethods(typeTag string, methods map[string]*ast.TypeFn) {
	if e == nil || typeTag == "" || len(methods) == 0 {
		return
	}
	ast.ApplyBuiltinMethodDocs(typeTag, methods)
	if e.builtinMethods == nil {
		e.builtinMethods = make(map[string]map[string]*ast.TypeFn)
	}
	tbl, ok := e.builtinMethods[typeTag]
	if !ok {
		tbl = make(map[string]*ast.TypeFn, len(methods))
		e.builtinMethods[typeTag] = tbl
	}
	for name, m := range methods {
		tbl[name] = m
	}
}

// GetBuiltinMethod looks up a built-in type function for typeTag walking outward through e.outer.
func (e *TypeEnv) GetBuiltinMethod(typeTag, name string) (*ast.TypeFn, bool) {
	for cur := e; cur != nil; cur = cur.outer {
		if tbl, ok := cur.builtinMethods[typeTag]; ok {
			if m, exists := tbl[name]; exists {
				return m, true
			}
		}
	}
	return nil, false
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
		cloneToOrig:   make(map[*ast.Protocol]*ast.Protocol),
		localHosts:    make(map[ast.MethodHost]bool),
		nominalTables: make(map[ast.MethodHost]*nominalMethodTable),
	}
	e.state = st
	return st
}

// MarkLocalHost records a NominalDef/EnumDef created during this Phase-2 Check pass
// so Phase 2 does not embed Phase-2-only host pointers into *ast.ResolvedRef.
func (e *TypeEnv) MarkLocalHost(h ast.MethodHost) {
	if h == nil || e == nil {
		return
	}
	st := e.rootState()
	if st != nil {
		if st.localHosts == nil {
			st.localHosts = make(map[ast.MethodHost]bool)
		}
		st.localHosts[h] = true
	}
}

// LiveMethodHost returns h if it is a pre-existing live runtime MethodHost,
// or nil if h was freshly created during this Phase-2 Check pass.
func (e *TypeEnv) LiveMethodHost(h ast.MethodHost) ast.MethodHost {
	if h == nil || e == nil {
		return nil
	}
	st := e.rootState()
	if st != nil && st.localHosts[h] {
		return nil
	}
	return h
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

// LiveProtocol maps a Phase-2 protocol (typically a clone created by FromEnv/CloneProtocol)
// back to its live runtime *ast.Protocol pointer. Returns nil if p was freshly created
// during this Phase-2 Check pass (so Phase 3 resolves it by name in env).
func (e *TypeEnv) LiveProtocol(p *ast.Protocol) *ast.Protocol {
	if p == nil || e == nil {
		return nil
	}
	st := e.rootState()
	if st == nil || st.clonedProtos == nil {
		return p
	}
	if orig, ok := st.cloneToOrig[p]; ok {
		return orig
	}
	return nil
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
	if _, isClone := st.cloneToOrig[p]; isClone {
		return p
	}
	for _, cp := range st.clonedProtos {
		if cp == p {
			return p
		}
	}
	cp := p.Clone()
	st.clonedProtos[p] = cp
	if st.cloneToOrig == nil {
		st.cloneToOrig = make(map[*ast.Protocol]*ast.Protocol)
	}
	st.cloneToOrig[cp] = p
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

func (e *TypeEnv) nominalTable(def ast.MethodHost) *nominalMethodTable {
	if def == nil {
		return nil
	}
	st := e.rootState()
	if tbl, ok := st.nominalTables[def]; ok {
		return tbl
	}
	defMethods := def.GetMethods()
	defProtoMethods := def.GetProtocolMethods()
	tbl := &nominalMethodTable{
		methods:      make(map[string]*ast.TypeFn, len(defMethods)),
		protoMethods: make(map[string][]*ast.ProtocolFn, len(defProtoMethods)),
	}
	for k, m := range defMethods {
		tbl.methods[k] = m
	}
	for k, list := range defProtoMethods {
		cp := make([]*ast.ProtocolFn, len(list))
		for i, pf := range list {
			cp[i] = e.CloneProtocolFn(pf)
		}
		tbl.protoMethods[k] = cp
	}
	st.nominalTables[def] = tbl
	return tbl
}

func (e *TypeEnv) GetNominalMethod(def ast.MethodHost, name string) (*ast.TypeFn, bool) {
	tbl := e.nominalTable(def)
	if tbl == nil {
		return nil, false
	}
	m, ok := tbl.methods[name]
	return m, ok
}

func (e *TypeEnv) SetNominalMethod(def ast.MethodHost, m *ast.TypeFn) {
	tbl := e.nominalTable(def)
	if tbl == nil {
		return
	}
	tbl.methods[m.Name] = m
}

func (e *TypeEnv) GetNominalProtocolFns(def ast.MethodHost, name string) []*ast.ProtocolFn {
	tbl := e.nominalTable(def)
	if tbl == nil {
		return nil
	}
	return tbl.protoMethods[name]
}

func (e *TypeEnv) AddNominalProtocolFn(def ast.MethodHost, name string, pf *ast.ProtocolFn) {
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

func (e *TypeEnv) SnapshotNominalTable(def ast.MethodHost) *nominalMethodTable {
	tbl := e.nominalTable(def)
	if tbl == nil {
		return nil
	}
	snap := &nominalMethodTable{
		methods:      make(map[string]*ast.TypeFn, len(tbl.methods)),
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

func (e *TypeEnv) RestoreNominalTable(def ast.MethodHost, snap *nominalMethodTable) {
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

// BuiltinProtocol returns the active (Phase-2 cloned) built-in protocol for kind
// ("Eq", "ToStr") in env, if present.
func (e *TypeEnv) BuiltinProtocol(kind string) *ast.Protocol {
	if e == nil || kind == "" {
		return nil
	}
	if b, ok := e.Get(kind); ok && b.Kind == BindProtocol {
		if p, isProto := b.Def.(*ast.Protocol); isProto && p.BuiltinKind() == kind {
			return e.CloneProtocol(p)
		}
	}
	for _, p := range e.AllProtocols() {
		if p != nil && p.BuiltinKind() == kind {
			return p
		}
	}
	return nil
}

// BuiltinEqProtocol returns the active (Phase-2 cloned) built-in `Eq` protocol in env, if present.
func (e *TypeEnv) BuiltinEqProtocol() *ast.Protocol {
	return e.BuiltinProtocol("Eq")
}

// BuiltinToStrProtocol returns the active (Phase-2 cloned) built-in `ToStr` protocol in env, if present.
func (e *TypeEnv) BuiltinToStrProtocol() *ast.Protocol {
	return e.BuiltinProtocol("ToStr")
}

// ProtocolByIdentity returns the active (Phase-2 cloned) protocol in env that
// matches target's canonical identity, if any.
func (e *TypeEnv) ProtocolByIdentity(target *ast.Protocol) *ast.Protocol {
	if e == nil || target == nil {
		return nil
	}
	if kind := target.BuiltinKind(); kind != "" {
		return e.BuiltinProtocol(kind)
	}
	for _, p := range e.AllProtocols() {
		if p != nil && p.SameIdentity(target) {
			return p
		}
	}
	return nil
}

// MergeModuleProtocols imports protocols from mod into env, merging impls into
// any protocol already present (built-in or user-defined, matched by SameIdentity)
// and cloning newly imported protocols so cached module protocols stay immutable.
func (e *TypeEnv) MergeModuleProtocols(mod *ast.Module) {
	if e == nil || mod == nil {
		return
	}
	st := e.rootState()
	for _, p := range mod.Protocols {
		if p == nil {
			continue
		}
		if kind := p.BuiltinKind(); kind != "" {
			if dst := e.BuiltinProtocol(kind); dst != nil {
				ast.MergeBuiltinProtocolImpls(dst, p)
				if st != nil && st.clonedProtos != nil {
					st.clonedProtos[p] = dst
				}
				continue
			}
		}
		if dst := e.ProtocolByIdentity(p); dst != nil {
			ast.MergeBuiltinProtocolImpls(dst, p)
			if st != nil && st.clonedProtos != nil {
				st.clonedProtos[p] = dst
			}
			continue
		}
		// Newly imported protocol: clone without pointing cloneToOrig at the
		// cached module's immutable *ast.Protocol, since Phase 3 will clone it
		// into the runtime env during evalImport. Still alias clonedProtos[p] = cp
		// so NominalDef-carried ProtocolFns pointing at p resolve to the same cp.
		cp := p.Clone()
		e.MarkLocalProtocol(cp)
		if st != nil && st.clonedProtos != nil {
			st.clonedProtos[p] = cp
		}
		e.RegisterProtocol(cp)
	}
}

// AllProtocols returns all distinct protocols visible in this TypeEnv chain
// (bound by name, registered via import, or attached to bound modules).
func (e *TypeEnv) AllProtocols() []*ast.Protocol {
	seen := make(map[*ast.Protocol]bool)
	hidden := make(map[*ast.Protocol]bool)
	seenBuiltin := make(map[string]bool)
	var out []*ast.Protocol
	add := func(p *ast.Protocol) {
		if p == nil {
			return
		}
		p = e.CloneProtocol(p)
		if hidden[p] || seen[p] {
			return
		}
		if kind := p.BuiltinKind(); kind != "" {
			if seenBuiltin[kind] {
				return
			}
			seenBuiltin[kind] = true
		} else {
			for _, existing := range out {
				if existing.SameIdentity(p) {
					return
				}
			}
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

func (e *TypeEnv) SetPendingDoc(text string, tok *tokens.Token) {
	e.pendingDoc = &ast.PendingDoc{Text: text, Token: tok}
}

func (e *TypeEnv) SetPendingDocState(pd *ast.PendingDoc) {
	if pd == nil {
		e.pendingDoc = nil
		return
	}
	cp := *pd
	e.pendingDoc = &cp
}

func (e *TypeEnv) PendingDoc() *ast.PendingDoc {
	return e.pendingDoc
}

func (e *TypeEnv) HasPendingDoc() bool {
	return e.pendingDoc != nil
}

func (e *TypeEnv) PopPendingDoc() (*ast.PendingDoc, bool) {
	if e.pendingDoc == nil {
		return nil, false
	}
	pd := e.pendingDoc
	e.pendingDoc = nil
	return pd, true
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

// BindDict records that varName (e.g. "$__dict_0") holds the runtime witness
// dictionary for constraint cs (whose resolved protocol is proto) in this scope.
func (e *TypeEnv) BindDict(cs *ast.TypeConstraint, proto *ast.Protocol, varName string) {
	if e == nil || cs == nil || proto == nil || varName == "" {
		return
	}
	e.dictBindings = append(e.dictBindings, dictBinding{
		Constraint: cs,
		Proto:      proto,
		VarName:    varName,
	})
}

// AllDictBindings returns all witness dictionary bindings visible from this scope outward.
func (e *TypeEnv) AllDictBindings() []dictBinding {
	var out []dictBinding
	for cur := e; cur != nil; cur = cur.outer {
		out = append(out, cur.dictBindings...)
	}
	return out
}
