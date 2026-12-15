package ast

import (
	"fmt"
	"strings"

	"github.com/sero-lang/sero/tokens"
)

// MethodHost is implemented by nominal type definitions (*NominalDef and *EnumDef)
// that can host `impl Type` type functions and linked protocol functions.
type MethodHost interface {
	Node
	DefName() *Symbol
	DefTypeParams() []string
	DefPackageID() string
	DefModuleKey() string
	GetMethods() map[string]*TypeFn
	GetProtocolMethods() map[string][]*ProtocolFn
	RegisterMethod(m *TypeFn)
	RegisterProtocolFn(name string, pf *ProtocolFn)
	SnapshotMethods() NominalMethodSnapshot
	RestoreMethods(snap NominalMethodSnapshot)
	InstantiateWithArgs(tok *tokens.Token, args []TypeAsserter) TypeAsserter
}

// EnumVariant represents a single variant declaration inside an `enum` definition:
//   - 0-payload unit variant:  `Red`, `None`
//   - 1-payload variant:       `Circle Int`, `Some a`
//   - N-payload variant:       `Rect Int Int`, `Node (Tree a) a (Tree a)`
type EnumVariant struct {
	Token    *tokens.Token
	Name     string
	Doc      string
	Payloads []TypeAsserter
}

// EnumDef defines a closed nominal algebraic data type declared via `enum`:
//
//	enum Color
//	    Red
//	    Green
//	    Blue
//
//	enum Maybe [a]
//	    None
//	    Some a
type EnumDef struct {
	Token           *tokens.Token
	Name            *Symbol
	Doc             string
	PackageID       string // canonical package path owning this definition (e.g. "core", "github.com/org/pkg", or "")
	ModuleKey       string // canonical module cache key where defined (empty for top-level script/REPL defs)
	TypeParams      []string
	Variants        []*EnumVariant
	VariantByName   map[string]*EnumVariant
	ZeroType        *EnumType // canonical *EnumType when len(TypeParams) == 0
	Methods         map[string]*TypeFn
	ProtocolMethods map[string][]*ProtocolFn
}

func (d *EnumDef) DefName() *Symbol                             { return d.Name }
func (d *EnumDef) DefTypeParams() []string                      { return d.TypeParams }
func (d *EnumDef) DefPackageID() string                         { return d.PackageID }
func (d *EnumDef) DefModuleKey() string                         { return d.ModuleKey }
func (d *EnumDef) GetMethods() map[string]*TypeFn               { return d.Methods }
func (d *EnumDef) GetProtocolMethods() map[string][]*ProtocolFn { return d.ProtocolMethods }

func (d *EnumDef) RegisterMethod(m *TypeFn) {
	if d.Methods == nil {
		d.Methods = make(map[string]*TypeFn)
	}
	d.Methods[m.Name] = m
}

func (d *EnumDef) RegisterProtocolFn(name string, pf *ProtocolFn) {
	if d.ProtocolMethods == nil {
		d.ProtocolMethods = make(map[string][]*ProtocolFn)
	}
	for _, existing := range d.ProtocolMethods[name] {
		if existing == pf {
			return
		}
	}
	d.ProtocolMethods[name] = append(d.ProtocolMethods[name], pf)
}

func (d *EnumDef) SnapshotMethods() NominalMethodSnapshot {
	snap := NominalMethodSnapshot{}
	if len(d.Methods) > 0 {
		snap.Methods = make(map[string]*TypeFn, len(d.Methods))
		for k, v := range d.Methods {
			snap.Methods[k] = v
		}
	}
	if len(d.ProtocolMethods) > 0 {
		snap.ProtocolMethods = make(map[string][]*ProtocolFn, len(d.ProtocolMethods))
		for k, list := range d.ProtocolMethods {
			cp := make([]*ProtocolFn, len(list))
			copy(cp, list)
			snap.ProtocolMethods[k] = cp
		}
	}
	return snap
}

func (d *EnumDef) RestoreMethods(snap NominalMethodSnapshot) {
	d.Methods = snap.Methods
	d.ProtocolMethods = snap.ProtocolMethods
}

func (d *EnumDef) InstantiateWithArgs(tok *tokens.Token, args []TypeAsserter) TypeAsserter {
	if len(args) == 0 && d.ZeroType != nil {
		return d.ZeroType
	}
	return &EnumType{Token: tok, Def: d, TypeArgs: args}
}

// Variant looks up a variant by name on this EnumDef.
func (d *EnumDef) Variant(name string) *EnumVariant {
	if d == nil || d.VariantByName == nil {
		return nil
	}
	return d.VariantByName[name]
}

// WildcardType returns the EnumType for an unconstrained value of this enum:
//   - concrete 0-param: d.ZeroType (e.g. `Color`)
//   - generic N-param:  `(Maybe _)` / `(Result _ _)` (nil entries represent wildcards)
func (d *EnumDef) WildcardType() *EnumType {
	if len(d.TypeParams) == 0 && d.ZeroType != nil {
		return d.ZeroType
	}
	args := make([]TypeAsserter, len(d.TypeParams))
	return &EnumType{
		Token:    d.Token,
		Def:      d,
		TypeArgs: args,
	}
}

// VariantConstructorFnType builds the static FnType for a payload-bearing variant constructor.
// For example, `Some` on `enum Maybe [a]` has type `(Fn [a] (Maybe a))` with TypeParams ["a"];
// `Ok` on `enum Result [e t]` has type `(Fn [t] (Result e t))` with TypeParams ["e", "t"].
func (d *EnumDef) VariantConstructorFnType(v *EnumVariant) *FnType {
	var ret TypeAsserter
	if len(d.TypeParams) == 0 && d.ZeroType != nil {
		ret = d.ZeroType
	} else {
		typeArgs := make([]TypeAsserter, len(d.TypeParams))
		for i, tp := range d.TypeParams {
			typeArgs[i] = &TypeVar{Token: v.Token, Name: tp}
		}
		ret = &EnumType{Token: v.Token, Def: d, TypeArgs: typeArgs}
	}
	args := append([]TypeAsserter(nil), v.Payloads...)
	return &FnType{
		Token:      v.Token,
		TypeParams: append([]string(nil), d.TypeParams...),
		Args:       args,
		ReturnType: ret,
	}
}

// VariantValue returns a runtime *EnumValue for a 0-payload variant or a callable
// *EnumConstructor for a 1+-payload variant.
func (d *EnumDef) VariantValue(v *EnumVariant, tok *tokens.Token) Node {
	if len(v.Payloads) == 0 {
		return &EnumValue{
			Token:   tok,
			Def:     d,
			Variant: v.Name,
			Type:    d.WildcardType(),
		}
	}
	return &EnumConstructor{
		Token:   tok,
		Def:     d,
		Variant: v,
		Type:    d.VariantConstructorFnType(v),
	}
}

func (d *EnumDef) String() string {
	if len(d.TypeParams) == 0 {
		return d.Name.Value
	}
	return fmt.Sprintf("enum %s [%s]", d.Name.Value, strings.Join(d.TypeParams, " "))
}

func (d *EnumDef) TokenLiteral() string {
	if d.Token != nil && d.Token.Literal != "" {
		return d.Token.Literal
	}
	return d.Name.Value
}

func (d *EnumDef) GetToken() *tokens.Token { return d.Token }
func (d *EnumDef) SetType(t TypeAsserter)  {}
func (d *EnumDef) GetType() TypeAsserter {
	if d.ZeroType != nil {
		return d.ZeroType
	}
	return nil
}

// EnumType represents an instantiated enum type:
//   - concrete 0-param: `Color` (TypeArgs is empty)
//   - applied generic:  `(Maybe Int)`, `(Result Str Int)`
//   - wildcard generic: `(Maybe _)`, `(Result _ Int)` (nil entry = unconstrained wildcard `_`)
type EnumType struct {
	Token    *tokens.Token
	Def      *EnumDef
	TypeArgs []TypeAsserter
}

func (t *EnumType) String() string {
	if len(t.TypeArgs) == 0 {
		return t.Def.Name.Value
	}
	parts := make([]string, len(t.TypeArgs))
	for i, a := range t.TypeArgs {
		if a == nil {
			parts[i] = "_"
		} else {
			parts[i] = TypeName(a)
		}
	}
	return fmt.Sprintf("(%s %s)", t.Def.Name.Value, strings.Join(parts, " "))
}

func (t *EnumType) TokenLiteral() string {
	if t.Token != nil && t.Token.Literal != "" {
		return t.Token.Literal
	}
	return t.Def.Name.Value
}

func (t *EnumType) GetToken() *tokens.Token { return t.Token }
func (t *EnumType) SetType(ta TypeAsserter) {}
func (t *EnumType) GetType() TypeAsserter   { return t }

// InstantiatedPayloads returns v.Payloads with Def.TypeParams substituted by t.TypeArgs.
// A payload whose type depends on a wildcard (nil) type argument is returned as nil,
// signaling an unconstrained payload type.
func (t *EnumType) InstantiatedPayloads(v *EnumVariant) []TypeAsserter {
	if len(v.Payloads) == 0 {
		return nil
	}
	if len(t.Def.TypeParams) == 0 || len(t.TypeArgs) == 0 {
		return append([]TypeAsserter(nil), v.Payloads...)
	}
	subst := make(map[string]TypeAsserter, len(t.Def.TypeParams))
	wildcards := make(map[string]bool)
	for i, name := range t.Def.TypeParams {
		if i < len(t.TypeArgs) && t.TypeArgs[i] != nil {
			subst[name] = t.TypeArgs[i]
		} else {
			wildcards[name] = true
		}
	}
	out := make([]TypeAsserter, len(v.Payloads))
	for i, p := range v.Payloads {
		if len(wildcards) > 0 {
			usesWildcard := false
			for _, tv := range CollectTypeVars(p) {
				if wildcards[tv] {
					usesWildcard = true
					break
				}
			}
			if usesWildcard {
				out[i] = nil
				continue
			}
		}
		out[i] = SubstituteType(p, subst)
	}
	return out
}

func (t *EnumType) ConstructType(node Node) error {
	_, err := t.AssertType(node)
	return err
}

func (t *EnumType) AssertType(node Node) (Node, error) {
	ev, ok := node.(*EnumValue)
	if !ok || ev.Def != t.Def {
		return nil, fmt.Errorf("expected %s, got %s", t.String(), DescribeValueType(node))
	}
	v := t.Def.Variant(ev.Variant)
	if v == nil || len(v.Payloads) != len(ev.Args) {
		return nil, fmt.Errorf("expected %s, got %s", t.String(), DescribeValueType(node))
	}
	if len(t.TypeArgs) > 0 && len(ev.Args) > 0 {
		payloads := t.InstantiatedPayloads(v)
		for i, arg := range ev.Args {
			if payloads[i] != nil && !MatchesValue(payloads[i], arg) {
				return nil, fmt.Errorf("expected %s, got %s", t.String(), DescribeValueType(node))
			}
		}
	}
	return ev, nil
}

// ZeroValue returns nil because enums have no implicit default value;
// struct fields of enum type must always be provided explicitly.
func (t *EnumType) ZeroValue() Node {
	return nil
}

// EnumValue is a runtime value constructed from an enum variant.
type EnumValue struct {
	Token   *tokens.Token
	Def     *EnumDef
	Variant string
	Args    []Node
	Type    *EnumType
}

func (v *EnumValue) TokenLiteral() string {
	if v.Token != nil && v.Token.Literal != "" {
		return v.Token.Literal
	}
	return v.Variant
}

func (v *EnumValue) String() string {
	if len(v.Args) == 0 {
		return v.Variant
	}
	parts := make([]string, len(v.Args))
	for i, a := range v.Args {
		if a == nil {
			parts[i] = "<nil>"
		} else {
			parts[i] = a.String()
		}
	}
	return fmt.Sprintf("(%s %s)", v.Variant, strings.Join(parts, " "))
}

func (v *EnumValue) GetToken() *tokens.Token { return v.Token }
func (v *EnumValue) SetType(t TypeAsserter) {
	if et, ok := t.(*EnumType); ok {
		v.Type = et
	}
}
func (v *EnumValue) GetType() TypeAsserter {
	if v.Type != nil {
		return v.Type
	}
	if v.Def != nil {
		return v.Def.WildcardType()
	}
	return nil
}

// EnumConstructor is a first-class callable constructor for a payload-bearing enum variant
// (e.g. `Shape.Circle`, `Shape.Rect`, `Some`, `Ok`, `Err`).
type EnumConstructor struct {
	Token   *tokens.Token
	Def     *EnumDef
	Variant *EnumVariant
	Type    *FnType
}

func (c *EnumConstructor) TokenLiteral() string {
	if c.Token != nil && c.Token.Literal != "" {
		return c.Token.Literal
	}
	return c.Variant.Name
}

func (c *EnumConstructor) String() string {
	return fmt.Sprintf("%s.%s", c.Def.Name.Value, c.Variant.Name)
}

func (c *EnumConstructor) GetToken() *tokens.Token { return c.Token }
func (c *EnumConstructor) SetType(t TypeAsserter) {
	if ft, ok := t.(*FnType); ok {
		c.Type = ft
	}
}
func (c *EnumConstructor) GetType() TypeAsserter { return c.Type }

// HasWildcardTypeArgs reports whether t is an *EnumType with at least one nil (wildcard) type arg.
func HasWildcardTypeArgs(t *EnumType) bool {
	if t == nil {
		return false
	}
	for _, a := range t.TypeArgs {
		if a == nil {
			return true
		}
	}
	return false
}

// MergeEnumTypes combines two EnumTypes sharing the same Def when their type arguments
// are compatible via wildcard `_` refinement (e.g. `(Maybe _)` + `(Maybe Int)` -> `(Maybe Int)`,
// `(Result Str _)` + `(Result _ Int)` -> `(Result Str Int)`).
func MergeEnumTypes(a, b *EnumType) (*EnumType, bool) {
	if a == nil || b == nil || a.Def != b.Def || len(a.TypeArgs) != len(b.TypeArgs) {
		return nil, false
	}
	if len(a.TypeArgs) == 0 {
		return a, true
	}
	merged := make([]TypeAsserter, len(a.TypeArgs))
	for i := range a.TypeArgs {
		ai, bi := a.TypeArgs[i], b.TypeArgs[i]
		switch {
		case ai == nil:
			merged[i] = bi
		case bi == nil:
			merged[i] = ai
		case IsAssignableTo(ai, bi) && IsAssignableTo(bi, ai):
			merged[i] = ai
		case IsAssignableTo(ai, bi):
			merged[i] = bi
		case IsAssignableTo(bi, ai):
			merged[i] = ai
		default:
			if aet, aOK := ai.(*EnumType); aOK {
				if bet, bOK := bi.(*EnumType); bOK {
					if sub, ok := MergeEnumTypes(aet, bet); ok {
						merged[i] = sub
						continue
					}
				}
			}
			return nil, false
		}
	}
	return &EnumType{Token: a.Token, Def: a.Def, TypeArgs: merged}, true
}

// NeedsExplicitInit reports whether a type has no implicit zero value (e.g. an enum or
// a struct/tuple/nominal containing an enum), meaning struct fields of this type must
// always be provided explicitly in struct literals.
func NeedsExplicitInit(t TypeAsserter) bool {
	return needsExplicitInitRec(t, make(map[TypeAsserter]bool))
}

func needsExplicitInitRec(t TypeAsserter, seen map[TypeAsserter]bool) bool {
	if t == nil {
		return false
	}
	if seen[t] {
		return false
	}
	seen[t] = true
	defer delete(seen, t)

	switch v := t.(type) {
	case *EnumType, *Protocol, *ScopeType, *TaskType, *ChanType, *SelectCaseType, *AtomType, *HandleType:
		return true
	case *NominalType:
		return needsExplicitInitRec(v.InstantiatedBody(), seen)
	case *StructType:
		for _, ft := range v.Entries {
			if needsExplicitInitRec(ft.Type, seen) {
				return true
			}
		}
		return false
	case *VecLiteralType:
		for _, el := range v.ElementType {
			if needsExplicitInitRec(el, seen) {
				return true
			}
		}
		return false
	case *Union:
		if len(v.Variants) == 0 {
			return false
		}
		return needsExplicitInitRec(v.Variants[0], seen)
	default:
		return false
	}
}
