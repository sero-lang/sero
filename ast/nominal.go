package ast

import (
	"fmt"
	"strings"

	"github.com/sero-lang/sero/tokens"
)

// NominalDef defines a nominal type declared via either:
//   - `struct Name {:field Type}` / `struct Name [t...] {:field Type}` (IsStruct = true)
//   - `type Name Underlying`       / `type Name [t...] Underlying`       (IsStruct = false)
//
// Concrete (0-parameter) definitions also have a canonical *NominalType in ZeroType.
type NominalDef struct {
	Token           *tokens.Token
	Name            *Symbol
	Doc             string
	PackageID       string // canonical package path owning this definition (e.g. "core", "github.com/org/pkg", or "")
	ModuleKey       string // canonical module cache key where defined (empty for top-level script/REPL defs)
	TypeParams      []string
	IsStruct        bool         // true for `struct`, false for nominal wrapper `type`
	Body            TypeAsserter // *StructType when IsStruct; underlying TypeAsserter otherwise
	ZeroType        *NominalType // canonical *NominalType when len(TypeParams) == 0
	Methods         map[string]*TypeFn
	ProtocolMethods map[string][]*ProtocolFn
}

// RegisterMethod attaches a type function to this NominalDef.
func (d *NominalDef) DefName() *Symbol                             { return d.Name }
func (d *NominalDef) DefTypeParams() []string                      { return d.TypeParams }
func (d *NominalDef) DefPackageID() string                         { return d.PackageID }
func (d *NominalDef) DefModuleKey() string                         { return d.ModuleKey }
func (d *NominalDef) GetMethods() map[string]*TypeFn               { return d.Methods }
func (d *NominalDef) GetProtocolMethods() map[string][]*ProtocolFn { return d.ProtocolMethods }

func (d *NominalDef) InstantiateWithArgs(tok *tokens.Token, args []TypeAsserter) TypeAsserter {
	if len(args) == 0 && d.ZeroType != nil {
		return d.ZeroType
	}
	return &NominalType{Token: tok, Def: d, TypeArgs: args}
}

func (d *NominalDef) RegisterMethod(m *TypeFn) {
	if d.Methods == nil {
		d.Methods = make(map[string]*TypeFn)
	}
	d.Methods[m.Name] = m
}

// RegisterProtocolFn links a protocol function onto this NominalDef so importing the
// type automatically makes its implemented protocol functions reachable via `x.fn` and `Type.fn`.
func (d *NominalDef) RegisterProtocolFn(name string, pf *ProtocolFn) {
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

// NominalMethodSnapshot stores a shallow copy of a NominalDef's function tables
// for transactional rollback (e.g. interactive REPL staging).
type NominalMethodSnapshot struct {
	Methods         map[string]*TypeFn
	ProtocolMethods map[string][]*ProtocolFn
}

// SnapshotMethods returns an isolated copy of d.Methods and d.ProtocolMethods.
func (d *NominalDef) SnapshotMethods() NominalMethodSnapshot {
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

// RestoreMethods restores d.Methods and d.ProtocolMethods from snap.
func (d *NominalDef) RestoreMethods(snap NominalMethodSnapshot) {
	d.Methods = snap.Methods
	d.ProtocolMethods = snap.ProtocolMethods
}

func (d *NominalDef) String() string {
	if len(d.TypeParams) == 0 {
		return d.Name.Value
	}
	kind := "type"
	if d.IsStruct {
		kind = "struct"
	}
	return fmt.Sprintf("%s %s [%s]", kind, d.Name.Value, strings.Join(d.TypeParams, " "))
}

func (d *NominalDef) TokenLiteral() string {
	if d.Token != nil && d.Token.Literal != "" {
		return d.Token.Literal
	}
	return d.Name.Value
}

func (d *NominalDef) GetToken() *tokens.Token {
	return d.Token
}

func (d *NominalDef) SetType(t TypeAsserter) {
	// no-op
}

func (d *NominalDef) GetType() TypeAsserter {
	if d.ZeroType != nil {
		return d.ZeroType
	}
	return nil
}

// ConstructInferred constructs a runtime *NominalValue for a parameterized NominalDef
// when type arguments were inferred statically (e.g. `(Err "bad")` or `(Box {:value 42})`).
// Never mutates the input node in place.
func (d *NominalDef) ConstructInferred(val Node, tok *tokens.Token) (*NominalValue, error) {
	if !d.IsStruct {
		return &NominalValue{
			Token: tok,
			Def:   d,
			Value: val,
		}, nil
	}
	st, ok := d.Body.(*StructType)
	if !ok {
		return nil, fmt.Errorf("internal error: nominal struct %s has non-struct body", d.Name.Value)
	}
	src, ok := val.(*Struct)
	if !ok {
		return nil, fmt.Errorf("%s: expected a struct literal, got %s", d.Name.Value, DescribeValueType(val))
	}
	fresh := cloneStructWithDefaults(src, st, AAnyStructType)
	return &NominalValue{
		Token: tok,
		Def:   d,
		Value: fresh,
	}, nil
}

// NominalType represents an instantiated nominal type:
//   - concrete 0-param: `User`, `MyInt` (TypeArgs is empty)
//   - generic applied: `(Box Int)`, `(Err Str)`, `(Node a)` (len(TypeArgs) == len(Def.TypeParams))
type NominalType struct {
	Token    *tokens.Token
	Def      *NominalDef
	TypeArgs []TypeAsserter
}

func (t *NominalType) String() string {
	if len(t.TypeArgs) == 0 {
		return t.Def.Name.Value
	}
	return fmt.Sprintf("(%s %s)", t.Def.Name.Value, formatTypeList(t.TypeArgs))
}

func (t *NominalType) TokenLiteral() string {
	if t.Token != nil && t.Token.Literal != "" {
		return t.Token.Literal
	}
	return t.Def.Name.Value
}

func (t *NominalType) GetToken() *tokens.Token {
	return t.Token
}

func (t *NominalType) SetType(ta TypeAsserter) {
	// no-op
}

func (t *NominalType) GetType() TypeAsserter {
	return t
}

// InstantiatedBody returns Def.Body with Def.TypeParams substituted by t.TypeArgs.
func (t *NominalType) InstantiatedBody() TypeAsserter {
	if len(t.Def.TypeParams) == 0 || len(t.TypeArgs) == 0 {
		return t.Def.Body
	}
	subst := make(map[string]TypeAsserter, len(t.Def.TypeParams))
	for i, name := range t.Def.TypeParams {
		if i < len(t.TypeArgs) {
			subst[name] = t.TypeArgs[i]
		}
	}
	return SubstituteType(t.Def.Body, subst)
}

// ConstructValue builds a new immutable *NominalValue wrapping val (or a fresh
// zero-filled *Struct copy for nominal structs) without mutating val in place.
func (t *NominalType) ConstructValue(val Node, tok *tokens.Token) (*NominalValue, error) {
	body := t.InstantiatedBody()
	if t.Def.IsStruct {
		st, ok := body.(*StructType)
		if !ok {
			return nil, fmt.Errorf("internal error: nominal struct %s has non-struct body", t.Def.Name.Value)
		}
		src, ok := val.(*Struct)
		if !ok {
			return nil, fmt.Errorf("%s: expected a struct, got %s", t.String(), DescribeValueType(val))
		}
		if st.Entries != nil {
			for fieldName, fieldVal := range src.Entries {
				fieldType, exists := st.Entries[fieldName]
				if !exists {
					return nil, fmt.Errorf("%s: unknown field %s", t.String(), fieldName)
				}
				if !MatchesValue(fieldType.Type, fieldVal.Value) {
					return nil, fmt.Errorf("%s: field %s: expected %s, got %s",
						t.String(), fieldName, TypeName(fieldType.Type), DescribeValueType(fieldVal.Value))
				}
			}
		}
		fresh := cloneStructWithDefaults(src, st, st)
		return &NominalValue{
			Token: tok,
			Def:   t.Def,
			Value: fresh,
			Type:  t,
		}, nil
	}

	if !MatchesValue(body, val) {
		return nil, fmt.Errorf("%s: expected %s, got %s", t.String(), TypeName(body), DescribeValueType(val))
	}
	return &NominalValue{
		Token: tok,
		Def:   t.Def,
		Value: val,
		Type:  t,
	}, nil
}

func (t *NominalType) ConstructType(node Node) error {
	_, err := t.AssertType(node)
	return err
}

func (t *NominalType) AssertType(node Node) (Node, error) {
	nv, ok := node.(*NominalValue)
	if !ok {
		return nil, fmt.Errorf("expected %s, got %s", t.String(), DescribeValueType(node))
	}
	if nv.Def != t.Def {
		return nil, fmt.Errorf("expected %s, got %s", t.String(), DescribeValueType(node))
	}
	if len(t.TypeArgs) > 0 {
		body := t.InstantiatedBody()
		if !MatchesValue(body, nv.Value) {
			return nil, fmt.Errorf("expected %s, got %s", t.String(), DescribeValueType(node))
		}
	}
	return nv, nil
}

func (t *NominalType) ZeroValue() Node {
	body := t.InstantiatedBody()
	return &NominalValue{
		Token: t.Token,
		Def:   t.Def,
		Value: body.ZeroValue(),
		Type:  t,
	}
}

// NominalValue is the runtime wrapper for every value constructed from a nominal
// `struct` or `type` definition. It wraps its inner AST node without mutating it,
// so nested nominal values like `(Err (User {:name "alice"}))` preserve every layer.
type NominalValue struct {
	Token *tokens.Token
	Def   *NominalDef
	Value Node         // fresh *Struct for nominal structs; wrapped inner Node for nominal wrappers
	Type  *NominalType // concrete *NominalType (may be nil for erased inferred generics)
}

func (v *NominalValue) TokenLiteral() string {
	if v.Token != nil && v.Token.Literal != "" {
		return v.Token.Literal
	}
	return v.Def.Name.Value
}

func (v *NominalValue) String() string {
	if v.Value == nil {
		return fmt.Sprintf("(%s nil)", v.Def.Name.Value)
	}
	return fmt.Sprintf("(%s %s)", v.Def.Name.Value, v.Value.String())
}

func (v *NominalValue) GetToken() *tokens.Token {
	return v.Token
}

func (v *NominalValue) SetType(t TypeAsserter) {
	if nt, ok := t.(*NominalType); ok {
		v.Type = nt
	}
}

func (v *NominalValue) GetType() TypeAsserter {
	if v.Type != nil {
		return v.Type
	}
	if v.Def != nil && v.Def.ZeroType != nil {
		return v.Def.ZeroType
	}
	return nil
}

// HasErasedTypeVarZeroDependency reports whether a field type in an uninstantiated
// generic struct depends on a type variable for its ZeroValue (e.g. bare `t`, `[t Int]`,
// or `(Box t)`), meaning omitting that field without explicit type arguments would be unsound.
func HasErasedTypeVarZeroDependency(t TypeAsserter) bool {
	return hasErasedZeroDepRec(t, make(map[*NominalDef]bool))
}

func hasErasedZeroDepRec(t TypeAsserter, seen map[*NominalDef]bool) bool {
	if t == nil {
		return false
	}
	switch v := t.(type) {
	case *TypeVar:
		return true
	case *ListType, *VecType, *MapType, *FnType:
		// Zero values are (), [], {}, nil — independent of element type vars.
		return false
	case *Union:
		if len(v.Variants) == 0 {
			return false
		}
		return hasErasedZeroDepRec(v.Variants[0], seen)
	case *VecLiteralType:
		for _, el := range v.ElementType {
			if hasErasedZeroDepRec(el, seen) {
				return true
			}
		}
		return false
	case *StructType:
		for _, ft := range v.Entries {
			if hasErasedZeroDepRec(ft.Type, seen) {
				return true
			}
		}
		return false
	case *NominalType:
		if seen[v.Def] {
			return false
		}
		seen[v.Def] = true
		defer delete(seen, v.Def)
		return hasErasedZeroDepRec(v.InstantiatedBody(), seen)
	default:
		return false
	}
}
