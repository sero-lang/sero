package ast

import (
	"fmt"

	"github.com/sero-lang/lm/tokens"
)

type typePair struct {
	a TypeAsserter
	b TypeAsserter
}

// IsAssignableTo reports whether a value of static type actual can be used where
// expected is required.
//
// When strictNominal is true (Option P1: protocol dispatch and Protocol constraints),
// a nominal CustomType (e.g. type UserId Int) is NOT assignable to its underlying
// primitive type (Int), nor can an untagged anonymous Struct satisfy a nominal struct type.
// When strictNominal is false (regular monomorphic functions/builtins), a nominal
// CustomType can flow to its underlying definition (e.g. + (MyInt 1) 1) and an
// anonymous struct literal (e.g. {}) can satisfy a struct-backed CustomType (ExecConfig).
func IsAssignableTo(actual, expected TypeAsserter, strictNominal bool) bool {
	return isAssignableRec(actual, expected, strictNominal, false, make(map[typePair]bool))
}

// MatchesDispatchPattern checks whether actual matches a protocol dispatch pattern,
// treating any method-local *TypeVar inside pattern as a wildcard (full unification
// runs immediately afterward in typechecker).
func MatchesDispatchPattern(actual, pattern TypeAsserter, strictNominal bool) bool {
	return isAssignableRec(actual, pattern, strictNominal, true, make(map[typePair]bool))
}

func isAssignableRec(actual, expected TypeAsserter, strictNominal bool, wildcardPatternVars bool, seen map[typePair]bool) bool {
	if actual == nil || expected == nil {
		return false
	}
	if actual == expected {
		return true
	}
	if expected == ExpType {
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

	// Source is a Union (including ExpType): every variant must strictly match expected
	// so e.g. Result Err Str (where Err wraps Str) cannot silently bypass matching as Str.
	if actUnion, ok := actual.(*Union); ok {
		for _, v := range actUnion.Variants {
			if !isAssignableRec(v, expected, true, wildcardPatternVars, seen) {
				return false
			}
		}
		return true
	}

	// Source is a named Union (CustomType wrapping *Union, e.g. ExecResult):
	if actCT, ok := actual.(*CustomType); ok {
		if _, isUnion := actCT.Def.(*Union); isUnion {
			if expCT, ok := expected.(*CustomType); ok && actCT.Name.Value == expCT.Name.Value {
				return true
			}
			return isAssignableRec(actCT.Def, expected, strictNominal, wildcardPatternVars, seen)
		}
	}

	// Target is a Union: source must be assignable to at least one variant.
	if expUnion, ok := expected.(*Union); ok {
		for _, v := range expUnion.Variants {
			if isAssignableRec(actual, v, strictNominal, wildcardPatternVars, seen) {
				return true
			}
		}
		return false
	}

	// Target is a named Union (CustomType wrapping *Union): delegate to underlying Union.
	if expCT, ok := expected.(*CustomType); ok {
		if _, isUnion := expCT.Def.(*Union); isUnion {
			return isAssignableRec(actual, expCT.Def, strictNominal, wildcardPatternVars, seen)
		}
	}

	// Target is a 1-parameter Protocol constraint (always strict nominal Option P1).
	if expProto, ok := expected.(*Protocol); ok {
		if len(expProto.TypeParams) != 1 {
			return false
		}
		if actProto, ok := actual.(*Protocol); ok && actProto.Name.Value == expProto.Name.Value {
			return true
		}
		return expProto.HasImplForType(actual)
	}

	// Target is a nominal CustomType (non-Union).
	if expCT, ok := expected.(*CustomType); ok {
		if actCT, ok := actual.(*CustomType); ok {
			return actCT.Name.Value == expCT.Name.Value
		}
		if !strictNominal {
			if expStruct, isStruct := expCT.Def.(*StructType); isStruct {
				if actStruct, ok := actual.(*StructType); ok && actStruct.Entries != nil {
					return structFieldsAssignable(actStruct, expStruct, wildcardPatternVars, seen)
				}
			}
		}
		return false
	}

	// Source is a nominal CustomType (non-Union), target is a non-CustomType concrete type.
	if actCT, ok := actual.(*CustomType); ok {
		if strictNominal {
			return false
		}
		return isAssignableRec(actCT.Def, expected, false, wildcardPatternVars, seen)
	}

	switch exp := expected.(type) {
	case *IntType:
		_, ok := actual.(*IntType)
		return ok
	case *StrType:
		_, ok := actual.(*StrType)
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
		if exp.ElementType == nil || exp.ElementType == ExpType {
			return true
		}
		if actList.ElementType == nil {
			return true
		}
		return isAssignableRec(actList.ElementType, exp.ElementType, strictNominal, wildcardPatternVars, seen)
	case *VecType:
		switch act := actual.(type) {
		case *VecType:
			if exp.ElementType == nil || exp.ElementType == ExpType {
				return true
			}
			if act.ElementType == nil {
				return true
			}
			return isAssignableRec(act.ElementType, exp.ElementType, strictNominal, wildcardPatternVars, seen)
		case *VecLiteralType:
			if exp.ElementType == nil || exp.ElementType == ExpType {
				return true
			}
			for _, elem := range act.ElementType {
				if !isAssignableRec(elem, exp.ElementType, strictNominal, wildcardPatternVars, seen) {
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
			if !isAssignableRec(actLit.ElementType[i], exp.ElementType[i], strictNominal, wildcardPatternVars, seen) {
				return false
			}
		}
		return true
	case *MapType:
		actMap, ok := actual.(*MapType)
		if !ok {
			return false
		}
		return isAssignableRec(actMap.KeyType, exp.KeyType, strictNominal, wildcardPatternVars, seen) &&
			isAssignableRec(actMap.ValueType, exp.ValueType, strictNominal, wildcardPatternVars, seen)
	case *StructType:
		actStruct, ok := actual.(*StructType)
		if !ok {
			return false
		}
		if exp.Entries == nil {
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
		case *ProtocolMethodType:
			return act.Fn.SatisfiesFnType(exp)
		default:
			return false
		}
	case *TypeVar:
		actTV, ok := actual.(*TypeVar)
		return ok && actTV.Name == exp.Name
	case *ProtocolMethodType:
		actPM, ok := actual.(*ProtocolMethodType)
		return ok && actPM.Fn == exp.Fn
	default:
		return false
	}
}

func structFieldsAssignable(actual, expected *StructType, wildcardPatternVars bool, seen map[typePair]bool) bool {
	if expected.Entries == nil {
		return true
	}
	for fieldName, actField := range actual.Entries {
		expField, exists := expected.Entries[fieldName]
		if !exists {
			return false
		}
		if !isAssignableRec(actField.Type, expField.Type, false, wildcardPatternVars, seen) {
			return false
		}
	}
	return true
}

func fnTypesAssignable(actual, expected *FnType, wildcardPatternVars bool, seen map[typePair]bool) bool {
	if !isAssignableRec(actual.ReturnType, expected.ReturnType, false, wildcardPatternVars, seen) {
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
	return isAssignableRec(expectedArg, actualArg, false, wildcardPatternVars, seen)
}

// CombineTypes merges one or more types into a single canonical TypeAsserter,
// flattening nested Unions and deduplicating variants by TypeKey.
func CombineTypes(types ...TypeAsserter) TypeAsserter {
	seen := make(map[string]bool)
	var flat []TypeAsserter

	var add func(t TypeAsserter)
	add = func(t TypeAsserter) {
		if t == nil {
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
		return ANilType
	}
	if len(flat) == 1 {
		return flat[0]
	}
	if seen["Expr"] {
		return ExpType
	}
	// Empty list () is a subtype of every (List T); empty vec [] is a subtype of every (Vec T).
	hasNonEmptyList := false
	hasVecType := false
	for _, t := range flat {
		if lt, ok := t.(*ListType); ok && lt.ElementType != nil {
			hasNonEmptyList = true
		}
		if _, ok := t.(*VecType); ok {
			hasVecType = true
		}
	}
	if hasNonEmptyList || hasVecType {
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
			filtered = append(filtered, t)
		}
		flat = filtered
	}
	if len(flat) == 1 {
		return flat[0]
	}
	return &Union{
		Token:    &tokens.Token{Literal: "Union"},
		Variants: flat,
	}
}

// MatchesValue is a pure, non-mutating runtime predicate checking whether a runtime
// value node matches type t. It never calls SetType and never mutates Struct.Entries.
func MatchesValue(t TypeAsserter, n Node, strictNominal bool) bool {
	if t == nil || n == nil {
		return false
	}
	if t == ExpType {
		return true
	}

	// Helper: check if value is tagged with a nominal (non-Union) CustomType.
	nodeCustom, isNodeCustom := n.GetType().(*CustomType)
	if isNodeCustom {
		if _, isUnion := nodeCustom.Def.(*Union); isUnion {
			isNodeCustom = false
			nodeCustom = nil
		}
	}

	switch target := t.(type) {
	case *IntType:
		if strictNominal && isNodeCustom {
			return false
		}
		_, ok := n.(*Number)
		return ok
	case *StrType:
		if strictNominal && isNodeCustom {
			return false
		}
		_, ok := n.(*String)
		return ok
	case *BoolType:
		if strictNominal && isNodeCustom {
			return false
		}
		_, ok := n.(*Boolean)
		return ok
	case *NilType:
		if strictNominal && isNodeCustom {
			return false
		}
		_, ok := n.(*Nil)
		return ok
	case *SymbolType:
		if strictNominal && isNodeCustom {
			return false
		}
		_, ok := n.(*Symbol)
		return ok
	case *KeywordType:
		if strictNominal && isNodeCustom {
			return false
		}
		_, ok := n.(*Keyword)
		return ok
	case *CustomType:
		if _, isUnion := target.Def.(*Union); isUnion {
			if isNodeCustom && nodeCustom.Name.Value == target.Name.Value {
				return true
			}
			return MatchesValue(target.Def, n, strictNominal)
		}
		if isNodeCustom {
			return nodeCustom.Name.Value == target.Name.Value
		}
		if !strictNominal {
			if st, isStruct := target.Def.(*StructType); isStruct {
				if _, ok := n.(*Struct); ok {
					return MatchesValue(st, n, false)
				}
			}
		}
		return false
	case *Protocol:
		// Protocol membership always enforces Option P1 (strict nominal).
		return target.HasImplForValue(n)
	case *Union:
		for _, variant := range target.Variants {
			if MatchesValue(variant, n, strictNominal) {
				return true
			}
		}
		return false
	case *ListType:
		if strictNominal && isNodeCustom {
			return false
		}
		l, ok := n.(*List)
		if !ok {
			return false
		}
		if target.ElementType == nil || target.ElementType == ExpType {
			return true
		}
		for _, elem := range l.Value {
			if !MatchesValue(target.ElementType, elem, strictNominal) {
				return false
			}
		}
		return true
	case *VecType:
		if strictNominal && isNodeCustom {
			return false
		}
		v, ok := n.(*Vector)
		if !ok {
			return false
		}
		if target.ElementType == nil || target.ElementType == ExpType {
			return true
		}
		for _, elem := range v.Value {
			if !MatchesValue(target.ElementType, elem, strictNominal) {
				return false
			}
		}
		return true
	case *VecLiteralType:
		if strictNominal && isNodeCustom {
			return false
		}
		v, ok := n.(*Vector)
		if !ok || len(v.Value) != len(target.ElementType) {
			return false
		}
		for i, elem := range v.Value {
			if !MatchesValue(target.ElementType[i], elem, strictNominal) {
				return false
			}
		}
		return true
	case *StructType:
		if strictNominal && isNodeCustom {
			return false
		}
		s, ok := n.(*Struct)
		if !ok {
			return false
		}
		if target.Entries == nil {
			return true
		}
		for fieldName, fieldVal := range s.Entries {
			ft, exists := target.Entries[fieldName]
			if !exists {
				return false
			}
			if !MatchesValue(ft.Type, fieldVal.Value, strictNominal) {
				return false
			}
		}
		return true
	case *MapType:
		if strictNominal && isNodeCustom {
			return false
		}
		s, ok := n.(*Struct)
		if !ok {
			return false
		}
		for _, kv := range s.Entries {
			if !MatchesValue(target.KeyType, kv.Key, strictNominal) ||
				!MatchesValue(target.ValueType, kv.Value, strictNominal) {
				return false
			}
		}
		return true
	case *TypeVar:
		return true
	case *FnType:
		if ContainsTypeVar(target) {
			switch fnNode := n.(type) {
			case *Fn:
				if fnT, ok := fnNode.Type.(*FnType); ok {
					return MatchesDispatchPattern(fnT, target, false)
				}
			case *BuiltIn:
				if fnT, ok := fnNode.Type.(*FnType); ok {
					return MatchesDispatchPattern(fnT, target, false)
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

// CoerceStructArg performs lightweight runtime struct zero-value filling and tagging
// only when an anonymous *Struct is passed to a parameter expecting a struct-backed
// CustomType or specific StructType (e.g. exec "echo hi" {}).
// It returns a fresh *Struct copy so the caller's struct is never mutated in place.
func CoerceStructArg(expected TypeAsserter, val Node) (Node, error) {
	s, isStruct := val.(*Struct)
	if !isStruct {
		return val, nil
	}
	switch exp := expected.(type) {
	case *CustomType:
		if ct, ok := s.GetType().(*CustomType); ok && ct.Name.Value == exp.Name.Value {
			return val, nil
		}
		st, isStructDef := exp.Def.(*StructType)
		if !isStructDef || st.Entries == nil {
			return val, nil
		}
		cloned := cloneStructWithDefaults(s, st, exp)
		return cloned, nil
	case *StructType:
		if exp.Entries == nil {
			return val, nil
		}
		if s.GetType() == exp {
			return val, nil
		}
		cloned := cloneStructWithDefaults(s, exp, exp)
		return cloned, nil
	default:
		return val, nil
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

// NeedsStructCoercion reports in O(1) whether a parameter type may require anonymous
// struct zero-value filling at runtime.
func NeedsStructCoercion(t TypeAsserter) bool {
	switch v := t.(type) {
	case *CustomType:
		st, ok := v.Def.(*StructType)
		return ok && st.Entries != nil
	case *StructType:
		return v.Entries != nil
	default:
		return false
	}
}

// DescribeValueType returns a readable type name for a runtime Node (for diagnostics).
func DescribeValueType(n Node) string {
	if n == nil {
		return "Nil"
	}
	if ct, ok := n.GetType().(*CustomType); ok {
		return ct.Name.Value
	}
	switch n.(type) {
	case *Number:
		return "Int"
	case *String:
		return "Str"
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
	case *Fn:
		return fmt.Sprintf("Fn(%s)", TypeName(n.GetType()))
	case *BuiltIn:
		return fmt.Sprintf("BuiltIn(%s)", TypeName(n.GetType()))
	case *ProtocolFn:
		return "ProtocolFn"
	default:
		return fmt.Sprintf("%T", n)
	}
}
