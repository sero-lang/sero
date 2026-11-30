package ast

import (
	"fmt"
	"strings"

	"github.com/sero-lang/lm/tokens"
)

// ProtocolMethodSpec stores the raw signature template for one method declared in a protocol.
type ProtocolMethodSpec struct {
	Name              string
	RawArgs           *Vector
	RawReturn         Node
	RawWhere          *List
	DispatchIndices   []int
	MinArity          int
	IsVariadic        bool
	CrossVariantFalse bool // built-in Eq.= returns false when runtime union variants differ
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

func (p *Protocol) ZeroValue() Node {
	return &Nil{Token: &tokens.Token{Type: tokens.NIL, Literal: tokens.NIL}, Type: ANilType}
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
	// For built-in Eq, concrete unnamed structs defer to typechecker.checkConstraintRec
	// so every field type is verified recursively (including blanket container/nominal impls).
	if p.IsBuiltinEq {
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
	// For built-in Eq, unnamed structs must have all field values satisfy Eq.
	if p.IsBuiltinEq {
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
	// Cross-module built-in Eq fallback for caller-defined nominal values.
	if p.IsBuiltinEq {
		if nv, ok := n.(*NominalValue); ok && nv.Def != nil {
			for _, pf := range nv.Def.ProtocolMethods["="] {
				if pf != nil && pf.Protocol != nil && pf.Protocol != p && pf.Protocol.IsBuiltinEq {
					if pf.Protocol.HasImplForValue(n) {
						return true
					}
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

// ProtocolNativeFn is a Go-backed implementation for a built-in protocol method.
// Receiving the live *ProtocolFn keeps recursive container dispatch safe under REPL staging.
type ProtocolNativeFn func(pf *ProtocolFn, args []Node, env *Environment) (Node, error)

// ProtocolImpl holds one concrete method implementation registered onto a ProtocolFn.
type ProtocolImpl struct {
	Fn            *Fn
	NativeFn      ProtocolNativeFn
	Sig           *FnType
	DispatchTypes []TypeAsserter
	DispatchKey   string
	ExactKey      string
}

// ProtocolFn is the callable runtime node bound for each method of a Protocol.
type ProtocolFn struct {
	Token         *tokens.Token
	Name          string
	Protocol      *Protocol
	Spec          *ProtocolMethodSpec
	ExactImpls    map[string]*ProtocolImpl
	FallbackImpls []*ProtocolImpl
	ByDispatchKey map[string]*ProtocolImpl
	AllImpls      []*ProtocolImpl
}

func NewProtocolFn(tok *tokens.Token, proto *Protocol, spec *ProtocolMethodSpec) *ProtocolFn {
	return &ProtocolFn{
		Token:         tok,
		Name:          spec.Name,
		Protocol:      proto,
		Spec:          spec,
		ExactImpls:    make(map[string]*ProtocolImpl),
		ByDispatchKey: make(map[string]*ProtocolImpl),
	}
}

func (pf *ProtocolFn) cloneWithProtocol(proto *Protocol) *ProtocolFn {
	cp := &ProtocolFn{
		Token:         pf.Token,
		Name:          pf.Name,
		Protocol:      proto,
		Spec:          pf.Spec,
		ExactImpls:    make(map[string]*ProtocolImpl, len(pf.ExactImpls)),
		FallbackImpls: make([]*ProtocolImpl, len(pf.FallbackImpls)),
		ByDispatchKey: make(map[string]*ProtocolImpl, len(pf.ByDispatchKey)),
		AllImpls:      make([]*ProtocolImpl, len(pf.AllImpls)),
	}
	for k, v := range pf.ExactImpls {
		cp.ExactImpls[k] = v
	}
	copy(cp.FallbackImpls, pf.FallbackImpls)
	for k, v := range pf.ByDispatchKey {
		cp.ByDispatchKey[k] = v
	}
	copy(cp.AllImpls, pf.AllImpls)
	return cp
}

func (pf *ProtocolFn) String() string {
	return fmt.Sprintf("protocol-fn %s", pf.Name)
}

func (pf *ProtocolFn) TokenLiteral() string {
	return pf.Name
}

func (pf *ProtocolFn) GetToken() *tokens.Token {
	return pf.Token
}

func (pf *ProtocolFn) SetType(t TypeAsserter) {
	// no-op
}

func (pf *ProtocolFn) GetType() TypeAsserter {
	return &ProtocolMethodType{Fn: pf}
}

// BuildProtocolImpl constructs a ProtocolImpl from a concrete signature and optional Fn.
func (pf *ProtocolFn) BuildProtocolImpl(fn *Fn, sig *FnType) *ProtocolImpl {
	dispatchTypes := make([]TypeAsserter, len(pf.Spec.DispatchIndices))
	exactParts := make([]string, len(pf.Spec.DispatchIndices))
	allExact := true
	for i, argIdx := range pf.Spec.DispatchIndices {
		dt := sig.Args[argIdx]
		dispatchTypes[i] = dt
		if tag, ok := ExactTagForType(dt); ok {
			exactParts[i] = tag
		} else {
			allExact = false
		}
	}
	exactKey := ""
	if allExact {
		if len(exactParts) == 1 {
			exactKey = exactParts[0]
		} else {
			exactKey = strings.Join(exactParts, "|")
		}
	}
	return &ProtocolImpl{
		Fn:            fn,
		Sig:           sig,
		DispatchTypes: dispatchTypes,
		DispatchKey:   TupleTypeKey(dispatchTypes),
		ExactKey:      exactKey,
	}
}

// HasDispatchKey checks whether an impl with the same dispatch signature already exists.
func (pf *ProtocolFn) HasDispatchKey(dispatchKey string) bool {
	_, exists := pf.ByDispatchKey[dispatchKey]
	return exists
}

// AddImpl registers a validated ProtocolImpl onto pf.
func (pf *ProtocolFn) AddImpl(impl *ProtocolImpl) error {
	if _, exists := pf.ByDispatchKey[impl.DispatchKey]; exists {
		return fmt.Errorf("duplicate implementation of protocol %s method %s for [%s]",
			pf.Protocol.Name.Value, pf.Name, formatTypeList(impl.DispatchTypes))
	}
	pf.ByDispatchKey[impl.DispatchKey] = impl
	pf.AllImpls = append(pf.AllImpls, impl)
	if impl.ExactKey != "" {
		pf.ExactImpls[impl.ExactKey] = impl
	} else {
		pf.FallbackImpls = append(pf.FallbackImpls, impl)
	}
	return nil
}

// CheckArity validates argument count against pf.Spec.
func (pf *ProtocolFn) CheckArity(numArgs int) error {
	if pf.Spec.IsVariadic {
		if numArgs < pf.Spec.MinArity {
			return fmt.Errorf("%s: expected at least %d arguments, got %d", pf.Name, pf.Spec.MinArity, numArgs)
		}
		return nil
	}
	if numArgs != pf.Spec.MinArity {
		return fmt.Errorf("%s: expected %d arguments, got %d", pf.Name, pf.Spec.MinArity, numArgs)
	}
	return nil
}

// Dispatch resolves the concrete ProtocolImpl at runtime using O(1) ExactImpls lookup
// followed by deterministic strict-nominal FallbackImpls resolution (Option P1).
func (pf *ProtocolFn) Dispatch(args []Node) (*ProtocolImpl, error) {
	if err := pf.CheckArity(len(args)); err != nil {
		return nil, err
	}

	// Fast path: O(1) lookup on exact runtime type tags.
	if len(pf.Spec.DispatchIndices) == 1 {
		arg := args[pf.Spec.DispatchIndices[0]]
		if tag, exact := RuntimeTypeTag(arg); exact {
			if impl, ok := pf.ExactImpls[tag]; ok {
				return impl, nil
			}
		}
	} else {
		allExact := true
		var keyParts [4]string
		var parts []string
		if len(pf.Spec.DispatchIndices) <= len(keyParts) {
			parts = keyParts[:len(pf.Spec.DispatchIndices)]
		} else {
			parts = make([]string, len(pf.Spec.DispatchIndices))
		}
		for i, idx := range pf.Spec.DispatchIndices {
			tag, exact := RuntimeTypeTag(args[idx])
			if !exact {
				allExact = false
				break
			}
			parts[i] = tag
		}
		if allExact {
			if impl, ok := pf.ExactImpls[strings.Join(parts, "|")]; ok {
				return impl, nil
			}
		}
	}

	// Slow path: deterministic scan of FallbackImpls (unions, containers, Expr) with strictNominal=true.
	var matches []*ProtocolImpl
	for _, impl := range pf.FallbackImpls {
		matched := true
		for i, idx := range pf.Spec.DispatchIndices {
			if !MatchesValue(impl.DispatchTypes[i], args[idx]) {
				matched = false
				break
			}
		}
		if matched {
			matches = append(matches, impl)
		}
	}

	if len(matches) == 0 {
		got := make([]string, len(pf.Spec.DispatchIndices))
		for i, idx := range pf.Spec.DispatchIndices {
			got[i] = DescribeValueType(args[idx])
		}
		return nil, fmt.Errorf("%s: no implementation of protocol %s for %s%s",
			pf.Name, pf.Protocol.Name.Value, strings.Join(got, " "), pf.formatAvailableImpls())
	}
	if len(matches) == 1 {
		return matches[0], nil
	}

	winner, err := pickMostSpecificImpl(pf.Name, pf.Protocol.Name.Value, matches)
	if err != nil {
		return nil, err
	}
	return winner, nil
}

// ResolveStatic resolves the concrete ProtocolImpl statically from concrete dispatch
// argument types using Option P1 (strict nominal).
func (pf *ProtocolFn) ResolveStatic(dispatchArgTypes []TypeAsserter) (*ProtocolImpl, error) {
	if len(dispatchArgTypes) != len(pf.Spec.DispatchIndices) {
		return nil, fmt.Errorf("%s: internal dispatch arity mismatch", pf.Name)
	}

	// Fast path: O(1) ExactImpls lookup.
	allExact := true
	parts := make([]string, len(dispatchArgTypes))
	for i, dt := range dispatchArgTypes {
		tag, exact := ExactTagForType(dt)
		if !exact {
			allExact = false
			break
		}
		parts[i] = tag
	}
	if allExact {
		key := parts[0]
		if len(parts) > 1 {
			key = strings.Join(parts, "|")
		}
		if impl, ok := pf.ExactImpls[key]; ok {
			return impl, nil
		}
	}

	// Fallback path: scan FallbackImpls with strictNominal=true.
	var matches []*ProtocolImpl
	for _, impl := range pf.FallbackImpls {
		matched := true
		for i, argType := range dispatchArgTypes {
			if !MatchesDispatchPattern(argType, impl.DispatchTypes[i]) {
				matched = false
				break
			}
		}
		if matched {
			matches = append(matches, impl)
		}
	}

	if len(matches) == 0 {
		return nil, fmt.Errorf("%s: no implementation of protocol %s for %s%s",
			pf.Name, pf.Protocol.Name.Value, formatTypeList(dispatchArgTypes), pf.formatAvailableImpls())
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	return pickMostSpecificImpl(pf.Name, pf.Protocol.Name.Value, matches)
}

func pickMostSpecificImpl(fnName, protoName string, matches []*ProtocolImpl) (*ProtocolImpl, error) {
	var best *ProtocolImpl
	for _, cand := range matches {
		dominatesAll := true
		for _, other := range matches {
			if cand == other {
				continue
			}
			if CompareSignatureSpecificity(cand.DispatchTypes, other.DispatchTypes) != 1 {
				dominatesAll = false
				break
			}
		}
		if dominatesAll {
			best = cand
			break
		}
	}
	if best != nil {
		return best, nil
	}
	sigs := make([]string, len(matches))
	for i, m := range matches {
		sigs[i] = fmt.Sprintf("[%s]", formatTypeList(m.DispatchTypes))
	}
	return nil, fmt.Errorf("%s: ambiguous dispatch for protocol %s; matching impls: %s",
		fnName, protoName, strings.Join(sigs, ", "))
}

func (pf *ProtocolFn) formatAvailableImpls() string {
	if len(pf.AllImpls) == 0 {
		return " (no implementations registered)"
	}
	sigs := make([]string, len(pf.AllImpls))
	for i, impl := range pf.AllImpls {
		sigs[i] = formatTypeList(impl.DispatchTypes)
	}
	return fmt.Sprintf(" (available: %s)", strings.Join(sigs, ", "))
}

// SatisfiesFnType checks whether this protocol method can be passed where expected FnType is required.
func (pf *ProtocolFn) SatisfiesFnType(expected *FnType) bool {
	for _, impl := range pf.AllImpls {
		if IsAssignableTo(impl.Sig, expected) {
			return true
		}
	}
	// Also support passing a 1-param protocol method where Fn [Proto ...] Ret is expected
	// when the expected arg at every dispatch index is the protocol itself.
	if len(pf.Protocol.TypeParams) == 1 && !pf.Spec.IsVariadic && len(expected.Args) == pf.Spec.MinArity {
		allMatchProto := true
		for _, idx := range pf.Spec.DispatchIndices {
			if p, ok := expected.Args[idx].(*Protocol); !ok || p.Name.Value != pf.Protocol.Name.Value {
				allMatchProto = false
				break
			}
		}
		if allMatchProto && len(pf.AllImpls) > 0 {
			// Verify every registered impl is compatible with non-dispatch args and return type.
			for _, impl := range pf.AllImpls {
				if !IsAssignableTo(impl.Sig.ReturnType, expected.ReturnType) {
					return false
				}
				for i, expArg := range expected.Args {
					if isDispatchIndex(pf.Spec.DispatchIndices, i) {
						continue
					}
					if !IsAssignableTo(expArg, impl.Sig.Args[i]) {
						return false
					}
				}
			}
			return true
		}
	}
	return false
}

func isDispatchIndex(indices []int, idx int) bool {
	for _, d := range indices {
		if d == idx {
			return true
		}
	}
	return false
}

func formatTypeList(types []TypeAsserter) string {
	names := make([]string, len(types))
	for i, t := range types {
		names[i] = TypeName(t)
	}
	return strings.Join(names, " ")
}

// ProtocolMethodType represents the static type of a first-class protocol method
// reference (e.g. `let f show` or passing `show` to a higher-order function).
type ProtocolMethodType struct {
	Fn *ProtocolFn
}

func (p *ProtocolMethodType) String() string {
	return fmt.Sprintf("(ProtocolMethod %s.%s)", p.Fn.Protocol.Name.Value, p.Fn.Name)
}
func (p *ProtocolMethodType) TokenLiteral() string    { return p.Fn.Name }
func (p *ProtocolMethodType) GetToken() *tokens.Token { return p.Fn.Token }
func (p *ProtocolMethodType) SetType(t TypeAsserter)  {}
func (p *ProtocolMethodType) GetType() TypeAsserter   { return p }
func (p *ProtocolMethodType) ConstructType(n Node) error {
	return fmt.Errorf("cannot construct protocol method type")
}
func (p *ProtocolMethodType) ZeroValue() Node {
	return &Nil{Token: &tokens.Token{Type: tokens.NIL, Literal: tokens.NIL}, Type: ANilType}
}
func (p *ProtocolMethodType) AssertType(n Node) (Node, error) {
	if pf, ok := n.(*ProtocolFn); ok && pf.Name == p.Fn.Name && pf.Protocol.Name.Value == p.Fn.Protocol.Name.Value {
		return pf, nil
	}
	return nil, fmt.Errorf("expected protocol method %s, got %T", p.Fn.Name, n)
}

// FindDispatchIndices inspects a protocol method's raw argument type vector and returns
// the argument positions that reference any symbol in typeParamSet, along with arity info.
func FindDispatchIndices(rawArgs *Vector, typeParamSet map[string]bool) (dispatchIndices []int, minArity int, isVariadic bool, err error) {
	argIdx := 0
	for i := 0; i < len(rawArgs.Value); i++ {
		elem := rawArgs.Value[i]
		if _, isSpread := elem.(*Spread); isSpread {
			if i+1 >= len(rawArgs.Value) {
				return nil, 0, false, fmt.Errorf("expected a type after '..'")
			}
			if i+2 != len(rawArgs.Value) {
				return nil, 0, false, fmt.Errorf("variadic type '..' must be the last argument type")
			}
			if nodeReferencesTypeParam(rawArgs.Value[i+1], typeParamSet) {
				return nil, 0, false, fmt.Errorf("protocol dispatch type parameter cannot appear in variadic '..' position")
			}
			isVariadic = true
			break
		}
		if nodeReferencesTypeParam(elem, typeParamSet) {
			dispatchIndices = append(dispatchIndices, argIdx)
		}
		minArity++
		argIdx++
	}
	return dispatchIndices, minArity, isVariadic, nil
}

func nodeReferencesTypeParam(node Node, typeParamSet map[string]bool) bool {
	if node == nil {
		return false
	}
	switch n := node.(type) {
	case *Symbol:
		return typeParamSet[n.Value]
	case *List:
		for _, elem := range n.Value {
			if nodeReferencesTypeParam(elem, typeParamSet) {
				return true
			}
		}
	case *Vector:
		for _, elem := range n.Value {
			if nodeReferencesTypeParam(elem, typeParamSet) {
				return true
			}
		}
	case *Struct:
		for _, kv := range n.Entries {
			if nodeReferencesTypeParam(kv.Value, typeParamSet) {
				return true
			}
		}
	}
	return false
}
