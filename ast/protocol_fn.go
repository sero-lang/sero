package ast

import (
	"fmt"
	"strings"

	"github.com/sero-lang/sero/tokens"
)

// ProtocolNativeFn is a Go-backed implementation for a built-in protocol method.
// Receiving the live *ProtocolFn keeps recursive container dispatch safe under REPL staging.
type ProtocolNativeFn func(pf *ProtocolFn, args []Node, env *Environment) (Node, error)

// ProtocolImpl holds one concrete method implementation registered onto a ProtocolFn.
type ProtocolImpl struct {
	Fn              *Fn
	NativeFn        ProtocolNativeFn
	Sig             *FnType
	DispatchTypes   []TypeAsserter
	DispatchKey     string
	ExactKey        string
	DictConstraints []*TypeConstraint // leading witness dict constraints expected by Fn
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
	return &ProtocolFnType{Fn: pf}
}

// BuildProtocolImpl constructs a ProtocolImpl from a concrete signature and optional Fn.
func (pf *ProtocolFn) BuildProtocolImpl(fn *Fn, sig *FnType) *ProtocolImpl {
	return pf.BuildProtocolImplForTargets(fn, sig, nil)
}

// BuildProtocolImplForTargets constructs a ProtocolImpl from a signature, optional Fn,
// and impl head targetTypes (used as DispatchTypes for receiver-less associated methods).
func (pf *ProtocolFn) BuildProtocolImplForTargets(fn *Fn, sig *FnType, targetTypes []TypeAsserter) *ProtocolImpl {
	var dispatchTypes []TypeAsserter
	if len(pf.Spec.DispatchIndices) == 0 && len(targetTypes) > 0 {
		dispatchTypes = make([]TypeAsserter, len(targetTypes))
		copy(dispatchTypes, targetTypes)
	} else {
		dispatchTypes = make([]TypeAsserter, len(pf.Spec.DispatchIndices))
		for i, argIdx := range pf.Spec.DispatchIndices {
			dispatchTypes[i] = sig.Args[argIdx]
		}
	}
	exactParts := make([]string, len(dispatchTypes))
	allExact := len(dispatchTypes) > 0
	for i, dt := range dispatchTypes {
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
			dt := impl.DispatchTypes[i]
			if pf.Protocol != nil && pf.Protocol.IsBuiltin() && dt == AAnyStructType {
				if _, ok := args[idx].(*Struct); !ok {
					matched = false
					break
				}
				continue
			}
			if !MatchesValue(dt, args[idx]) {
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
// argument types (or target impl head types for associated methods) using Option P1.
func (pf *ProtocolFn) ResolveStatic(dispatchArgTypes []TypeAsserter) (*ProtocolImpl, error) {
	expectedLen := len(pf.Spec.DispatchIndices)
	isAssoc := pf.Spec.IsAssociated()
	if isAssoc {
		expectedLen = len(pf.Protocol.TypeParams)
	}
	if len(dispatchArgTypes) != expectedLen {
		return nil, fmt.Errorf("%s: internal dispatch arity mismatch", pf.Name)
	}

	// Fast path: O(1) ExactImpls lookup.
	allExact := len(dispatchArgTypes) > 0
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

	// Exact structural dispatch key match (handles concrete Union targets like `impl FromJson Json`).
	if impl, ok := pf.ByDispatchKey[TupleTypeKey(dispatchArgTypes)]; ok {
		return impl, nil
	}

	// Fallback path: scan FallbackImpls with strictNominal=true.
	var matches []*ProtocolImpl
	for _, impl := range pf.FallbackImpls {
		matched := true
		for i, argType := range dispatchArgTypes {
			pat := impl.DispatchTypes[i]
			if isAssoc {
				if _, isUnion := pat.(*Union); isUnion {
					if TypeKey(argType) != TypeKey(pat) {
						matched = false
						break
					}
					continue
				}
			}
			if !MatchesDispatchPattern(argType, pat) {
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

// pickMostSpecificImpl selects the single ProtocolImpl in matches whose DispatchTypes
// strictly dominate every other candidate via CompareSignatureSpecificity.
// Returns an ambiguity error if no unique most-specific impl exists.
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
			if p, ok := expected.Args[idx].(*Protocol); !ok || !p.SameIdentity(pf.Protocol) {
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
