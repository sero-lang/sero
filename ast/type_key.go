package ast

import (
	"fmt"
	"sort"
	"strings"
)

// TypeName returns a concise, human-readable name for a TypeAsserter.
// Safe on cyclic types such as ExpType or recursive union aliases (e.g. Tree [a]).
func TypeName(t TypeAsserter) string {
	return typeNameRec(t, make(map[*Union]bool))
}

func typeNameRec(t TypeAsserter, seen map[*Union]bool) string {
	if t == nil {
		return "<nil>"
	}
	if t == ExpType {
		return "Expr"
	}
	if IsErrorType(t) {
		return "<error>"
	}
	switch v := t.(type) {
	case *Union:
		if seen[v] {
			return "<self>"
		}
		seen[v] = true
		defer delete(seen, v)
		variants := make([]string, len(v.Variants))
		for i, variant := range v.Variants {
			variants[i] = typeNameRec(variant, seen)
		}
		return fmt.Sprintf("(Union %s)", strings.Join(variants, " "))
	case *ListType:
		if v.ElementType == nil || v.ElementType == ExpType {
			return "List"
		}
		return fmt.Sprintf("(List %s)", typeNameRec(v.ElementType, seen))
	case *VecType:
		if v.ElementType == nil || v.ElementType == ExpType {
			return "Vec"
		}
		return fmt.Sprintf("(Vec %s)", typeNameRec(v.ElementType, seen))
	case *VecLiteralType:
		elems := make([]string, len(v.ElementType))
		for i, el := range v.ElementType {
			elems[i] = typeNameRec(el, seen)
		}
		return fmt.Sprintf("[%s]", strings.Join(elems, " "))
	case *MapType:
		if v.KeyType == nil && v.ValueType == nil {
			return "Map"
		}
		kName := "_"
		if v.KeyType != nil {
			kName = typeNameRec(v.KeyType, seen)
		}
		vName := "_"
		if v.ValueType != nil {
			vName = typeNameRec(v.ValueType, seen)
		}
		return fmt.Sprintf("(Map %s %s)", kName, vName)
	case *ScopeType:
		if v.ErrorType == nil {
			return "Scope"
		}
		return fmt.Sprintf("(Scope %s)", typeNameRec(v.ErrorType, seen))
	case *TaskType:
		if v.ElementType == nil {
			return "Task"
		}
		return fmt.Sprintf("(Task %s)", typeNameRec(v.ElementType, seen))
	case *ChanType:
		if v.ElementType == nil {
			return "Chan"
		}
		return fmt.Sprintf("(Chan %s)", typeNameRec(v.ElementType, seen))
	case *SelectCaseType:
		if v.ResultType == nil {
			return "SelectCase"
		}
		return fmt.Sprintf("(SelectCase %s)", typeNameRec(v.ResultType, seen))
	case *AtomType:
		if v.ElementType == nil {
			return "Atom"
		}
		return fmt.Sprintf("(Atom %s)", typeNameRec(v.ElementType, seen))
	case *HandleType:
		return "__Handle"
	case *StructType:
		if v.Entries == nil {
			return "Struct"
		}
		keys := make([]string, 0, len(v.Entries))
		for k := range v.Entries {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		fields := make([]string, 0, len(keys))
		for _, k := range keys {
			kv := v.Entries[k]
			fields = append(fields, fmt.Sprintf("%s %s", kv.Field.String(), typeNameRec(kv.Type, seen)))
		}
		return fmt.Sprintf("{%s}", strings.Join(fields, " "))
	case *NominalType:
		if len(v.TypeArgs) == 0 {
			return v.Def.Name.Value
		}
		args := make([]string, len(v.TypeArgs))
		for i, a := range v.TypeArgs {
			args[i] = typeNameRec(a, seen)
		}
		return fmt.Sprintf("(%s %s)", v.Def.Name.Value, strings.Join(args, " "))
	case *EnumType:
		if len(v.TypeArgs) == 0 {
			return v.Def.Name.Value
		}
		args := make([]string, len(v.TypeArgs))
		for i, a := range v.TypeArgs {
			if a == nil {
				args[i] = "_"
			} else {
				args[i] = typeNameRec(a, seen)
			}
		}
		return fmt.Sprintf("(%s %s)", v.Def.Name.Value, strings.Join(args, " "))
	case *FnType:
		args := make([]string, len(v.Args))
		for i, a := range v.Args {
			args[i] = typeNameRec(a, seen)
		}
		if len(v.Constraints) > 0 {
			return fmt.Sprintf("(Fn [%s] %s where %s)", strings.Join(args, " "), typeNameRec(v.ReturnType, seen), FormatConstraints(v.Constraints))
		}
		return fmt.Sprintf("(Fn [%s] %s)", strings.Join(args, " "), typeNameRec(v.ReturnType, seen))
	case *VariadicType:
		return ".." + typeNameRec(v.ElementType, seen)
	}
	if n, ok := t.(Node); ok {
		return n.String()
	}
	return fmt.Sprintf("%T", t)
}

func nominalBaseKey(def *NominalDef) string {
	if def == nil || def.Name == nil {
		return "Nominal:<nil>"
	}
	if def.ModuleKey != "" {
		return "Nominal:" + def.ModuleKey + "::" + def.Name.Value
	}
	return "Nominal:" + def.Name.Value
}

func enumBaseKey(def *EnumDef) string {
	if def == nil || def.Name == nil {
		return "Enum:<nil>"
	}
	if def.ModuleKey != "" {
		return "Enum:" + def.ModuleKey + "::" + def.Name.Value
	}
	return "Enum:" + def.Name.Value
}

func protocolBaseKey(p *Protocol) string {
	if p == nil || p.Name == nil {
		return "Protocol:<nil>"
	}
	if p.ModuleKey != "" {
		return "Protocol:" + p.ModuleKey + "::" + p.Name.Value
	}
	return "Protocol:" + p.Name.Value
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
	if IsErrorType(t) {
		return "<error>"
	}
	switch v := t.(type) {
	case *IntType:
		return "Int"
	case *FloatType:
		return "Float"
	case *StrType:
		return "Str"
	case *BytesType:
		return "Bytes"
	case *BoolType:
		return "Bool"
	case *NilType:
		return "Nil"
	case *SymbolType:
		return "Symbol"
	case *KeywordType:
		return "Keyword"
	case *NominalType:
		base := nominalBaseKey(v.Def)
		if len(v.TypeArgs) == 0 {
			return base
		}
		parts := make([]string, len(v.TypeArgs))
		for i, arg := range v.TypeArgs {
			parts[i] = typeKeyRec(arg, seen)
		}
		return base + "[" + strings.Join(parts, " ") + "]"
	case *EnumType:
		base := enumBaseKey(v.Def)
		if len(v.TypeArgs) == 0 {
			return base
		}
		parts := make([]string, len(v.TypeArgs))
		for i, arg := range v.TypeArgs {
			if arg == nil {
				parts[i] = "_"
			} else {
				parts[i] = typeKeyRec(arg, seen)
			}
		}
		return base + "[" + strings.Join(parts, " ") + "]"
	case *Protocol:
		return protocolBaseKey(v)
	case *ProtocolFnType:
		if v.Fn != nil && v.Fn.Protocol != nil && v.Fn.Protocol.ModuleKey != "" {
			return "ProtocolFn:" + v.Fn.Protocol.ModuleKey + "::" + v.Fn.Protocol.Name.Value + "." + v.Fn.Name
		}
		return "ProtocolFn:" + v.Fn.Name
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
		kKey := "_"
		if v.KeyType != nil {
			kKey = typeKeyRec(v.KeyType, seen)
		}
		vKey := "_"
		if v.ValueType != nil {
			vKey = typeKeyRec(v.ValueType, seen)
		}
		return "(Map " + kKey + " " + vKey + ")"
	case *ScopeType:
		if v.ErrorType == nil {
			return "Scope"
		}
		return "(Scope " + typeKeyRec(v.ErrorType, seen) + ")"
	case *TaskType:
		if v.ElementType == nil {
			return "Task"
		}
		return "(Task " + typeKeyRec(v.ElementType, seen) + ")"
	case *ChanType:
		if v.ElementType == nil {
			return "Chan"
		}
		return "(Chan " + typeKeyRec(v.ElementType, seen) + ")"
	case *SelectCaseType:
		if v.ResultType == nil {
			return "SelectCase"
		}
		return "(SelectCase " + typeKeyRec(v.ResultType, seen) + ")"
	case *AtomType:
		if v.ElementType == nil {
			return "Atom"
		}
		return "(Atom " + typeKeyRec(v.ElementType, seen) + ")"
	case *HandleType:
		return "__Handle"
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

// CanonicalTupleTypeKey returns TupleTypeKey after alpha-renaming all TypeVars
// left-to-right to $0, $1, ... so alpha-equivalent patterns (e.g. `(List a)` and `(List x)`)
// produce identical keys while non-equivalent patterns (e.g. `(List a)` vs `(List Int)`) differ.
func CanonicalTupleTypeKey(types []TypeAsserter) string {
	subst := make(map[string]TypeAsserter)
	nextID := 0
	for _, t := range types {
		for _, name := range CollectTypeVars(t) {
			if _, exists := subst[name]; !exists {
				subst[name] = &TypeVar{Name: fmt.Sprintf("$%d", nextID)}
				nextID++
			}
		}
	}
	if len(subst) == 0 {
		return TupleTypeKey(types)
	}
	norm := make([]TypeAsserter, len(types))
	for i, t := range types {
		norm[i] = SubstituteType(t, subst)
	}
	return TupleTypeKey(norm)
}

// RuntimeTypeTag extracts an O(1) runtime dispatch tag for a value node.
// exact is true when the tag uniquely identifies a primitive or 0-param nominal type
// eligible for O(1) ExactImpls lookup under strict nominal dispatch.
func RuntimeTypeTag(n Node) (tag string, exact bool) {
	if n == nil {
		return "Nil", true
	}
	switch v := n.(type) {
	case *NominalValue:
		tag := nominalBaseKey(v.Def)
		if len(v.Def.TypeParams) == 0 {
			return tag, true
		}
		return tag, false
	case *EnumValue:
		tag := enumBaseKey(v.Def)
		if len(v.Def.TypeParams) == 0 {
			return tag, true
		}
		return tag, false
	case *EnumConstructor:
		return "Fn", false
	case *Number:
		return "Int", true
	case *Float:
		return "Float", true
	case *String:
		return "Str", true
	case *Bytes:
		return "Bytes", true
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
	case *Map:
		return "Map", false
	case *ScopeValue:
		return "Scope", false
	case *TaskValue:
		return "Task", false
	case *ChanValue:
		return "Chan", false
	case *SelectCaseValue:
		return "SelectCase", false
	case *AtomValue:
		return "Atom", false
	case *HandleValue:
		return "__Handle", false
	case *Fn, *BuiltIn, *ProtocolFn, *PartialFn:
		return "Fn", false
	default:
		return fmt.Sprintf("Node:%T", n), false
	}
}

// ExactTagForType returns the O(1) ExactImpls tag for a TypeAsserter if it is an
// exact dispatch type (primitive or 0-param nominal type).
func ExactTagForType(t TypeAsserter) (string, bool) {
	switch v := t.(type) {
	case *IntType:
		return "Int", true
	case *FloatType:
		return "Float", true
	case *StrType:
		return "Str", true
	case *BytesType:
		return "Bytes", true
	case *BoolType:
		return "Bool", true
	case *NilType:
		return "Nil", true
	case *SymbolType:
		return "Symbol", true
	case *KeywordType:
		return "Keyword", true
	case *NominalType:
		if len(v.Def.TypeParams) == 0 {
			return nominalBaseKey(v.Def), true
		}
		return "", false
	case *EnumType:
		if len(v.Def.TypeParams) == 0 {
			return enumBaseKey(v.Def), true
		}
		return "", false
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
	if t == nil {
		return 0
	}
	if t == ExpType {
		return 10
	}
	switch v := t.(type) {
	case *NominalType:
		if len(v.TypeArgs) == 0 {
			return 100
		}
		if ContainsTypeVar(v) {
			return 85
		}
		return 95
	case *EnumType:
		if len(v.TypeArgs) == 0 {
			return 100
		}
		if ContainsTypeVar(v) {
			return 85
		}
		return 95
	case *IntType, *FloatType, *StrType, *BytesType, *BoolType, *NilType, *SymbolType, *KeywordType:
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

// ParseParamPatterns validates a function/message/fn parameter vector shape against an
// optional FnType. Parameters may be irrefutable patterns (symbols, wildcards `_`,
// struct patterns `{...}`, tuple vectors `[...]`, or nominal wrappers `(Type pat)`),
// with an optional trailing variadic symbol/wildcard `..rest` / `.._`.
//
// When every parameter is a plain non-`_` symbol, normArgs is populated for the fast
// O(1) argument-binding path; otherwise normArgs is nil and callers bind via ParamPats.
func ParseParamPatterns(argsNode Node, fnType *FnType) (pats []Node, normArgs []string, hasSpread bool, err error) {
	return ParseLoweredParamPatterns(argsNode, fnType, 0)
}

// ParseLoweredParamPatterns parses a parameter vector like ParseParamPatterns while
// accounting for dictCount leading hidden `$__dict_i` witness parameters prepended by Phase 2.
func ParseLoweredParamPatterns(argsNode Node, fnType *FnType, dictCount int) (pats []Node, normArgs []string, hasSpread bool, err error) {
	vec, ok := argsNode.(*Vector)
	if !ok {
		return nil, nil, false, fmt.Errorf("expected a parameter vector, got %T", argsNode)
	}
	allPlainSyms := true
	seen := make(map[string]bool, len(vec.Value))
	pats = make([]Node, 0, len(vec.Value))
	normArgs = make([]string, 0, len(vec.Value))

	for i := 0; i < len(vec.Value); i++ {
		arg := vec.Value[i]
		if _, isSpread := arg.(*Spread); isSpread {
			if i+1 >= len(vec.Value) {
				return nil, nil, false, fmt.Errorf("expected a parameter name after '..'")
			}
			if i+2 != len(vec.Value) {
				return nil, nil, false, fmt.Errorf("variadic parameter '..' must be the last parameter")
			}
			sym, ok := vec.Value[i+1].(*Symbol)
			if !ok {
				return nil, nil, false, fmt.Errorf("expected a symbol after '..', got %T", vec.Value[i+1])
			}
			if sym.Value == "_" {
				allPlainSyms = false
			} else {
				if seen[sym.Value] {
					return nil, nil, false, fmt.Errorf("duplicate parameter name '%s'", sym.Value)
				}
				seen[sym.Value] = true
				normArgs = append(normArgs, sym.Value)
			}
			pats = append(pats, sym)
			hasSpread = true
			i++
			continue
		}

		switch a := arg.(type) {
		case *Symbol:
			if a.Value == "_" {
				allPlainSyms = false
			} else {
				if seen[a.Value] {
					return nil, nil, false, fmt.Errorf("duplicate parameter name '%s'", a.Value)
				}
				seen[a.Value] = true
				normArgs = append(normArgs, a.Value)
			}
			pats = append(pats, a)
		case *Struct, *Vector, *List:
			allPlainSyms = false
			pats = append(pats, a)
		default:
			return nil, nil, false, fmt.Errorf("cannot use refutable pattern %s as parameter", arg.String())
		}
	}

	if fnType != nil {
		minArity, isVariadic := FnArity(fnType)
		if isVariadic != hasSpread {
			if isVariadic {
				return nil, nil, false, fmt.Errorf("annotation declares variadic parameter '..' but defn does not")
			}
			return nil, nil, false, fmt.Errorf("defn declares variadic parameter '..' but annotation does not")
		}
		expectedParams := len(fnType.Args) + dictCount
		if len(pats) != expectedParams {
			return nil, nil, false, fmt.Errorf("parameter count mismatch: annotation expects %d parameters (min %d), defn has %d", len(fnType.Args), minArity, len(pats)-dictCount)
		}
	}

	if !allPlainSyms {
		normArgs = nil
	}
	return pats, normArgs, hasSpread, nil
}
