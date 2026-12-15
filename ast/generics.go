package ast

import (
	"fmt"
	"strings"

	"github.com/sero-lang/sero/tokens"
)

// TypeVar represents a quantified or rigid generic type variable (e.g. a, b, item).
// Type variables are erased after Phase 2 static checking and carry no runtime overhead.
type TypeVar struct {
	Token *tokens.Token
	Name  string
}

func (v *TypeVar) String() string {
	return v.Name
}

func (v *TypeVar) TokenLiteral() string {
	if v.Token != nil && v.Token.Literal != "" {
		return v.Token.Literal
	}
	return v.Name
}

func (v *TypeVar) GetToken() *tokens.Token {
	return v.Token
}

func (v *TypeVar) SetType(t TypeAsserter) {
	// no-op
}

func (v *TypeVar) GetType() TypeAsserter {
	return v
}

func (v *TypeVar) AssertType(node Node) (Node, error) {
	// Type variables are erased after static checking.
	return node, nil
}

func (v *TypeVar) ConstructType(node Node) error {
	return fmt.Errorf("cannot construct type variable '%s' directly", v.Name)
}

func (v *TypeVar) ZeroValue() Node {
	return NilValue()
}

// TypeConstraint represents a single protocol constraint inside a `where` clause,
// such as `(Combinable a)` or `(Merge a b out)`.
type TypeConstraint struct {
	Token        *tokens.Token
	ProtocolName string
	Protocol     *Protocol
	Args         []TypeAsserter
}

func (c *TypeConstraint) String() string {
	return fmt.Sprintf("(%s %s)", c.ProtocolName, formatTypeList(c.Args))
}

func (c *TypeConstraint) Key() string {
	if c.Protocol != nil {
		return protocolBaseKey(c.Protocol) + ":" + TupleTypeKey(c.Args)
	}
	return c.ProtocolName + ":" + TupleTypeKey(c.Args)
}

// IsUppercaseIdent reports whether name begins with an ASCII uppercase letter (A-Z).
func IsUppercaseIdent(name string) bool {
	return len(name) > 0 && name[0] >= 'A' && name[0] <= 'Z'
}

// IsLowercaseIdent reports whether name begins with an ASCII lowercase letter (a-z).
func IsLowercaseIdent(name string) bool {
	return len(name) > 0 && name[0] >= 'a' && name[0] <= 'z'
}

var builtinTypeTypos = map[string]string{
	"int":     "Int",
	"float":   "Float",
	"str":     "Str",
	"bytes":   "Bytes",
	"bool":    "Bool",
	"nil":     "Nil",
	"option":  "Option",
	"result":  "Result",
	"list":    "List",
	"vec":     "Vec",
	"map":     "Map",
	"struct":  "Struct",
	"expr":    "Expr",
	"symbol":  "Symbol",
	"keyword": "Keyword",
	"fn":      "Fn",
	"union":   "Union",
}

// IsBuiltinTypeTypo reports whether a lowercase symbol looks like a typo for a
// capitalized built-in type (e.g. `int` instead of `Int`).
func IsBuiltinTypeTypo(name string) (string, bool) {
	correct, ok := builtinTypeTypos[name]
	return correct, ok
}

// SubstituteType replaces every *TypeVar in t matching a key in subst with its
// mapped TypeAsserter. Safe on cyclic types such as ExpType or recursive unions.
func SubstituteType(t TypeAsserter, subst map[string]TypeAsserter) TypeAsserter {
	if t == nil || len(subst) == 0 || t == ExpType {
		return t
	}
	return substituteTypeRec(t, subst, make(map[*Union]*Union), make(map[*Union]bool))
}

func substituteTypeRec(t TypeAsserter, subst map[string]TypeAsserter, unionMemo map[*Union]*Union, usedCyclic map[*Union]bool) TypeAsserter {
	if t == nil || t == ExpType {
		return t
	}
	switch v := t.(type) {
	case *TypeVar:
		if rep, ok := subst[v.Name]; ok {
			return rep
		}
		return v
	case *NominalType:
		if len(v.TypeArgs) == 0 {
			return v
		}
		changed := false
		args := make([]TypeAsserter, len(v.TypeArgs))
		for i, arg := range v.TypeArgs {
			sub := substituteTypeRec(arg, subst, unionMemo, usedCyclic)
			args[i] = sub
			if sub != arg {
				changed = true
			}
		}
		if !changed {
			return v
		}
		return &NominalType{Token: v.Token, Def: v.Def, TypeArgs: args}
	case *EnumType:
		if len(v.TypeArgs) == 0 {
			return v
		}
		changed := false
		args := make([]TypeAsserter, len(v.TypeArgs))
		for i, arg := range v.TypeArgs {
			sub := substituteTypeRec(arg, subst, unionMemo, usedCyclic)
			args[i] = sub
			if sub != arg {
				changed = true
			}
		}
		if !changed {
			return v
		}
		return &EnumType{Token: v.Token, Def: v.Def, TypeArgs: args}
	case *ListType:
		if v.ElementType == nil {
			return v
		}
		sub := substituteTypeRec(v.ElementType, subst, unionMemo, usedCyclic)
		if sub == v.ElementType {
			return v
		}
		return &ListType{Token: v.Token, ElementType: sub}
	case *VecType:
		if v.ElementType == nil {
			return v
		}
		sub := substituteTypeRec(v.ElementType, subst, unionMemo, usedCyclic)
		if sub == v.ElementType {
			return v
		}
		return &VecType{Token: v.Token, ElementType: sub}
	case *VecLiteralType:
		changed := false
		elems := make([]TypeAsserter, len(v.ElementType))
		for i, el := range v.ElementType {
			sub := substituteTypeRec(el, subst, unionMemo, usedCyclic)
			elems[i] = sub
			if sub != el {
				changed = true
			}
		}
		if !changed {
			return v
		}
		return &VecLiteralType{Token: v.Token, ElementType: elems}
	case *MapType:
		k := substituteTypeRec(v.KeyType, subst, unionMemo, usedCyclic)
		val := substituteTypeRec(v.ValueType, subst, unionMemo, usedCyclic)
		if k == v.KeyType && val == v.ValueType {
			return v
		}
		return &MapType{Token: v.Token, KeyType: k, ValueType: val}
	case *ScopeType:
		if v.ErrorType == nil {
			return v
		}
		sub := substituteTypeRec(v.ErrorType, subst, unionMemo, usedCyclic)
		if sub == v.ErrorType {
			return v
		}
		return &ScopeType{Token: v.Token, ErrorType: sub}
	case *TaskType:
		if v.ElementType == nil {
			return v
		}
		sub := substituteTypeRec(v.ElementType, subst, unionMemo, usedCyclic)
		if sub == v.ElementType {
			return v
		}
		return &TaskType{Token: v.Token, ElementType: sub}
	case *ChanType:
		if v.ElementType == nil {
			return v
		}
		sub := substituteTypeRec(v.ElementType, subst, unionMemo, usedCyclic)
		if sub == v.ElementType {
			return v
		}
		return &ChanType{Token: v.Token, ElementType: sub}
	case *SelectCaseType:
		if v.ResultType == nil {
			return v
		}
		sub := substituteTypeRec(v.ResultType, subst, unionMemo, usedCyclic)
		if sub == v.ResultType {
			return v
		}
		return &SelectCaseType{Token: v.Token, ResultType: sub}
	case *AtomType:
		if v.ElementType == nil {
			return v
		}
		sub := substituteTypeRec(v.ElementType, subst, unionMemo, usedCyclic)
		if sub == v.ElementType {
			return v
		}
		return &AtomType{Token: v.Token, ElementType: sub}
	case *StructType:
		if v.Entries == nil {
			return v
		}
		changed := false
		entries := make(map[string]*FieldType, len(v.Entries))
		for k, ft := range v.Entries {
			sub := substituteTypeRec(ft.Type, subst, unionMemo, usedCyclic)
			entries[k] = &FieldType{Field: ft.Field, Type: sub, Doc: ft.Doc}
			if sub != ft.Type {
				changed = true
			}
		}
		if !changed {
			return v
		}
		return &StructType{Token: v.Token, Entries: entries}
	case *Union:
		if existing, ok := unionMemo[v]; ok {
			usedCyclic[existing] = true
			return existing
		}
		if !ContainsTypeVar(v) {
			return v
		}
		placeholder := &Union{Token: v.Token}
		unionMemo[v] = placeholder
		changed := false
		subs := make([]TypeAsserter, len(v.Variants))
		for i, variant := range v.Variants {
			sub := substituteTypeRec(variant, subst, unionMemo, usedCyclic)
			subs[i] = sub
			if sub != variant {
				changed = true
			}
		}
		delete(unionMemo, v)
		if !changed {
			return v
		}
		if usedCyclic[placeholder] {
			placeholder.Variants = flattenVariantsPreserveSelf(subs, placeholder)
			return placeholder
		}
		return CombineTypes(subs...)
	case *VariadicType:
		sub := substituteTypeRec(v.ElementType, subst, unionMemo, usedCyclic)
		if sub == v.ElementType {
			return v
		}
		return &VariadicType{Token: v.Token, ElementType: sub}
	case *FnType:
		activeSubst := subst
		if len(v.TypeParams) > 0 {
			shadowed := make(map[string]bool, len(v.TypeParams))
			for _, tp := range v.TypeParams {
				shadowed[tp] = true
			}
			filtered := make(map[string]TypeAsserter, len(subst))
			for k, val := range subst {
				if !shadowed[k] {
					filtered[k] = val
				}
			}
			if len(filtered) == 0 {
				return v
			}
			activeSubst = filtered
		}
		changed := false
		args := make([]TypeAsserter, len(v.Args))
		for i, a := range v.Args {
			sub := substituteTypeRec(a, activeSubst, unionMemo, usedCyclic)
			args[i] = sub
			if sub != a {
				changed = true
			}
		}
		ret := substituteTypeRec(v.ReturnType, activeSubst, unionMemo, usedCyclic)
		if ret != v.ReturnType {
			changed = true
		}
		var constraints []*TypeConstraint
		if len(v.Constraints) > 0 {
			constraints = make([]*TypeConstraint, len(v.Constraints))
			for i, c := range v.Constraints {
				sc := SubstituteConstraint(c, activeSubst)
				constraints[i] = sc
				if sc != c {
					changed = true
				}
			}
		}
		if !changed {
			return v
		}
		return &FnType{
			Token:       v.Token,
			TypeParams:  v.TypeParams,
			Constraints: constraints,
			Args:        args,
			ReturnType:  ret,
		}
	default:
		return v
	}
}

func flattenVariantsPreserveSelf(subs []TypeAsserter, self *Union) []TypeAsserter {
	var out []TypeAsserter
	seen := make(map[string]bool)
	var add func(t TypeAsserter)
	add = func(t TypeAsserter) {
		if t == nil || t == self {
			return
		}
		if u, ok := t.(*Union); ok && u != ExpType {
			for _, v := range u.Variants {
				add(v)
			}
			return
		}
		key := TypeKey(t)
		if !seen[key] {
			seen[key] = true
			out = append(out, t)
		}
	}
	for _, s := range subs {
		add(s)
	}
	return out
}

// SubstituteConstraint replaces type variables in a TypeConstraint's arguments.
func SubstituteConstraint(c *TypeConstraint, subst map[string]TypeAsserter) *TypeConstraint {
	if c == nil || len(subst) == 0 {
		return c
	}
	changed := false
	args := make([]TypeAsserter, len(c.Args))
	for i, a := range c.Args {
		sub := SubstituteType(a, subst)
		args[i] = sub
		if sub != a {
			changed = true
		}
	}
	if !changed {
		return c
	}
	return &TypeConstraint{
		Token:        c.Token,
		ProtocolName: c.ProtocolName,
		Protocol:     c.Protocol,
		Args:         args,
	}
}

// CollectTypeVars returns all distinct *TypeVar names referenced in t in left-to-right order.
func CollectTypeVars(t TypeAsserter) []string {
	var out []string
	CollectTypeVarsInto(t, make(map[string]bool), &out)
	return out
}

// CollectTypeVarsInto appends distinct *TypeVar names from t into out.
func CollectTypeVarsInto(t TypeAsserter, seenNames map[string]bool, out *[]string) {
	collectTypeVarsRec(t, make(map[TypeAsserter]bool), seenNames, out)
}

func collectTypeVarsRec(t TypeAsserter, seenNodes map[TypeAsserter]bool, seenNames map[string]bool, out *[]string) {
	if t == nil || t == ExpType {
		return
	}
	switch v := t.(type) {
	case *TypeVar:
		if !seenNames[v.Name] {
			seenNames[v.Name] = true
			*out = append(*out, v.Name)
		}
	case *NominalType:
		for _, arg := range v.TypeArgs {
			collectTypeVarsRec(arg, seenNodes, seenNames, out)
		}
	case *EnumType:
		for _, arg := range v.TypeArgs {
			collectTypeVarsRec(arg, seenNodes, seenNames, out)
		}
	case *ListType:
		collectTypeVarsRec(v.ElementType, seenNodes, seenNames, out)
	case *VecType:
		collectTypeVarsRec(v.ElementType, seenNodes, seenNames, out)
	case *VecLiteralType:
		for _, el := range v.ElementType {
			collectTypeVarsRec(el, seenNodes, seenNames, out)
		}
	case *MapType:
		collectTypeVarsRec(v.KeyType, seenNodes, seenNames, out)
		collectTypeVarsRec(v.ValueType, seenNodes, seenNames, out)
	case *ScopeType:
		collectTypeVarsRec(v.ErrorType, seenNodes, seenNames, out)
	case *TaskType:
		collectTypeVarsRec(v.ElementType, seenNodes, seenNames, out)
	case *ChanType:
		collectTypeVarsRec(v.ElementType, seenNodes, seenNames, out)
	case *SelectCaseType:
		collectTypeVarsRec(v.ResultType, seenNodes, seenNames, out)
	case *AtomType:
		collectTypeVarsRec(v.ElementType, seenNodes, seenNames, out)
	case *StructType:
		if v.Entries != nil {
			for _, ft := range v.Entries {
				collectTypeVarsRec(ft.Type, seenNodes, seenNames, out)
			}
		}
	case *Union:
		if seenNodes[v] {
			return
		}
		seenNodes[v] = true
		defer delete(seenNodes, v)
		for _, variant := range v.Variants {
			collectTypeVarsRec(variant, seenNodes, seenNames, out)
		}
	case *VariadicType:
		collectTypeVarsRec(v.ElementType, seenNodes, seenNames, out)
	case *FnType:
		for _, a := range v.Args {
			collectTypeVarsRec(a, seenNodes, seenNames, out)
		}
		collectTypeVarsRec(v.ReturnType, seenNodes, seenNames, out)
		for _, c := range v.Constraints {
			for _, ca := range c.Args {
				collectTypeVarsRec(ca, seenNodes, seenNames, out)
			}
		}
	}
}

// ContainsTypeVar reports whether t contains any *TypeVar.
func ContainsTypeVar(t TypeAsserter) bool {
	return len(CollectTypeVars(t)) > 0
}

// FormatConstraints formats a slice of TypeConstraint for diagnostic/display output.
func FormatConstraints(constraints []*TypeConstraint) string {
	parts := make([]string, len(constraints))
	for i, c := range constraints {
		parts[i] = c.String()
	}
	return strings.Join(parts, " ")
}
