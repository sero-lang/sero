package ast

import (
	"fmt"
	"sort"
	"strings"
)

// TypeName returns a concise, human-readable name for a TypeAsserter.
func TypeName(t TypeAsserter) string {
	if t == nil {
		return "<nil>"
	}
	if t == ExpType {
		return "Expr"
	}
	if n, ok := t.(Node); ok {
		return n.String()
	}
	return fmt.Sprintf("%T", t)
}

// TypeKey returns a deterministic, canonical structural key for any TypeAsserter.
// Safe on cyclic types such as ExpType or recursive unions.
func TypeKey(t TypeAsserter) string {
	return typeKeyRec(t, make(map[TypeAsserter]bool))
}

func typeKeyRec(t TypeAsserter, seen map[TypeAsserter]bool) string {
	if t == nil {
		return "<nil>"
	}
	if t == ExpType {
		return "Expr"
	}
	switch v := t.(type) {
	case *IntType:
		return "Int"
	case *StrType:
		return "Str"
	case *BoolType:
		return "Bool"
	case *NilType:
		return "Nil"
	case *SymbolType:
		return "Symbol"
	case *KeywordType:
		return "Keyword"
	case *CustomType:
		return "Custom:" + v.Name.Value
	case *Protocol:
		return "Protocol:" + v.Name.Value
	case *ProtocolMethodType:
		return "ProtocolMethod:" + v.Fn.Name
	case *TypeVar:
		return "Var:" + v.Name
	case *ListType:
		if v.ElementType == nil {
			return "(EmptyList)"
		}
		if v.ElementType == ExpType {
			return "(List Expr)"
		}
		return "(List " + typeKeyRec(v.ElementType, seen) + ")"
	case *VecType:
		if v.ElementType == nil || v.ElementType == ExpType {
			return "(Vec Expr)"
		}
		return "(Vec " + typeKeyRec(v.ElementType, seen) + ")"
	case *VecLiteralType:
		parts := make([]string, len(v.ElementType))
		for i, elem := range v.ElementType {
			parts[i] = typeKeyRec(elem, seen)
		}
		return "[" + strings.Join(parts, " ") + "]"
	case *MapType:
		return "(Map " + typeKeyRec(v.KeyType, seen) + " " + typeKeyRec(v.ValueType, seen) + ")"
	case *StructType:
		if v.Entries == nil {
			return "Struct"
		}
		keys := make([]string, 0, len(v.Entries))
		for k := range v.Entries {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, k+":"+typeKeyRec(v.Entries[k].Type, seen))
		}
		return "{" + strings.Join(parts, " ") + "}"
	case *Union:
		if seen[v] {
			return "<rec-union>"
		}
		seen[v] = true
		defer delete(seen, v)
		parts := make([]string, len(v.Variants))
		for i, variant := range v.Variants {
			parts[i] = typeKeyRec(variant, seen)
		}
		sort.Strings(parts)
		return "(Union " + strings.Join(parts, " ") + ")"
	case *FnType:
		args := make([]string, len(v.Args))
		for i, a := range v.Args {
			args[i] = typeKeyRec(a, seen)
		}
		return "(Fn [" + strings.Join(args, " ") + "] " + typeKeyRec(v.ReturnType, seen) + ")"
	case *VariadicType:
		return ".." + typeKeyRec(v.ElementType, seen)
	default:
		return fmt.Sprintf("Unknown:%T", t)
	}
}

// TupleTypeKey joins canonical keys for a slice of types (used for multi-arg dispatch keys).
func TupleTypeKey(types []TypeAsserter) string {
	if len(types) == 1 {
		return TypeKey(types[0])
	}
	parts := make([]string, len(types))
	for i, t := range types {
		parts[i] = TypeKey(t)
	}
	return strings.Join(parts, "|")
}

// RuntimeTypeTag extracts an O(1) runtime dispatch tag for a value node.
// exact is true when the tag uniquely identifies a primitive or nominal CustomType
// eligible for O(1) ExactImpls lookup under Option P1 (strict nominal).
func RuntimeTypeTag(n Node) (tag string, exact bool) {
	if n == nil {
		return "Nil", true
	}
	if ct, ok := n.GetType().(*CustomType); ok {
		if _, isUnion := ct.Def.(*Union); !isUnion {
			return "Custom:" + ct.Name.Value, true
		}
	}
	switch n.(type) {
	case *Number:
		return "Int", true
	case *String:
		return "Str", true
	case *Boolean:
		return "Bool", true
	case *Nil:
		return "Nil", true
	case *Symbol:
		return "Symbol", true
	case *Keyword:
		return "Keyword", true
	case *List:
		return "List", false
	case *Vector:
		return "Vec", false
	case *Struct:
		return "Struct", false
	case *Fn, *BuiltIn, *ProtocolFn:
		return "Fn", false
	default:
		return fmt.Sprintf("Node:%T", n), false
	}
}

// ExactTagForType returns the O(1) ExactImpls tag for a TypeAsserter if it is an
// exact dispatch type (primitive or non-Union nominal CustomType).
func ExactTagForType(t TypeAsserter) (string, bool) {
	switch v := t.(type) {
	case *IntType:
		return "Int", true
	case *StrType:
		return "Str", true
	case *BoolType:
		return "Bool", true
	case *NilType:
		return "Nil", true
	case *SymbolType:
		return "Symbol", true
	case *KeywordType:
		return "Keyword", true
	case *CustomType:
		if _, isUnion := v.Def.(*Union); isUnion {
			return "", false
		}
		return "Custom:" + v.Name.Value, true
	default:
		return "", false
	}
}

// IsExactDispatchType reports whether t can be indexed in O(1) ExactImpls.
func IsExactDispatchType(t TypeAsserter) bool {
	_, ok := ExactTagForType(t)
	return ok
}

// TypeSpecificity ranks types from most specific (highest) to most general (lowest)
// for deterministic fallback dispatch resolution.
func TypeSpecificity(t TypeAsserter) int {
	if t == nil || t == ExpType {
		return 0
	}
	switch v := t.(type) {
	case *CustomType:
		if u, isUnion := v.Def.(*Union); isUnion {
			return TypeSpecificity(u) + 5
		}
		return 100
	case *IntType, *StrType, *BoolType, *NilType, *SymbolType, *KeywordType:
		return 80
	case *VecLiteralType:
		return 75
	case *StructType:
		if v.Entries == nil {
			return 40
		}
		return 75
	case *FnType:
		return 70
	case *MapType:
		return 65
	case *ListType:
		if v.ElementType == nil || v.ElementType == ExpType {
			return 40
		}
		return 60
	case *VecType:
		if v.ElementType == nil || v.ElementType == ExpType {
			return 40
		}
		return 60
	case *Protocol:
		return 30
	case *TypeVar:
		return 5
	case *Union:
		// Narrower unions are more specific than wider unions
		score := 25 - len(v.Variants)
		if score < 1 {
			score = 1
		}
		return score
	default:
		return 10
	}
}

// CompareSignatureSpecificity compares two dispatch-type tuples a and b using
// strict Pareto dominance:
//   - returns 1 if a dominates b (every position >= and at least one >)
//   - returns -1 if b dominates a
//   - returns 0 if incomparable / tied (ambiguous)
func CompareSignatureSpecificity(a, b []TypeAsserter) int {
	if len(a) != len(b) {
		return 0
	}
	aBetter := false
	bBetter := false
	for i := range a {
		sa := TypeSpecificity(a[i])
		sb := TypeSpecificity(b[i])
		if sa > sb {
			aBetter = true
		} else if sb > sa {
			bBetter = true
		}
	}
	if aBetter && !bBetter {
		return 1
	}
	if bBetter && !aBetter {
		return -1
	}
	return 0
}

// FnArity returns the minimum required argument count and whether the function is variadic.
func FnArity(fnType *FnType) (minArity int, isVariadic bool) {
	if fnType == nil {
		return 0, false
	}
	for _, arg := range fnType.Args {
		if _, ok := arg.(*VariadicType); ok {
			return minArity, true
		}
		minArity++
	}
	return minArity, false
}

// ParseDefnParams validates a defn parameter vector against an FnType and returns
// the pre-normalized parameter names and whether the final parameter is variadic (..rest).
func ParseDefnParams(argsNode Node, fnType *FnType) (normArgs []string, hasSpread bool, err error) {
	vec, ok := argsNode.(*Vector)
	if !ok {
		return nil, false, fmt.Errorf("expected a parameter vector, got %T", argsNode)
	}
	seen := make(map[string]bool, len(vec.Value))
	for i := 0; i < len(vec.Value); i++ {
		arg := vec.Value[i]
		switch a := arg.(type) {
		case *Spread:
			if i+1 >= len(vec.Value) {
				return nil, false, fmt.Errorf("expected a parameter name after '..'")
			}
			if i+2 != len(vec.Value) {
				return nil, false, fmt.Errorf("variadic parameter '..' must be the last parameter")
			}
			sym, ok := vec.Value[i+1].(*Symbol)
			if !ok {
				return nil, false, fmt.Errorf("expected a symbol after '..', got %T", vec.Value[i+1])
			}
			if seen[sym.Value] {
				return nil, false, fmt.Errorf("duplicate parameter name '%s'", sym.Value)
			}
			seen[sym.Value] = true
			normArgs = append(normArgs, sym.Value)
			hasSpread = true
			i++ // consumed symbol after spread
		case *Symbol:
			if seen[a.Value] {
				return nil, false, fmt.Errorf("duplicate parameter name '%s'", a.Value)
			}
			seen[a.Value] = true
			normArgs = append(normArgs, a.Value)
		default:
			return nil, false, fmt.Errorf("expected a symbol in parameter vector, got %T", arg)
		}
	}

	if fnType != nil {
		minArity, isVariadic := FnArity(fnType)
		if isVariadic != hasSpread {
			if isVariadic {
				return nil, false, fmt.Errorf("annotation declares variadic parameter '..' but defn does not")
			}
			return nil, false, fmt.Errorf("defn declares variadic parameter '..' but annotation does not")
		}
		expectedParams := len(fnType.Args)
		if len(normArgs) != expectedParams {
			return nil, false, fmt.Errorf("parameter count mismatch: annotation expects %d parameters (min %d), defn has %d", expectedParams, minArity, len(normArgs))
		}
	}

	return normArgs, hasSpread, nil
}
