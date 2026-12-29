package ast

import (
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/sero-lang/sero/tokens"
)

func NewModule(name string) *Module {
	return &Module{
		name:    name,
		Exports: make(map[string]Node),
		Docs:    make(map[string]string),
	}
}

type Module struct {
	Token     *tokens.Token
	name      string
	PackageID string // canonical package path (e.g. "core", "github.com/bob/sero-web", or standalone root)
	ModuleKey string // canonical module cache key (unique per package + sub-module or abs directory)
	Dir       string // resolved disk directory (empty for embedded core modules)
	Exports   map[string]Node
	Docs      map[string]string
	Protocols []*Protocol
}

// SameAs reports whether m and other represent the same canonical module.
func (m *Module) SameAs(other *Module) bool {
	if m == nil || other == nil {
		return false
	}
	if m == other {
		return true
	}
	if m.ModuleKey != "" && other.ModuleKey != "" {
		return m.ModuleKey == other.ModuleKey
	}
	return m.name == other.name
}

// SetDoc records a doc comment for an exported symbol (including `let` bindings) on this module.
func (m *Module) SetDoc(name, doc string) {
	if m == nil || name == "" {
		return
	}
	if m.Docs == nil {
		m.Docs = make(map[string]string)
	}
	m.Docs[name] = doc
}

// RegisterProtocol records a protocol defined or implemented in this module so
// importing from the module makes its built-in/container impls visible for dot dispatch.
func (m *Module) RegisterProtocol(p *Protocol) {
	if p == nil {
		return
	}
	for _, existing := range m.Protocols {
		if existing == p {
			return
		}
	}
	m.Protocols = append(m.Protocols, p)
}

func (m *Module) TokenLiteral() string {
	return m.name
}
func (m *Module) String() string {
	return m.name
}

func (m *Module) GetToken() *tokens.Token {
	return m.Token
}

func (m *Module) SetType(t TypeAsserter) {
	// do nothing
}
func (m *Module) GetType() TypeAsserter {
	return nil
}

// PendingDoc holds an unconsumed `(doc "...")` comment waiting to attach to
// the immediately following declaration in the same lexical frame.
type PendingDoc struct {
	Text       string
	Token      *tokens.Token
	TargetAnno string // non-empty after passing through `anno <name>`
}

type Environment struct {
	mu               sync.RWMutex
	frozen           atomic.Bool
	builtinsFrozen   atomic.Bool
	store            map[string]Node
	annotations      map[string]TypeAsserter
	pendingDoc       *PendingDoc
	bindingDocs      map[string]string
	protocols        []*Protocol
	hiddenProtos     map[*Protocol]bool
	builtinMethods   map[string]map[string]*TypeFn
	hasLocalBuiltins bool
	root             *Environment
	outer            *Environment
}

// Freeze permanently marks this environment frame as read-only so concurrent
// lookups skip RWMutex locking without cache-line contention.
func (e *Environment) Freeze() {
	if e == nil || e.frozen.Load() {
		return
	}
	e.mu.Lock()
	e.frozen.Store(true)
	e.builtinsFrozen.Store(true)
	e.mu.Unlock()
}

// FreezeUnshared marks a newly created, not-yet-shared environment frame as
// permanently read-only without acquiring its mutex.
func (e *Environment) FreezeUnshared() {
	if e == nil {
		return
	}
	e.frozen.Store(true)
	e.builtinsFrozen.Store(true)
}

// FreezeBuiltins permanently marks this frame's builtinMethods table as read-only
// without freezing store (safe for REPL root frames whose store remains mutable).
func (e *Environment) FreezeBuiltins() {
	if e == nil || e.builtinsFrozen.Load() {
		return
	}
	e.mu.Lock()
	e.builtinsFrozen.Store(true)
	e.mu.Unlock()
}

// IsFrozen reports whether Freeze has been called on this frame.
func (e *Environment) IsFrozen() bool {
	return e != nil && e.frozen.Load()
}

// RegisterBuiltinMethods attaches built-in type functions (e.g. `Vec.count`) onto
// this environment frame under typeTag without polluting the flat function namespace.
func (e *Environment) RegisterBuiltinMethods(typeTag string, methods map[string]*TypeFn) {
	if e == nil || typeTag == "" || len(methods) == 0 {
		return
	}
	ApplyBuiltinMethodDocs(typeTag, methods)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.builtinsFrozen.Load() || e.frozen.Load() {
		panic(fmt.Sprintf("cannot register builtin methods for %s on frozen environment frame", typeTag))
	}
	if e.builtinMethods == nil {
		e.builtinMethods = make(map[string]map[string]*TypeFn)
	}
	if e.root != nil && e.root != e {
		e.hasLocalBuiltins = true
	}
	tbl, ok := e.builtinMethods[typeTag]
	if !ok {
		tbl = make(map[string]*TypeFn, len(methods))
		e.builtinMethods[typeTag] = tbl
	}
	for name, m := range methods {
		tbl[name] = m
	}
}

// GetBuiltinMethod looks up a built-in type function for typeTag.
// When no child frame has registered local built-in methods (the normal case),
// it checks the root frame directly in O(1) without walking the scope chain.
func (e *Environment) GetBuiltinMethod(typeTag, name string) (*TypeFn, bool) {
	if e == nil {
		return nil, false
	}
	if r := e.root; r != nil && !e.hasLocalBuiltins {
		if r.builtinsFrozen.Load() || r.frozen.Load() {
			if tbl, ok := r.builtinMethods[typeTag]; ok {
				m, exists := tbl[name]
				return m, exists
			}
			return nil, false
		}
		r.mu.RLock()
		var m *TypeFn
		var exists bool
		if tbl, ok := r.builtinMethods[typeTag]; ok {
			m, exists = tbl[name]
		}
		r.mu.RUnlock()
		return m, exists
	}
	for cur := e; cur != nil; {
		if cur.builtinsFrozen.Load() || cur.frozen.Load() {
			if tbl, ok := cur.builtinMethods[typeTag]; ok {
				if m, exists := tbl[name]; exists {
					return m, true
				}
			}
			cur = cur.outer
			continue
		}
		cur.mu.RLock()
		var m *TypeFn
		var exists bool
		if tbl, ok := cur.builtinMethods[typeTag]; ok {
			m, exists = tbl[name]
		}
		next := cur.outer
		cur.mu.RUnlock()
		if exists {
			return m, true
		}
		cur = next
	}
	return nil, false
}

// LocalBuiltinMethods returns a shallow snapshot of built-in type function tables registered
// directly on this frame.
func (e *Environment) LocalBuiltinMethods() map[string]map[string]*TypeFn {
	if !e.builtinsFrozen.Load() && !e.frozen.Load() {
		e.mu.RLock()
		defer e.mu.RUnlock()
	}
	if len(e.builtinMethods) == 0 {
		return nil
	}
	out := make(map[string]map[string]*TypeFn, len(e.builtinMethods))
	for tag, tbl := range e.builtinMethods {
		cp := make(map[string]*TypeFn, len(tbl))
		for name, m := range tbl {
			cp[name] = m
		}
		out[tag] = cp
	}
	return out
}

// RegisterProtocol records a protocol whose impls are visible in this scope
// (e.g. from an imported module) without binding its name into store.
func (e *Environment) RegisterProtocol(p *Protocol) {
	if p == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.frozen.Load() {
		panic("cannot register protocol on frozen environment frame")
	}
	for _, existing := range e.protocols {
		if existing == p {
			return
		}
	}
	e.protocols = append(e.protocols, p)
}

// UnregisterProtocol removes p from this frame's local protocol registry.
func (e *Environment) UnregisterProtocol(p *Protocol) {
	if p == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.frozen.Load() {
		panic("cannot unregister protocol on frozen environment frame")
	}
	if len(e.protocols) == 0 {
		return
	}
	kept := e.protocols[:0]
	for _, existing := range e.protocols {
		if existing != p {
			kept = append(kept, existing)
		}
	}
	e.protocols = kept
}

// HideProtocol suppresses an outer-frame protocol from AllProtocols lookups
// within this frame (used by staged REPL redefinition).
func (e *Environment) HideProtocol(p *Protocol) {
	if p == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.frozen.Load() {
		panic("cannot hide protocol on frozen environment frame")
	}
	if e.hiddenProtos == nil {
		e.hiddenProtos = make(map[*Protocol]bool)
	}
	e.hiddenProtos[p] = true
}

// LocalHiddenProtocols returns a shallow snapshot of protocols suppressed on this frame.
func (e *Environment) LocalHiddenProtocols() map[*Protocol]bool {
	if !e.frozen.Load() {
		e.mu.RLock()
		defer e.mu.RUnlock()
	}
	if len(e.hiddenProtos) == 0 {
		return nil
	}
	out := make(map[*Protocol]bool, len(e.hiddenProtos))
	for p, v := range e.hiddenProtos {
		out[p] = v
	}
	return out
}

// LocalProtocols returns a snapshot slice of protocols registered directly on this frame.
func (e *Environment) LocalProtocols() []*Protocol {
	if !e.frozen.Load() {
		e.mu.RLock()
		defer e.mu.RUnlock()
	}
	if len(e.protocols) == 0 {
		return nil
	}
	out := make([]*Protocol, len(e.protocols))
	copy(out, e.protocols)
	return out
}

// AllProtocols returns all distinct *Protocol values visible across this environment chain
// (directly bound, registered via import, or attached to bound modules).
func (e *Environment) AllProtocols() []*Protocol {
	seen := make(map[*Protocol]bool)
	hidden := make(map[*Protocol]bool)
	seenBuiltin := make(map[string]bool)
	var out []*Protocol
	add := func(p *Protocol) {
		if p == nil || hidden[p] || seen[p] {
			return
		}
		if kind := p.BuiltinKind(); kind != "" {
			if seenBuiltin[kind] {
				return
			}
			seenBuiltin[kind] = true
		}
		seen[p] = true
		out = append(out, p)
	}
	for cur := e; cur != nil; {
		locked := !cur.frozen.Load()
		if locked {
			cur.mu.RLock()
		}
		for p := range cur.hiddenProtos {
			hidden[p] = true
		}
		for _, p := range cur.protocols {
			add(p)
		}
		for _, node := range cur.store {
			if p, ok := node.(*Protocol); ok {
				add(p)
			}
		}
		for _, node := range cur.store {
			if mod, ok := node.(*Module); ok {
				for _, p := range mod.Protocols {
					add(p)
				}
			}
		}
		next := cur.outer
		if locked {
			cur.mu.RUnlock()
		}
		cur = next
	}
	return out
}

// Get looks up name walking outward from the current frame to the root Environment.
func (e *Environment) Get(name string) (Node, bool) {
	for cur := e; cur != nil; {
		if cur.frozen.Load() {
			if obj, ok := cur.store[name]; ok {
				return obj, true
			}
			cur = cur.outer
			continue
		}
		cur.mu.RLock()
		obj, ok := cur.store[name]
		next := cur.outer
		cur.mu.RUnlock()
		if ok {
			return obj, true
		}
		cur = next
	}
	return nil, false
}

func (e *Environment) GetLocal(name string) (Node, bool) {
	if e.frozen.Load() {
		obj, ok := e.store[name]
		return obj, ok
	}
	e.mu.RLock()
	obj, ok := e.store[name]
	e.mu.RUnlock()
	return obj, ok
}

// Set binds name to val in the current environment frame.
// All bindings (values, functions, builtins, types, protocols, protocol methods,
// macros, modules) live uniformly in store and cannot be redefined in the same frame.
func (e *Environment) Set(name string, val Node) (Node, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.frozen.Load() {
		return nil, fmt.Errorf("cannot modify frozen environment frame (binding '%s')", name)
	}
	if _, exists := e.store[name]; exists {
		return nil, fmt.Errorf("redefinition of '%s'", name)
	}
	e.store[name] = val
	return val, nil
}

// SetUnshared binds name to val on a newly created, not-yet-shared environment frame
// without acquiring its mutex.
func (e *Environment) SetUnshared(name string, val Node) (Node, error) {
	if e.frozen.Load() {
		return nil, fmt.Errorf("cannot modify frozen environment frame (binding '%s')", name)
	}
	if e.store == nil {
		e.store = make(map[string]Node, 4)
	}
	if _, exists := e.store[name]; exists {
		return nil, fmt.Errorf("redefinition of '%s'", name)
	}
	e.store[name] = val
	return val, nil
}

func (e *Environment) Unset(name string) {
	e.mu.Lock()
	if e.frozen.Load() {
		e.mu.Unlock()
		panic(fmt.Sprintf("cannot unset '%s' on frozen environment frame", name))
	}
	delete(e.store, name)
	delete(e.bindingDocs, name)
	e.mu.Unlock()
}

func (e *Environment) SetPendingDoc(doc string, tok *tokens.Token) {
	e.mu.Lock()
	e.pendingDoc = &PendingDoc{Text: doc, Token: tok}
	e.mu.Unlock()
}

func (e *Environment) SetPendingDocState(pd *PendingDoc) {
	e.mu.Lock()
	if pd == nil {
		e.pendingDoc = nil
	} else {
		cp := *pd
		e.pendingDoc = &cp
	}
	e.mu.Unlock()
}

func (e *Environment) SetPendingDocTargetAnno(name string) {
	e.mu.Lock()
	if e.pendingDoc != nil {
		e.pendingDoc.TargetAnno = name
	}
	e.mu.Unlock()
}

func (e *Environment) PendingDoc() *PendingDoc {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.pendingDoc == nil {
		return nil
	}
	cp := *e.pendingDoc
	return &cp
}

func (e *Environment) PopPendingDoc() (*PendingDoc, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.pendingDoc == nil {
		return nil, false
	}
	pd := e.pendingDoc
	e.pendingDoc = nil
	return pd, true
}

func (e *Environment) ClearPendingDoc() {
	e.mu.Lock()
	e.pendingDoc = nil
	e.mu.Unlock()
}

func (e *Environment) SetBindingDoc(name, doc string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.bindingDocs == nil {
		e.bindingDocs = make(map[string]string)
	}
	e.bindingDocs[name] = doc
}

func (e *Environment) GetBindingDoc(name string) (string, bool) {
	for cur := e; cur != nil; {
		cur.mu.RLock()
		doc, ok := cur.bindingDocs[name]
		next := cur.outer
		cur.mu.RUnlock()
		if ok {
			return doc, true
		}
		cur = next
	}
	return "", false
}

func (e *Environment) LocalBindingDocs() map[string]string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if len(e.bindingDocs) == 0 {
		return nil
	}
	out := make(map[string]string, len(e.bindingDocs))
	for k, v := range e.bindingDocs {
		out[k] = v
	}
	return out
}

func (e *Environment) SetAnno(name string, t TypeAsserter) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.annotations == nil {
		e.annotations = make(map[string]TypeAsserter)
	}
	if _, exists := e.annotations[name]; exists {
		return fmt.Errorf("duplicate unconsumed annotation for '%s'", name)
	}
	e.annotations[name] = t
	return nil
}

func (e *Environment) PopAnno(name string) (TypeAsserter, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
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

// Frames returns the environment chain ordered from outermost to innermost.
func (e *Environment) Frames() []*Environment {
	var rev []*Environment
	for cur := e; cur != nil; {
		rev = append(rev, cur)
		if cur.frozen.Load() {
			cur = cur.outer
			continue
		}
		cur.mu.RLock()
		next := cur.outer
		cur.mu.RUnlock()
		cur = next
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

// LocalStore returns a shallow snapshot of the current frame's binding map.
func (e *Environment) LocalStore() map[string]Node {
	if !e.frozen.Load() {
		e.mu.RLock()
		defer e.mu.RUnlock()
	}
	out := make(map[string]Node, len(e.store))
	for k, v := range e.store {
		out[k] = v
	}
	return out
}

// LocalAnnos returns a shallow snapshot of the current frame's pending annotations map (may be nil).
func (e *Environment) LocalAnnos() map[string]TypeAsserter {
	if !e.frozen.Load() {
		e.mu.RLock()
		defer e.mu.RUnlock()
	}
	if len(e.annotations) == 0 {
		return nil
	}
	out := make(map[string]TypeAsserter, len(e.annotations))
	for k, v := range e.annotations {
		out[k] = v
	}
	return out
}

// ReplaceFrame replaces any reference to oldFrame in e's environment chain with
// newFrame, returning the updated head frame. Used by REPL staging when committing
// closures so they attach directly to the live session environment.
func (e *Environment) ReplaceFrame(oldFrame, newFrame *Environment) *Environment {
	if e == nil {
		return nil
	}
	if e == oldFrame {
		return newFrame
	}
	newRoot := newFrame
	if newFrame != nil && newFrame.root != nil {
		newRoot = newFrame.root
	}
	for cur := e; cur != nil; {
		cur.mu.Lock()
		next := cur.outer
		if next == oldFrame {
			cur.outer = newFrame
			cur.root = newRoot
			cur.mu.Unlock()
			break
		}
		cur.mu.Unlock()
		cur = next
	}
	return e
}

// NewEnvironment creates a root runtime Environment pre-populated with all built-in
// type singletons (Int, Str, Bytes, Bool, Nil, Symbol, Keyword, Expr, List, Vec, Struct)
// and prelude types (Option/None/Some, Result/Ok/Error, Ordering, Utf8Error, MacroError),
// and ensures ConnectCircularReferences has wired Expr's recursive container variants.
func NewEnvironment() *Environment {
	ConnectCircularReferences()
	env := &Environment{
		store: map[string]Node{
			"Int":        AIntType,
			"Float":      AFloatType,
			"Str":        AStrType,
			"Bytes":      ABytesType,
			"Bool":       ABoolType,
			"Nil":        NilValue(),
			"Symbol":     ASymbolType,
			"Keyword":    AKeywordType,
			"Expr":       ExpType,
			"List":       AListType,
			"Vec":        AVecType,
			"Map":        AMapType,
			"Struct":     AAnyStructType,
			"Option":     OptionDef,
			"None":       NoneValue(),
			"Some":       SomeConstructor(),
			"Result":     ResultDef,
			"Ok":         OkConstructor(),
			"Error":      ErrorConstructor(),
			"Ordering":   OrderingType(),
			"Less":       LessValue(),
			"Equal":      EqualValue(),
			"Greater":    GreaterValue(),
			"Utf8Error":  Utf8ErrorType(),
			"MacroError": MacroErrorType(),
		},
	}
	env.root = env
	return env
}

func ExtendEnvironment(env *Environment) *Environment {
	return ExtendEnvironmentWithCap(env, 0)
}

// ExtendEnvironmentWithCap creates a child Environment pre-sized for capHint bindings.
func ExtendEnvironmentWithCap(env *Environment, capHint int) *Environment {
	var root *Environment
	var hasLocalBuiltins bool
	if env != nil {
		root = env.root
		if root == nil {
			root = env
		}
		hasLocalBuiltins = env.hasLocalBuiltins
	}
	var store map[string]Node
	if capHint > 0 {
		store = make(map[string]Node, capHint)
	} else {
		store = make(map[string]Node)
	}
	return &Environment{
		store:            store,
		hasLocalBuiltins: hasLocalBuiltins,
		root:             root,
		outer:            env,
	}
}
