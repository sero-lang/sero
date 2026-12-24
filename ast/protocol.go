package ast

import (
	"fmt"

	"github.com/sero-lang/sero/tokens"
)

// ProtocolMethodSpec stores the raw signature template (and optional default
// implementation) for one method declared in a protocol.
type ProtocolMethodSpec struct {
	Name              string
	NameToken         *tokens.Token
	Doc               string
	RawArgs           *Vector
	RawReturn         Node
	RawWhere          *List
	TemplateSig       *FnType // pre-evaluated signature in defining module env (proto params as TypeVars)
	DispatchIndices   []int
	MinArity          int
	IsVariadic        bool
	CrossVariantFalse bool             // built-in Eq.= returns false when runtime union variants differ
	DefaultFn         *Fn              // optional default method closure (from `defn` inside `protocol`)
	DefaultNativeFn   ProtocolNativeFn // optional Go-backed default method (e.g. built-in Ord.<, <=, >, >=, min, max)
}

// HasDefault reports whether this protocol method provides a default implementation
// that `impl` blocks inherit automatically if omitted.
func (s *ProtocolMethodSpec) HasDefault() bool {
	return s != nil && (s.DefaultFn != nil || s.DefaultNativeFn != nil)
}

// IsAssociated reports whether this protocol method takes no protocol type parameter
// in its argument list and is therefore invoked via `Type.method` rather than `val.method`.
func (s *ProtocolMethodSpec) IsAssociated() bool {
	return s != nil && len(s.DispatchIndices) == 0
}

// ProtocolImplRule records one `impl` block's head types and optional `where`
// constraints (e.g. `impl Printable (List a) where (Printable a)`).
// Concrete impls have empty TypeParams and Constraints.
type ProtocolImplRule struct {
	TypeParams  []string
	Args        []TypeAsserter
	Constraints []*TypeConstraint
	TupleKey    string
}

// Protocol represents a named protocol (interface/typeclass) declaration:
//
//	protocol Printable [a]
//		anno show [a] Str
//		anno describe [a Str] Str
//
// A 1-parameter Protocol also implements TypeAsserter so it can be used directly
// in anno signatures and match patterns under strict nominal dispatch.
type Protocol struct {
	Token            *tokens.Token
	Name             *Symbol
	Doc              string
	PackageID        string // canonical package path owning this protocol (e.g. "core", "github.com/org/pkg", or "")
	ModuleKey        string // canonical module cache key where defined (empty for top-level/prelude defs)
	TypeParams       []*Symbol
	SuperConstraints []*TypeConstraint
	MethodList       []*ProtocolMethodSpec
	Methods          map[string]*ProtocolMethodSpec
	Fns              map[string]*ProtocolFn
	ExactTypes       map[string]bool
	FallbackTypes    []TypeAsserter
	ImplTypeKeys     map[string]bool
	ImplTuples       [][]TypeAsserter
	ImplRules        []*ProtocolImplRule
	IsBuiltinEq      bool
	IsBuiltinToStr   bool
	IsBuiltinOrd     bool
	IsBuiltinHash    bool
}

// SameIdentity reports whether p and other refer to the same protocol definition
// (accounting for Phase-2 clones and built-in prelude protocol merging, while
// keeping same-name protocols from different modules/packages distinct).
func (p *Protocol) SameIdentity(other *Protocol) bool {
	if p == other {
		return true
	}
	if p == nil || other == nil {
		return false
	}
	if p.BuiltinKind() != "" || other.BuiltinKind() != "" {
		return p.BuiltinKind() == other.BuiltinKind()
	}
	if p.Name == nil || other.Name == nil {
		return false
	}
	return p.ModuleKey == other.ModuleKey && p.Name.Value == other.Name.Value
}

// BuiltinKind returns the canonical identity for built-in prelude protocols
// ("Eq", "ToStr", "Ord", "Hash"), or "" for user-defined protocols.
func (p *Protocol) BuiltinKind() string {
	if p == nil {
		return ""
	}
	if p.IsBuiltinEq {
		return "Eq"
	}
	if p.IsBuiltinToStr {
		return "ToStr"
	}
	if p.IsBuiltinOrd {
		return "Ord"
	}
	if p.IsBuiltinHash {
		return "Hash"
	}
	return ""
}

// IsSingleDispatch reports whether p is a 1-parameter protocol whose methods
// all dispatch solely on argument 0 (making existential values of type p sound
// to pass wherever `where (p a)` is required, e.g. Reader/Writer/Closer).
func (p *Protocol) IsSingleDispatch() bool {
	if p == nil || len(p.TypeParams) != 1 {
		return false
	}
	for _, spec := range p.MethodList {
		if len(spec.DispatchIndices) != 1 || spec.DispatchIndices[0] != 0 {
			return false
		}
	}
	return true
}

// HasAssociatedMethod reports whether p declares at least one receiver-less
// associated protocol method (`len(spec.DispatchIndices) == 0`).
func (p *Protocol) HasAssociatedMethod() bool {
	if p == nil {
		return false
	}
	for _, spec := range p.MethodList {
		if spec.IsAssociated() {
			return true
		}
	}
	return false
}

// NeedsDict reports whether constraints on p require Phase 2→3 witness dictionary
// passing (true when p or any transitive super-protocol declares an associated method).
func (p *Protocol) NeedsDict() bool {
	return p.needsDictRec(make(map[*Protocol]bool))
}

func (p *Protocol) needsDictRec(seen map[*Protocol]bool) bool {
	if p == nil || seen[p] {
		return false
	}
	seen[p] = true
	if p.HasAssociatedMethod() {
		return true
	}
	for _, sc := range p.SuperConstraints {
		if sc != nil && sc.Protocol != nil && sc.Protocol.needsDictRec(seen) {
			return true
		}
	}
	return false
}

// IsBuiltin reports whether p is a built-in prelude protocol (`Eq`, `ToStr`, `Ord`, `Hash`) with
// cross-module merging, field-wise unnamed Struct support, and empty-container discharge.
func (p *Protocol) IsBuiltin() bool {
	return p != nil && (p.IsBuiltinEq || p.IsBuiltinToStr || p.IsBuiltinOrd || p.IsBuiltinHash)
}

func (p *Protocol) String() string {
	return p.Name.String()
}

func (p *Protocol) TokenLiteral() string {
	if p.Token != nil {
		return p.Token.Literal
	}
	return p.Name.String()
}

func (p *Protocol) GetToken() *tokens.Token {
	return p.Token
}

func (p *Protocol) SetType(t TypeAsserter) {
	// no-op
}

func (p *Protocol) GetType() TypeAsserter {
	return p
}

func (p *Protocol) ConstructType(node Node) error {
	return fmt.Errorf("cannot construct protocol %s directly; construct a concrete implementing type", p.Name.Value)
}

func (p *Protocol) AssertType(node Node) (Node, error) {
	if len(p.TypeParams) != 1 {
		return nil, fmt.Errorf("multi-parameter protocol %s cannot be used as a single-value type", p.Name.Value)
	}
	if p.HasImplForValue(node) {
		return node, nil
	}
	return nil, fmt.Errorf("type %s does not implement protocol %s", DescribeValueType(node), p.Name.Value)
}

// ZeroValue returns nil because existential protocol types have no implicit default value;
// struct fields of protocol type must always be explicitly initialized.
func (p *Protocol) ZeroValue() Node {
	return nil
}

// RegisterImplType records a concrete impl type tuple on the protocol.
func (p *Protocol) RegisterImplType(concreteTypes []TypeAsserter) {
	p.RegisterImplRule(nil, concreteTypes, nil)
}

// RegisterImplRule records a concrete or blanket/generic impl rule on the protocol.
func (p *Protocol) RegisterImplRule(typeParams []string, argTypes []TypeAsserter, constraints []*TypeConstraint) {
	if p.ImplTypeKeys == nil {
		p.ImplTypeKeys = make(map[string]bool)
	}
	tupleKey := TupleTypeKey(argTypes)
	p.ImplTypeKeys[tupleKey] = true
	tupleCopy := make([]TypeAsserter, len(argTypes))
	copy(tupleCopy, argTypes)
	p.ImplTuples = append(p.ImplTuples, tupleCopy)
	p.ImplRules = append(p.ImplRules, &ProtocolImplRule{
		TypeParams:  append([]string(nil), typeParams...),
		Args:        tupleCopy,
		Constraints: append([]*TypeConstraint(nil), constraints...),
		TupleKey:    tupleKey,
	})

	// Only concrete (non-generic) 1-param impls go into ExactTypes / FallbackTypes.
	// Blanket impls with TypeParams are checked recursively via ImplRules.
	if len(typeParams) == 0 && len(p.TypeParams) == 1 && len(argTypes) == 1 {
		t := argTypes[0]
		if tag, ok := ExactTagForType(t); ok {
			if p.ExactTypes == nil {
				p.ExactTypes = make(map[string]bool)
			}
			p.ExactTypes[tag] = true
		} else {
			p.FallbackTypes = append(p.FallbackTypes, t)
		}
	}
}

// HasImplForType checks statically whether type t implements this 1-parameter protocol
// under strict nominal dispatch (concrete impls; blanket impls with `where` constraints
// are solved recursively by typechecker.checkConcreteConstraint).
func (p *Protocol) HasImplForType(t TypeAsserter) bool {
	return p.hasImplForTypeRec(t, make(map[*Union]bool))
}

func (p *Protocol) hasImplForTypeRec(t TypeAsserter, seen map[*Union]bool) bool {
	if len(p.TypeParams) != 1 || t == nil {
		return false
	}
	// For built-in protocols (Eq, ToStr), concrete unnamed structs defer to
	// typechecker.checkConstraintRec so every field type is verified recursively
	// (including blanket container/nominal impls).
	if p.IsBuiltin() {
		if st, ok := t.(*StructType); ok && st.Entries != nil {
			return false
		}
	}
	if tag, ok := ExactTagForType(t); ok {
		if p.ExactTypes[tag] {
			return true
		}
	}
	for _, ft := range p.FallbackTypes {
		if IsAssignableTo(t, ft) {
			return true
		}
	}
	// If t is a Union, it implements the protocol if every variant implements the protocol.
	if u, ok := t.(*Union); ok && len(u.Variants) > 0 {
		if seen[u] {
			return true
		}
		seen[u] = true
		defer delete(seen, u)
		for _, v := range u.Variants {
			if !p.hasImplForTypeRec(v, seen) {
				return false
			}
		}
		return true
	}
	return false
}

// HasImplForValue checks at runtime whether value n implements this 1-parameter protocol
// under strict nominal dispatch, including blanket impl rules.
func (p *Protocol) HasImplForValue(n Node) bool {
	if len(p.TypeParams) != 1 || n == nil {
		return false
	}
	// For built-in protocols (Eq, ToStr), unnamed structs must have all field values satisfy p.
	if p.IsBuiltin() {
		if s, ok := n.(*Struct); ok {
			for _, entry := range s.Entries {
				if !p.HasImplForValue(entry.Value) {
					return false
				}
			}
			return true
		}
	}
	if tag, exact := RuntimeTypeTag(n); exact {
		if p.ExactTypes[tag] {
			return true
		}
	}
	for _, ft := range p.FallbackTypes {
		if MatchesValue(ft, n) {
			return true
		}
	}
	for _, rule := range p.ImplRules {
		if len(rule.TypeParams) == 0 || len(rule.Args) != 1 {
			continue
		}
		if runtimeValueMatchesBlanketRule(rule, n) {
			return true
		}
	}
	// Cross-module built-in protocol fallback for caller-defined nominal/enum values.
	if kind := p.BuiltinKind(); kind != "" && len(p.MethodList) > 0 {
		methodName := p.MethodList[0].Name
		var hostMethods map[string][]*ProtocolFn
		switch v := n.(type) {
		case *NominalValue:
			if v.Def != nil {
				hostMethods = v.Def.ProtocolMethods
			}
		case *EnumValue:
			if v.Def != nil {
				hostMethods = v.Def.ProtocolMethods
			}
		}
		for _, pf := range hostMethods[methodName] {
			if pf != nil && pf.Protocol != nil && pf.Protocol != p && pf.Protocol.BuiltinKind() == kind {
				if pf.Protocol.HasImplForValue(n) {
					return true
				}
			}
		}
	}
	return false
}

func runtimeValueMatchesBlanketRule(rule *ProtocolImplRule, n Node) bool {
	if !MatchesValue(rule.Args[0], n) {
		return false
	}
	if len(rule.Constraints) == 0 {
		return true
	}
	// Collect runtime values bound to each type variable in rule.Args[0] and verify constraints.
	varValues := make(map[string][]Node)
	collectRuntimeVarValues(rule.Args[0], n, varValues)
	for _, cs := range rule.Constraints {
		if cs.Protocol == nil || len(cs.Args) != 1 {
			continue
		}
		if tv, ok := cs.Args[0].(*TypeVar); ok {
			for _, v := range varValues[tv.Name] {
				if !cs.Protocol.HasImplForValue(v) {
					return false
				}
			}
		}
	}
	return true
}

func collectRuntimeVarValues(pattern TypeAsserter, val Node, out map[string][]Node) {
	if pattern == nil || val == nil {
		return
	}
	switch p := pattern.(type) {
	case *TypeVar:
		out[p.Name] = append(out[p.Name], val)
	case *ListType:
		if l, ok := val.(*List); ok && p.ElementType != nil {
			for _, elem := range l.Value {
				collectRuntimeVarValues(p.ElementType, elem, out)
			}
		}
	case *VecType:
		if v, ok := val.(*Vector); ok && p.ElementType != nil {
			for _, elem := range v.Value {
				collectRuntimeVarValues(p.ElementType, elem, out)
			}
		}
	case *VecLiteralType:
		if v, ok := val.(*Vector); ok && len(v.Value) == len(p.ElementType) {
			for i, elem := range v.Value {
				collectRuntimeVarValues(p.ElementType[i], elem, out)
			}
		}
	case *StructType:
		if s, ok := val.(*Struct); ok && p.Entries != nil {
			for k, ft := range p.Entries {
				if entry, exists := s.Entries[k]; exists {
					collectRuntimeVarValues(ft.Type, entry.Value, out)
				}
			}
		}
	case *MapType:
		if m, ok := val.(*Map); ok {
			for _, bucket := range m.Buckets {
				for _, entry := range bucket {
					collectRuntimeVarValues(p.KeyType, entry.Key, out)
					collectRuntimeVarValues(p.ValueType, entry.Value, out)
				}
			}
		}
	case *NominalType:
		if nv, ok := val.(*NominalValue); ok && nv.Def == p.Def {
			collectRuntimeVarValues(p.InstantiatedBody(), nv.Value, out)
		}
	}
}

// Clone creates an isolated shallow clone of the Protocol and all its ProtocolFn
// dispatch tables so static type checking never mutates runtime protocol state.
func (p *Protocol) Clone() *Protocol {
	cp := &Protocol{
		Token:            p.Token,
		Name:             p.Name,
		Doc:              p.Doc,
		PackageID:        p.PackageID,
		ModuleKey:        p.ModuleKey,
		TypeParams:       p.TypeParams,
		SuperConstraints: append([]*TypeConstraint(nil), p.SuperConstraints...),
		MethodList:       p.MethodList,
		Methods:          p.Methods,
		Fns:              make(map[string]*ProtocolFn, len(p.Fns)),
		ExactTypes:       make(map[string]bool, len(p.ExactTypes)),
		FallbackTypes:    make([]TypeAsserter, len(p.FallbackTypes)),
		ImplTypeKeys:     make(map[string]bool, len(p.ImplTypeKeys)),
		ImplTuples:       make([][]TypeAsserter, len(p.ImplTuples)),
		ImplRules:        append([]*ProtocolImplRule(nil), p.ImplRules...),
		IsBuiltinEq:      p.IsBuiltinEq,
		IsBuiltinToStr:   p.IsBuiltinToStr,
		IsBuiltinOrd:     p.IsBuiltinOrd,
		IsBuiltinHash:    p.IsBuiltinHash,
	}
	for k, v := range p.ExactTypes {
		cp.ExactTypes[k] = v
	}
	copy(cp.FallbackTypes, p.FallbackTypes)
	for k, v := range p.ImplTypeKeys {
		cp.ImplTypeKeys[k] = v
	}
	copy(cp.ImplTuples, p.ImplTuples)
	for name, pf := range p.Fns {
		cp.Fns[name] = pf.cloneWithProtocol(cp)
	}
	return cp
}

// RemoveImpl removes an existing implementation from a cloned Protocol (used by the
// interactive REPL when staging a replacement `impl` without adding branches to hot paths).
func (p *Protocol) RemoveImpl(concreteTypes []TypeAsserter, dispatchKeys map[string]string) {
	if len(p.MethodList) == 0 {
		return
	}

	targetTupleKey := CanonicalTupleTypeKey(concreteTypes)
	removeIdx := make(map[int]bool)
	for i, tuple := range p.ImplTuples {
		if CanonicalTupleTypeKey(tuple) == targetTupleKey {
			removeIdx[i] = true
		}
	}
	for methodName, key := range dispatchKeys {
		pf, ok := p.Fns[methodName]
		if !ok {
			continue
		}
		for i, impl := range pf.AllImpls {
			if impl.DispatchKey == key || CanonicalTupleTypeKey(impl.DispatchTypes) == key {
				removeIdx[i] = true
			}
		}
	}
	if len(removeIdx) == 0 {
		return
	}

	for _, pf := range p.Fns {
		newAll := make([]*ProtocolImpl, 0, len(pf.AllImpls))
		for i, impl := range pf.AllImpls {
			if removeIdx[i] {
				delete(pf.ByDispatchKey, impl.DispatchKey)
				if impl.ExactKey != "" {
					delete(pf.ExactImpls, impl.ExactKey)
				}
				continue
			}
			newAll = append(newAll, impl)
		}
		pf.AllImpls = newAll

		newFallback := make([]*ProtocolImpl, 0, len(pf.FallbackImpls))
		for _, impl := range pf.FallbackImpls {
			if _, stillPresent := pf.ByDispatchKey[impl.DispatchKey]; stillPresent {
				newFallback = append(newFallback, impl)
			}
		}
		pf.FallbackImpls = newFallback
	}

	remainingRules := make([]*ProtocolImplRule, 0, len(p.ImplRules))
	for i, rule := range p.ImplRules {
		if !removeIdx[i] {
			remainingRules = append(remainingRules, rule)
		}
	}
	p.ImplTuples = nil
	p.ImplRules = nil
	p.ImplTypeKeys = make(map[string]bool, len(remainingRules))
	p.ExactTypes = make(map[string]bool, len(remainingRules))
	p.FallbackTypes = nil
	for _, rule := range remainingRules {
		p.RegisterImplRule(rule.TypeParams, rule.Args, rule.Constraints)
	}
}

// CopyImplsFrom atomically replaces this Protocol's implementation tables with those from src
// (used by the interactive REPL to commit a validated staged Protocol clone in place).
func (p *Protocol) CopyImplsFrom(src *Protocol) {
	p.ExactTypes = src.ExactTypes
	p.FallbackTypes = src.FallbackTypes
	p.ImplTypeKeys = src.ImplTypeKeys
	p.ImplTuples = src.ImplTuples
	p.ImplRules = src.ImplRules
	for name, srcPF := range src.Fns {
		if dstPF, ok := p.Fns[name]; ok {
			dstPF.ExactImpls = srcPF.ExactImpls
			dstPF.FallbackImpls = srcPF.FallbackImpls
			dstPF.ByDispatchKey = srcPF.ByDispatchKey
			dstPF.AllImpls = srcPF.AllImpls
		}
	}
}
