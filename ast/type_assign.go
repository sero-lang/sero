package ast

import (
	"fmt"

	"github.com/sero-lang/sero/tokens"
)

type typePair struct {
	a TypeAsserter
	b TypeAsserter
}

// IsAssignableTo reports whether a value of static type actual can be used where
// expected is required. Nominal types (`struct` and `type`) are always strictly
// distinct from their underlying representations and from each other.
func IsAssignableTo(actual, expected TypeAsserter) bool {
	return isAssignableRec(actual, expected, false, make(map[typePair]bool))
}

// MatchesDispatchPattern checks whether actual matches a protocol dispatch pattern,
// treating any *TypeVar inside pattern as a wildcard (full unification runs
// immediately afterward in typechecker).
func MatchesDispatchPattern(actual, pattern TypeAsserter) bool {
	return isAssignableRec(actual, pattern, true, make(map[typePair]bool))
}

func isEmptyContainerType(t TypeAsserter) bool {
	if lt, ok := t.(*ListType); ok && lt.ElementType == nil {
		return true
	}
	if vl, ok := t.(*VecLiteralType); ok && len(vl.ElementType) == 0 {
		return true
	}
	if et, ok := t.(*EnumType); ok && HasWildcardTypeArgs(et) {
		return true
	}
	return false
}

func isAssignableRec(actual, expected TypeAsserter, wildcardPatternVars bool, seen map[typePair]bool) bool {
	if actual == nil || expected == nil {
		return false
	}
	if actual == expected {
		return true
	}
	if IsErrorType(actual) || IsErrorType(expected) {
		return true
	}
	if wildcardPatternVars {
		if _, ok := expected.(*TypeVar); ok {
			return true
		}
	}

	pair := typePair{actual, expected}
	if seen[pair] {
		return true
	}
	seen[pair] = true
	defer delete(seen, pair)

	// Source is a Union (including ExpType): every variant must satisfy expected.
	if actUnion, ok := actual.(*Union); ok {
		for _, v := range actUnion.Variants {
			if !isAssignableRec(v, expected, wildcardPatternVars, seen) {
				return false
			}
		}
		return true
	}

	// Target is a Union (including ExpType): source must satisfy at least one variant.
	if expUnion, ok := expected.(*Union); ok {
		for _, v := range expUnion.Variants {
			if isAssignableRec(actual, v, wildcardPatternVars, seen) {
				return true
			}
		}
		return false
	}

	// Target is a 1-parameter Protocol constraint (strict nominal).
	if expProto, ok := expected.(*Protocol); ok {
		if len(expProto.TypeParams) != 1 {
			return false
		}
		if actProto, ok := actual.(*Protocol); ok && actProto.SameIdentity(expProto) {
			return true
		}
		return expProto.HasImplForType(actual)
	}

	// Target is a NominalType (`struct` or `type`).
	if expNT, ok := expected.(*NominalType); ok {
		actNT, ok := actual.(*NominalType)
		if !ok || actNT.Def != expNT.Def || len(actNT.TypeArgs) != len(expNT.TypeArgs) {
			return false
		}
		for i := range expNT.TypeArgs {
			if wildcardPatternVars || !expNT.Def.IsStruct {
				if !isAssignableRec(actNT.TypeArgs[i], expNT.TypeArgs[i], wildcardPatternVars, seen) {
					return false
				}
			} else {
				// Mutable nominal structs are invariant in their type arguments
				// (except upgrading empty container literals like '() or []).
				if !isAssignableRec(actNT.TypeArgs[i], expNT.TypeArgs[i], false, seen) {
					return false
				}
				if !isEmptyContainerType(actNT.TypeArgs[i]) && !isAssignableRec(expNT.TypeArgs[i], actNT.TypeArgs[i], false, seen) {
					return false
				}
			}
		}
		return true
	}

	// Target is an EnumType (`enum`).
	if expET, ok := expected.(*EnumType); ok {
		actET, ok := actual.(*EnumType)
		if !ok || actET.Def != expET.Def || len(actET.TypeArgs) != len(expET.TypeArgs) {
			return false
		}
		for i := range expET.TypeArgs {
			if expET.TypeArgs[i] == nil {
				if !wildcardPatternVars && actET.TypeArgs[i] != nil {
					return false
				}
				continue
			}
			if actET.TypeArgs[i] == nil {
				// Wildcard `_` (e.g. `None : (Maybe _)`) is assignable to any concrete type arg.
				continue
			}
			if !isAssignableRec(actET.TypeArgs[i], expET.TypeArgs[i], wildcardPatternVars, seen) {
				return false
			}
		}
		return true
	}

	// Strict nominal isolation: an EnumType never silently coerces to a non-enum type.
	if _, ok := actual.(*EnumType); ok {
		return false
	}

	// Strict nominal isolation: a NominalType never silently coerces to a non-nominal type.
	if _, ok := actual.(*NominalType); ok {
		return false
	}

	switch exp := expected.(type) {
	case *IntType:
		_, ok := actual.(*IntType)
		return ok
	case *FloatType:
		_, ok := actual.(*FloatType)
		return ok
	case *StrType:
		_, ok := actual.(*StrType)
		return ok
	case *BytesType:
		_, ok := actual.(*BytesType)
		return ok
	case *BoolType:
		_, ok := actual.(*BoolType)
		return ok
	case *NilType:
		_, ok := actual.(*NilType)
		return ok
	case *SymbolType:
		_, ok := actual.(*SymbolType)
		return ok
	case *KeywordType:
		_, ok := actual.(*KeywordType)
		return ok
	case *ListType:
		actList, ok := actual.(*ListType)
		if !ok {
			return false
		}
		if exp.ElementType == nil {
			return actList.ElementType == nil
		}
		if actList.ElementType == nil {
			return true
		}
		return isAssignableRec(actList.ElementType, exp.ElementType, wildcardPatternVars, seen)
	case *VecType:
		switch act := actual.(type) {
		case *VecType:
			if exp.ElementType == nil {
				return act.ElementType == nil
			}
			if act.ElementType == nil {
				return true
			}
			return isAssignableRec(act.ElementType, exp.ElementType, wildcardPatternVars, seen)
		case *VecLiteralType:
			if exp.ElementType == nil {
				return len(act.ElementType) == 0
			}
			for _, elem := range act.ElementType {
				if !isAssignableRec(elem, exp.ElementType, wildcardPatternVars, seen) {
					return false
				}
			}
			return true
		default:
			return false
		}
	case *VecLiteralType:
		actLit, ok := actual.(*VecLiteralType)
		if !ok || len(actLit.ElementType) != len(exp.ElementType) {
			return false
		}
		for i := range exp.ElementType {
			if !isAssignableRec(actLit.ElementType[i], exp.ElementType[i], wildcardPatternVars, seen) {
				return false
			}
		}
		return true
	case *MapType:
		actMap, ok := actual.(*MapType)
		if !ok {
			return false
		}
		// Wildcard empty map `(Map _ _)` is assignable to any `(Map K V)`, and any `(Map K V)`
		// is assignable to uninstantiated/wildcard `Map`.
		if exp.KeyType == nil && exp.ValueType == nil {
			return true
		}
		if actMap.KeyType == nil && actMap.ValueType == nil {
			return true
		}
		keyOK := exp.KeyType == nil || actMap.KeyType == nil || isAssignableRec(actMap.KeyType, exp.KeyType, wildcardPatternVars, seen)
		valOK := exp.ValueType == nil || actMap.ValueType == nil || isAssignableRec(actMap.ValueType, exp.ValueType, wildcardPatternVars, seen)
		return keyOK && valOK
	case *ScopeType:
		actScope, ok := actual.(*ScopeType)
		if !ok {
			return false
		}
		if exp.ErrorType == nil {
			return actScope.ErrorType == nil
		}
		if actScope.ErrorType == nil {
			return false
		}
		if wildcardPatternVars {
			return isAssignableRec(actScope.ErrorType, exp.ErrorType, true, seen)
		}
		// (Scope e) is invariant in e.
		return isAssignableRec(actScope.ErrorType, exp.ErrorType, false, seen) &&
			isAssignableRec(exp.ErrorType, actScope.ErrorType, false, seen)
	case *TaskType:
		actTask, ok := actual.(*TaskType)
		if !ok {
			return false
		}
		if exp.ElementType == nil {
			return actTask.ElementType == nil
		}
		if actTask.ElementType == nil {
			return false
		}
		// (Task a) is covariant in a (read-only .await).
		return isAssignableRec(actTask.ElementType, exp.ElementType, wildcardPatternVars, seen)
	case *ChanType:
		actChan, ok := actual.(*ChanType)
		if !ok {
			return false
		}
		if exp.ElementType == nil {
			return actChan.ElementType == nil
		}
		if actChan.ElementType == nil {
			return false
		}
		if wildcardPatternVars {
			return isAssignableRec(actChan.ElementType, exp.ElementType, true, seen)
		}
		// (Chan a) is invariant in a (supports both send and recv).
		return isAssignableRec(actChan.ElementType, exp.ElementType, false, seen) &&
			isAssignableRec(exp.ElementType, actChan.ElementType, false, seen)
	case *AtomType:
		actAtom, ok := actual.(*AtomType)
		if !ok {
			return false
		}
		if exp.ElementType == nil {
			return actAtom.ElementType == nil
		}
		if actAtom.ElementType == nil {
			return false
		}
		if wildcardPatternVars {
			return isAssignableRec(actAtom.ElementType, exp.ElementType, true, seen)
		}
		// (Atom a) is invariant in a (supports both deref and reset/swap).
		return isAssignableRec(actAtom.ElementType, exp.ElementType, false, seen) &&
			isAssignableRec(exp.ElementType, actAtom.ElementType, false, seen)
	case *SelectCaseType:
		actCase, ok := actual.(*SelectCaseType)
		if !ok {
			return false
		}
		if exp.ResultType == nil {
			return actCase.ResultType == nil
		}
		if actCase.ResultType == nil {
			return false
		}
		// (SelectCase r) is covariant in r.
		return isAssignableRec(actCase.ResultType, exp.ResultType, wildcardPatternVars, seen)
	case *StructType:
		actStruct, ok := actual.(*StructType)
		if !ok {
			return false
		}
		if exp.Entries == nil {
			if actStruct.Entries == nil {
				return true
			}
			for _, ft := range actStruct.Entries {
				if !isAssignableRec(ft.Type, ExpType, wildcardPatternVars, seen) {
					return false
				}
			}
			return true
		}
		if actStruct.Entries == nil {
			return false
		}
		return structFieldsAssignable(actStruct, exp, wildcardPatternVars, seen)
	case *FnType:
		switch act := actual.(type) {
		case *FnType:
			return fnTypesAssignable(act, exp, wildcardPatternVars, seen)
		case *ProtocolFnType:
			return act.Fn.SatisfiesFnType(exp)
		default:
			return false
		}
	case *TypeVar:
		actTV, ok := actual.(*TypeVar)
		return ok && actTV.Name == exp.Name
	case *ProtocolFnType:
		actPM, ok := actual.(*ProtocolFnType)
		return ok && actPM.Fn == exp.Fn
	case *HandleType:
		_, ok := actual.(*HandleType)
		return ok
	default:
		return false
	}
}

func structFieldsAssignable(actual, expected *StructType, wildcardPatternVars bool, seen map[typePair]bool) bool {
	if expected.Entries == nil {
		return true
	}
	if len(actual.Entries) != len(expected.Entries) {
		return false
	}
	for fieldName, expField := range expected.Entries {
		actField, exists := actual.Entries[fieldName]
		if !exists {
			return false
		}
		if !isAssignableRec(actField.Type, expField.Type, wildcardPatternVars, seen) {
			return false
		}
	}
	return true
}

func fnTypesAssignable(actual, expected *FnType, wildcardPatternVars bool, seen map[typePair]bool) bool {
	if !isAssignableRec(actual.ReturnType, expected.ReturnType, wildcardPatternVars, seen) {
		return false
	}
	actMin, actVar := FnArity(actual)
	expMin, expVar := FnArity(expected)

	if !expVar {
		if !actVar {
			if actMin != expMin {
				return false
			}
			for i := 0; i < expMin; i++ {
				if !fnArgCompatible(expected.Args[i], actual.Args[i], wildcardPatternVars, seen) {
					return false
				}
			}
			return true
		}
		// actual is variadic, expected is fixed-arity
		if expMin < actMin {
			return false
		}
		actVarElem := actual.Args[actMin].(*VariadicType).ElementType
		for i := 0; i < expMin; i++ {
			actParam := actVarElem
			if i < actMin {
				actParam = actual.Args[i]
			}
			if !fnArgCompatible(expected.Args[i], actParam, wildcardPatternVars, seen) {
				return false
			}
		}
		return true
	}

	// expected is variadic -> actual must also be variadic
	if !actVar || actMin > expMin {
		return false
	}
	actVarElem := actual.Args[actMin].(*VariadicType).ElementType
	expVarElem := expected.Args[expMin].(*VariadicType).ElementType
	for i := 0; i < expMin; i++ {
		actParam := actVarElem
		if i < actMin {
			actParam = actual.Args[i]
		}
		if !fnArgCompatible(expected.Args[i], actParam, wildcardPatternVars, seen) {
			return false
		}
	}
	return fnArgCompatible(expVarElem, actVarElem, wildcardPatternVars, seen)
}

func fnArgCompatible(expectedArg, actualArg TypeAsserter, wildcardPatternVars bool, seen map[typePair]bool) bool {
	if wildcardPatternVars {
		if _, ok := expectedArg.(*TypeVar); ok {
			return true
		}
	}
	return isAssignableRec(expectedArg, actualArg, wildcardPatternVars, seen)
}

// CombineTypes merges one or more types into a single canonical TypeAsserter,
// flattening nested Unions and deduplicating variants by TypeKey.
func CombineTypes(types ...TypeAsserter) TypeAsserter {
	seen := make(map[string]bool)
	var flat []TypeAsserter

	sawError := false
	var add func(t TypeAsserter)
	add = func(t TypeAsserter) {
		if t == nil {
			return
		}
		if IsErrorType(t) {
			sawError = true
			return
		}
		if t == ExpType {
			if !seen["Expr"] {
				seen["Expr"] = true
				flat = append(flat, ExpType)
			}
			return
		}
		if u, ok := t.(*Union); ok {
			for _, v := range u.Variants {
				add(v)
			}
			return
		}
		key := TypeKey(t)
		if !seen[key] {
			seen[key] = true
			flat = append(flat, t)
		}
	}

	for _, t := range types {
		add(t)
	}
	if len(flat) == 0 {
		if sawError {
			return AErrorType
		}
		return ANilType
	}
	if len(flat) == 1 {
		return flat[0]
	}
	if seen["Expr"] {
		// Drop variants already subsumed by Expr while keeping non-Expr types (e.g. NominalType).
		filtered := flat[:0]
		for _, t := range flat {
			if t == ExpType || !IsAssignableTo(t, ExpType) {
				filtered = append(filtered, t)
			}
		}
		flat = filtered
		if len(flat) == 1 {
			return flat[0]
		}
	}
	// Empty list () is a subtype of every (List T); empty vec [] is a subtype of every (Vec T);
	// empty map Map.empty is a subtype of every (Map K V).
	hasNonEmptyList := false
	hasVecType := false
	hasConcreteMap := false
	for _, t := range flat {
		if lt, ok := t.(*ListType); ok && lt.ElementType != nil {
			hasNonEmptyList = true
		}
		if _, ok := t.(*VecType); ok {
			hasVecType = true
		}
		if mt, ok := t.(*MapType); ok && (mt.KeyType != nil || mt.ValueType != nil) {
			hasConcreteMap = true
		}
	}
	if hasNonEmptyList || hasVecType || hasConcreteMap {
		filtered := flat[:0]
		for _, t := range flat {
			if hasNonEmptyList {
				if lt, ok := t.(*ListType); ok && lt.ElementType == nil {
					continue
				}
			}
			if hasVecType {
				if vl, ok := t.(*VecLiteralType); ok && len(vl.ElementType) == 0 {
					continue
				}
			}
			if hasConcreteMap {
				if mt, ok := t.(*MapType); ok && mt.KeyType == nil && mt.ValueType == nil {
					continue
				}
			}
			filtered = append(filtered, t)
		}
		flat = filtered
	}
	if len(flat) == 1 {
		return flat[0]
	}
	// Merge compatible EnumTypes sharing the same Def (e.g. `(Maybe _)` + `(Maybe Int)` -> `(Maybe Int)`,
	// `(Result Str _)` + `(Result _ Int)` -> `(Result Str Int)`), and compatible FnTypes whose
	// parameter types match and whose return types are mergeable EnumTypes
	// (e.g. `(Fn [] (Result Int _))` + `(Fn [] (Result _ Str))` -> `(Fn [] (Result Int Str))`).
	if len(flat) > 1 {
		merged := make([]TypeAsserter, 0, len(flat))
		for _, t := range flat {
			didMerge := false
			switch cur := t.(type) {
			case *EnumType:
				for i, prev := range merged {
					if prevET, ok := prev.(*EnumType); ok && prevET.Def == cur.Def {
						if combined, ok := MergeEnumTypes(prevET, cur); ok {
							merged[i] = combined
							didMerge = true
							break
						}
					}
				}
			case *FnType:
				for i, prev := range merged {
					if prevFn, ok := prev.(*FnType); ok {
						if combined, ok := MergeFnTypes(prevFn, cur); ok {
							merged[i] = combined
							didMerge = true
							break
						}
					}
				}
			}
			if !didMerge {
				merged = append(merged, t)
			}
		}
		flat = merged
	}
	if len(flat) == 1 {
		return flat[0]
	}
	return &Union{
		Token:    &tokens.Token{Literal: "Union"},
		Variants: flat,
	}
}

// MergeFnTypes combines two non-generic FnTypes with identical parameter lists when
// their return types are compatible EnumTypes that merge via MergeEnumTypes
// (e.g. `(Fn [] (Result Int _))` + `(Fn [] (Result _ Str))` -> `(Fn [] (Result Int Str))`).
func MergeFnTypes(a, b *FnType) (*FnType, bool) {
	if a == nil || b == nil || a.IsGeneric() || b.IsGeneric() || len(a.Args) != len(b.Args) {
		return nil, false
	}
	for i := range a.Args {
		if TypeKey(a.Args[i]) != TypeKey(b.Args[i]) {
			return nil, false
		}
	}
	aRet, aOK := a.ReturnType.(*EnumType)
	bRet, bOK := b.ReturnType.(*EnumType)
	if !aOK || !bOK || aRet.Def != bRet.Def {
		return nil, false
	}
	mergedRet, ok := MergeEnumTypes(aRet, bRet)
	if !ok {
		return nil, false
	}
	return &FnType{
		Token:      a.Token,
		Args:       a.Args,
		ReturnType: mergedRet,
	}, true
}

// MatchesValue is a pure, non-mutating runtime predicate checking whether a runtime
// value node matches type t. Nominal values (*NominalValue) only match their own
// NominalDef (or a matching Protocol / a Union containing their type).
func MatchesValue(t TypeAsserter, n Node) bool {
	if t == nil || n == nil {
		return false
	}

	switch target := t.(type) {
	case *IntType:
		_, ok := n.(*Number)
		return ok
	case *FloatType:
		_, ok := n.(*Float)
		return ok
	case *StrType:
		_, ok := n.(*String)
		return ok
	case *BytesType:
		_, ok := n.(*Bytes)
		return ok
	case *BoolType:
		_, ok := n.(*Boolean)
		return ok
	case *NilType:
		_, ok := n.(*Nil)
		return ok
	case *SymbolType:
		_, ok := n.(*Symbol)
		return ok
	case *KeywordType:
		_, ok := n.(*Keyword)
		return ok
	case *NominalType:
		nv, ok := n.(*NominalValue)
		if !ok || nv.Def != target.Def {
			return false
		}
		if len(target.TypeArgs) > 0 {
			return MatchesValue(target.InstantiatedBody(), nv.Value)
		}
		return true
	case *EnumType:
		ev, ok := n.(*EnumValue)
		if !ok || ev.Def != target.Def {
			return false
		}
		v := target.Def.Variant(ev.Variant)
		if v == nil || len(v.Payloads) != len(ev.Args) {
			return false
		}
		if len(target.TypeArgs) > 0 && len(ev.Args) > 0 {
			payloads := target.InstantiatedPayloads(v)
			for i, arg := range ev.Args {
				if payloads[i] != nil && !MatchesValue(payloads[i], arg) {
					return false
				}
			}
		}
		return true
	case *Protocol:
		return target.HasImplForValue(n)
	case *Union:
		if target == ExpType {
			switch n.(type) {
			case *Spread, *Quote, *Unquote:
				return true
			}
		}
		for _, variant := range target.Variants {
			if MatchesValue(variant, n) {
				return true
			}
		}
		return false
	case *ListType:
		l, ok := n.(*List)
		if !ok {
			return false
		}
		if target.ElementType == nil {
			return true
		}
		for _, elem := range l.Value {
			if !MatchesValue(target.ElementType, elem) {
				return false
			}
		}
		return true
	case *VecType:
		v, ok := n.(*Vector)
		if !ok {
			return false
		}
		if target.ElementType == nil {
			return true
		}
		for _, elem := range v.Value {
			if !MatchesValue(target.ElementType, elem) {
				return false
			}
		}
		return true
	case *VecLiteralType:
		v, ok := n.(*Vector)
		if !ok || len(v.Value) != len(target.ElementType) {
			return false
		}
		for i, elem := range v.Value {
			if !MatchesValue(target.ElementType[i], elem) {
				return false
			}
		}
		return true
	case *StructType:
		s, ok := n.(*Struct)
		if !ok {
			return false
		}
		if target.Entries == nil {
			for _, fieldVal := range s.Entries {
				if !MatchesValue(ExpType, fieldVal.Value) {
					return false
				}
			}
			return true
		}
		if len(s.Entries) != len(target.Entries) {
			return false
		}
		for fieldName, ft := range target.Entries {
			fieldVal, exists := s.Entries[fieldName]
			if !exists {
				return false
			}
			if !MatchesValue(ft.Type, fieldVal.Value) {
				return false
			}
		}
		return true
	case *MapType:
		m, ok := n.(*Map)
		if !ok {
			return false
		}
		for _, bucket := range m.Buckets {
			for _, kv := range bucket {
				if target.KeyType != nil && !MatchesValue(target.KeyType, kv.Key) {
					return false
				}
				if target.ValueType != nil && !MatchesValue(target.ValueType, kv.Value) {
					return false
				}
			}
		}
		return true
	case *ScopeType:
		_, ok := n.(*ScopeValue)
		return ok
	case *TaskType:
		_, ok := n.(*TaskValue)
		return ok
	case *ChanType:
		_, ok := n.(*ChanValue)
		return ok
	case *SelectCaseType:
		_, ok := n.(*SelectCaseValue)
		return ok
	case *AtomType:
		_, ok := n.(*AtomValue)
		return ok
	case *HandleType:
		_, ok := n.(*HandleValue)
		return ok
	case *TypeVar:
		return true
	case *FnType:
		if ContainsTypeVar(target) {
			switch fnNode := n.(type) {
			case *Fn:
				if fnT, ok := fnNode.Type.(*FnType); ok {
					return MatchesDispatchPattern(fnT, target)
				}
			case *BuiltIn:
				if fnT, ok := fnNode.Type.(*FnType); ok {
					return MatchesDispatchPattern(fnT, target)
				}
			case *EnumConstructor:
				if fnNode.Type != nil {
					return MatchesDispatchPattern(fnNode.Type, target)
				}
			case *ProtocolFn:
				return true
			}
			return false
		}
		_, err := target.AssertType(n)
		return err == nil
	default:
		_, err := t.AssertType(n)
		return err == nil
	}
}

func cloneStructWithDefaults(src *Struct, st *StructType, tag TypeAsserter) *Struct {
	entries := make(map[string]*StructField, len(st.Entries))
	for k, v := range src.Entries {
		entries[k] = &StructField{Key: v.Key, Value: v.Value}
	}
	for fieldName, fieldType := range st.Entries {
		if _, ok := entries[fieldName]; !ok {
			entries[fieldName] = &StructField{
				Key:   fieldType.Field,
				Value: fieldType.Type.ZeroValue(),
			}
		}
	}
	return &Struct{
		Token:   src.Token,
		Entries: entries,
		Type:    tag,
	}
}

// DescribeValueType returns a readable type name for a runtime Node (for diagnostics).
func DescribeValueType(n Node) string {
	if n == nil {
		return "Nil"
	}
	switch v := n.(type) {
	case *NominalValue:
		if v.Type != nil {
			return TypeName(v.Type)
		}
		return v.Def.Name.Value
	case *EnumValue:
		if v.Type != nil {
			return TypeName(v.Type)
		}
		return v.Def.Name.Value
	case *EnumConstructor:
		return fmt.Sprintf("Fn(%s)", TypeName(v.Type))
	case *Number:
		return "Int"
	case *Float:
		return "Float"
	case *String:
		return "Str"
	case *Bytes:
		return "Bytes"
	case *Boolean:
		return "Bool"
	case *Nil:
		return "Nil"
	case *Symbol:
		return "Symbol"
	case *Keyword:
		return "Keyword"
	case *List:
		return "List"
	case *Vector:
		return "Vec"
	case *Struct:
		return "Struct"
	case *Map:
		if v.Type != nil {
			return TypeName(v.Type)
		}
		return "Map"
	case *ScopeValue:
		return TypeName(v.GetType())
	case *TaskValue:
		return TypeName(v.GetType())
	case *ChanValue:
		return TypeName(v.GetType())
	case *SelectCaseValue:
		return TypeName(v.GetType())
	case *AtomValue:
		return TypeName(v.GetType())
	case *HandleValue:
		return v.String()
	case *Fn:
		return fmt.Sprintf("Fn(%s)", TypeName(n.GetType()))
	case *BuiltIn:
		return fmt.Sprintf("BuiltIn(%s)", TypeName(n.GetType()))
	case *PartialFn:
		return fmt.Sprintf("Fn(%s)", TypeName(n.GetType()))
	case *ProtocolFn:
		return "ProtocolFn"
	default:
		return fmt.Sprintf("%T", n)
	}
}
