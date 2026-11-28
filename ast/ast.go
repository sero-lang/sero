// Note: only variants and type alias can be used to explicitly type annotate values
// e.g.
// correct: let [x 1 user (User {:name Str :age Int})]
// incorrect: let [x (Int 1) users (List ...)]
// The reason being, we cannot create a token of reserved symbol if we want to make it play nice with macro
// ---
// There are 2 types of type definitions
// 1. type, compare it to def x 1
// .   type X Int
// 2. type function, compare it to defn f [x] (+ x 1)
// .   typefn X [T] (List T)
// They should be represented differently at AST level
// ---
// runtime associates variables with value
// compile time associates variables with types
// ---
package ast

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sero-lang/lm/tokens"
)

// rename it to Obj?
type Node interface {
	TokenLiteral() string
	String() string
	GetToken() *tokens.Token
	SetType(TypeAsserter)
	GetType() TypeAsserter
}

type TypeAsserter interface {
	AssertType(Node) (Node, error)
	ConstructType(Node) error
	// ZeroValue returns the default/zero value for this type (Go-like behavior)
	// e.g., "" for Str, 0 for Int, [] for Vec, () for List, false for Bool
	ZeroValue() Node
}

// Int
type IntType struct {
	Token *tokens.Token
}

func (i *IntType) String() string {
	if i.Token != nil && i.Token.Literal != "" {
		return i.Token.Literal
	}
	return "Int"
}
func (i *IntType) TokenLiteral() string {
	return i.String()
}

func (i *IntType) GetToken() *tokens.Token {
	return i.Token
}

func (i *IntType) SetType(t TypeAsserter) {
	// no-op
}
func (i *IntType) GetType() TypeAsserter {
	return i
}

func (i *IntType) ConstructType(node Node) error {
	num, err := i.AssertType(node)
	if err != nil {
		return err
	}
	num.SetType(i)
	return nil
}

func (i *IntType) AssertType(node Node) (Node, error) {
	num, ok := node.(*Number)
	if !ok {
		return nil, fmt.Errorf("expected int, got %T", node)
	}
	return num, nil
}

func (i *IntType) ZeroValue() Node {
	return &Number{Value: 0, Token: &tokens.Token{Type: "number", Literal: "0"}, Type: AIntType}
}

// Str
type StrType struct {
	Token *tokens.Token
}

func (s *StrType) String() string {
	if s.Token != nil && s.Token.Literal != "" {
		return s.Token.Literal
	}
	return "Str"
}
func (s *StrType) TokenLiteral() string {
	return s.String()
}

func (i *StrType) GetToken() *tokens.Token {
	return i.Token
}

func (i *StrType) SetType(t TypeAsserter) {
	// no-op
}

func (i *StrType) GetType() TypeAsserter {
	return i
}

func (s *StrType) ConstructType(node Node) error {
	val, err := s.AssertType(node)
	if err != nil {
		return err
	}
	val.SetType(s)
	return nil
}

func (s *StrType) AssertType(node Node) (Node, error) {
	_, ok := node.(*String)
	if !ok {
		return nil, fmt.Errorf("expected str")
	}
	return node, nil
}

func (s *StrType) ZeroValue() Node {
	return &String{Value: "", Token: &tokens.Token{Type: "string", Literal: ""}, Type: AStrType}
}

// Bool
type BoolType struct {
	Token *tokens.Token
}

func (b *BoolType) String() string {
	if b.Token != nil && b.Token.Literal != "" {
		return b.Token.Literal
	}
	return "Bool"
}
func (b *BoolType) TokenLiteral() string {
	return b.String()
}
func (i *BoolType) GetToken() *tokens.Token {
	return i.Token
}
func (i *BoolType) SetType(t TypeAsserter) {
	// no-op
}
func (i *BoolType) GetType() TypeAsserter {
	return i
}
func (b *BoolType) ConstructType(node Node) error {
	val, err := b.AssertType(node)
	if err != nil {
		return err
	}
	val.SetType(b)
	return nil
}
func (b *BoolType) AssertType(node Node) (Node, error) {
	_, ok := node.(*Boolean)
	if !ok {
		return nil, fmt.Errorf("expected bool")
	}
	return node, nil
}

func (b *BoolType) ZeroValue() Node {
	return &Boolean{Value: false, Token: &tokens.Token{Type: "boolean", Literal: "false"}, Type: ABoolType}
}

// Nil
type NilType struct {
	Token *tokens.Token
}

func (n *NilType) String() string {
	if n.Token != nil && n.Token.Literal != "" {
		return n.Token.Literal
	}
	return "Nil"
}
func (n *NilType) TokenLiteral() string {
	return n.String()
}
func (i *NilType) GetToken() *tokens.Token {
	return i.Token
}
func (i *NilType) SetType(t TypeAsserter) {
	// no-op
}
func (i *NilType) GetType() TypeAsserter {
	return i
}
func (n *NilType) ConstructType(node Node) error {
	val, err := n.AssertType(node)
	if err != nil {
		return err
	}
	val.SetType(n)
	return nil
}
func (n *NilType) AssertType(node Node) (Node, error) {
	_, ok := node.(*Nil)
	if !ok {
		return nil, fmt.Errorf("expected nil")
	}
	return node, nil
}

func (n *NilType) ZeroValue() Node {
	return &Nil{Token: &tokens.Token{Type: "nil", Literal: "nil"}, Type: ANilType}
}

type FieldType struct {
	Field Node
	Type  TypeAsserter
}

// type User {:name Str :age Int}
// let user (User {:name "Alice" :age 30})
// user :name // get
// user :name "Bob" // set
type StructType struct {
	Token   *tokens.Token
	Entries map[string]*FieldType
}

func (m *StructType) String() string {
	if m.Entries == nil {
		return "Struct"
	}
	keys := make([]string, 0, len(m.Entries))
	for k := range m.Entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var fields []string
	for _, k := range keys {
		kv := m.Entries[k]
		fields = append(fields, fmt.Sprintf("%s %s", kv.Field.String(), TypeName(kv.Type)))
	}
	return fmt.Sprintf("{%s}", strings.Join(fields, " "))
}
func (m *StructType) TokenLiteral() string {
	if m.Token != nil {
		return m.Token.Literal
	}
	return "Struct"
}
func (m *StructType) GetToken() *tokens.Token {
	return m.Token
}
func (m *StructType) SetType(t TypeAsserter) {
	// no-op
}
func (m *StructType) GetType() TypeAsserter {
	return m
}
func (m *StructType) ConstructType(node Node) error {
	mp, ok := node.(*Struct)
	if !ok {
		return fmt.Errorf("expected a struct")
	}
	if m.Entries == nil {
		mp.SetType(m)
		return nil
	}
	if mp.Entries == nil {
		mp.Entries = make(map[string]*StructField)
	}
	// Validate all provided fields before mutating mp.Entries
	for fieldName, fieldValue := range mp.Entries {
		fieldType, ok := m.Entries[fieldName]
		if !ok {
			return fmt.Errorf("unknown field %s", fieldName)
		}
		if _, err := fieldType.Type.AssertType(fieldValue.Value); err != nil {
			return fmt.Errorf("field %s: %v", fieldName, err)
		}
	}
	// Fill in missing fields with zero values (Go-like default values)
	for _, kv := range m.Entries {
		fieldName := kv.Field.String()
		if _, ok := mp.Entries[fieldName]; !ok {
			mp.Entries[fieldName] = &StructField{
				Key:   kv.Field,
				Value: kv.Type.ZeroValue(),
			}
		}
	}
	mp.SetType(m)
	return nil
}

func (m *StructType) AssertType(node Node) (Node, error) {
	mp, ok := node.(*Struct)
	if !ok {
		return nil, fmt.Errorf("expected a struct")
	}
	// If Entries is nil, match any struct (generic struct type)
	if m.Entries == nil {
		return mp, nil
	}
	// Validate present fields without mutating mp.Entries
	for fieldName, fieldValue := range mp.Entries {
		fieldType, ok := m.Entries[fieldName]
		if !ok {
			return nil, fmt.Errorf("unknown field %s", fieldName)
		}
		if _, err := fieldType.Type.AssertType(fieldValue.Value); err != nil {
			return nil, fmt.Errorf("field %s: %v", fieldName, err)
		}
	}
	return mp, nil
}

func (m *StructType) ZeroValue() Node {
	// Zero value for struct is an empty struct with all fields set to their zero values
	entries := make(map[string]*StructField)
	for fieldName, fieldType := range m.Entries {
		entries[fieldName] = &StructField{
			Key:   fieldType.Field,
			Value: fieldType.Type.ZeroValue(),
		}
	}
	return &Struct{
		Token:   &tokens.Token{Type: "struct", Literal: "{}"},
		Entries: entries,
		Type:    m,
	}
}

// e.g. List Int
type ListType struct {
	Token       *tokens.Token
	ElementType TypeAsserter
}

func (i *ListType) String() string {
	if i.ElementType == nil || i.ElementType == ExpType {
		return "List"
	}
	return fmt.Sprintf("(List %s)", TypeName(i.ElementType))
}
func (i *ListType) TokenLiteral() string {
	return i.String()
}
func (i *ListType) GetToken() *tokens.Token {
	return i.Token
}

func (i *ListType) SetType(t TypeAsserter) {
	// no-op
}
func (i *ListType) GetType() TypeAsserter {
	return i
}
func (i *ListType) ConstructType(node Node) error {
	val, err := i.AssertType(node)
	if err != nil {
		return err
	}
	val.SetType(i)
	return nil
}

func (m *ListType) AssertType(node Node) (Node, error) {
	args, ok := node.(*List)
	if !ok {
		return nil, fmt.Errorf("expected list")
	}
	if m.ElementType == nil || m.ElementType == ExpType {
		return args, nil
	}
	for _, elem := range args.Value {
		_, err := m.ElementType.AssertType(elem)
		if err != nil {
			return nil, err
		}
	}
	return args, nil
}

func (m *ListType) ZeroValue() Node {
	return &List{Token: tokens.Token{Type: "list", Literal: "()"}, Value: []Node{}, Type: m}
}

// e.g. Vec Int
type VecType struct {
	Token       *tokens.Token
	ElementType TypeAsserter
}

func (v *VecType) String() string {
	if v.ElementType == nil || v.ElementType == ExpType {
		return "Vec"
	}
	return fmt.Sprintf("(Vec %s)", TypeName(v.ElementType))
}
func (v *VecType) TokenLiteral() string {
	return v.String()
}
func (v *VecType) GetToken() *tokens.Token {
	return v.Token
}
func (v *VecType) SetType(t TypeAsserter) {
	// no-op
}
func (v *VecType) GetType() TypeAsserter {
	return v
}
func (v *VecType) ConstructType(node Node) error {
	val, err := v.AssertType(node)
	if err != nil {
		return err
	}
	val.SetType(v)
	return nil
}
func (v *VecType) AssertType(node Node) (Node, error) {
	vecArgs, ok := node.(*Vector)
	if !ok {
		return nil, fmt.Errorf("expected vector")
	}
	if v.ElementType == nil || v.ElementType == ExpType {
		return vecArgs, nil
	}
	for _, elem := range vecArgs.Value {
		_, err := v.ElementType.AssertType(elem)
		if err != nil {
			return nil, err
		}
	}
	return vecArgs, nil
}

func (v *VecType) ZeroValue() Node {
	return &Vector{Token: &tokens.Token{Type: "vector", Literal: "[]"}, Value: []Node{}, Type: v}
}

// e.g. type tuple [Int Str]
type VecLiteralType struct {
	Token       *tokens.Token
	ElementType []TypeAsserter
}

func (v *VecLiteralType) String() string {
	var elements []string
	for _, elem := range v.ElementType {
		elements = append(elements, TypeName(elem))
	}
	return fmt.Sprintf("[%s]", strings.Join(elements, " "))
}

func (v *VecLiteralType) TokenLiteral() string {
	return v.String()
}
func (v *VecLiteralType) GetToken() *tokens.Token {
	return v.Token
}
func (v *VecLiteralType) SetType(t TypeAsserter) {
	// no-op
}
func (v *VecLiteralType) GetType() TypeAsserter {
	return v
}
func (v *VecLiteralType) ConstructType(node Node) error {
	val, err := v.AssertType(node)
	if err != nil {
		return err
	}
	val.SetType(v)
	return nil
}
func (v *VecLiteralType) AssertType(node Node) (Node, error) {
	vec, ok := node.(*Vector)
	if !ok {
		return nil, fmt.Errorf("expected vector")
	}
	if len(vec.Value) != len(v.ElementType) {
		return nil, fmt.Errorf("expected vector of length %d, got %d", len(v.ElementType), len(vec.Value))
	}
	for index, elem := range vec.Value {
		_, err := v.ElementType[index].AssertType(elem)
		if err != nil {
			return nil, err
		}
	}
	return vec, nil
}

func (v *VecLiteralType) ZeroValue() Node {
	// Zero value is a vector with zero values for each element type
	elements := make([]Node, len(v.ElementType))
	for i, elemType := range v.ElementType {
		elements[i] = elemType.ZeroValue()
	}
	return &Vector{Token: &tokens.Token{Type: "vector", Literal: "[]"}, Value: elements, Type: v}
}

// e.g. Map Keyword Str
type MapType struct {
	Token     *tokens.Token
	KeyType   TypeAsserter
	ValueType TypeAsserter
}

func (m *MapType) String() string {
	keyNode, _ := m.KeyType.(Node)
	valNode, _ := m.ValueType.(Node)
	return fmt.Sprintf("(Map %s %s)", keyNode.String(), valNode.String())
}
func (m *MapType) TokenLiteral() string {
	return m.Token.Literal
}
func (m *MapType) GetToken() *tokens.Token {
	return m.Token
}
func (m *MapType) SetType(t TypeAsserter) {
	// no-op
}
func (m *MapType) GetType() TypeAsserter {
	return m
}
func (m *MapType) ConstructType(node Node) error {
	val, err := m.AssertType(node)
	if err != nil {
		return err
	}
	val.SetType(m)
	return nil
}
func (m *MapType) AssertType(node Node) (Node, error) {
	mp, ok := node.(*Struct)
	if !ok {
		return nil, fmt.Errorf("expected map/struct, got %T", node)
	}
	for _, kv := range mp.Entries {
		_, err := m.KeyType.AssertType(kv.Key)
		if err != nil {
			return nil, fmt.Errorf("key type mismatch: %v", err)
		}
		_, err = m.ValueType.AssertType(kv.Value)
		if err != nil {
			return nil, fmt.Errorf("value type mismatch: %v", err)
		}
	}
	return mp, nil
}

func (m *MapType) ZeroValue() Node {
	// Zero value for a map is an empty struct/map
	return &Struct{
		Token:   &tokens.Token{Type: "struct", Literal: "{}"},
		Entries: make(map[string]*StructField),
		Type:    m,
	}
}

// type <name> <builtin type>
// type Celcius Int
// type Fahrenheit Int
// type foo [Celcius]
// + (Celcius 1) 1 // is valid
// foo (Fahrenheit 1) // is invalid
type CustomType struct {
	Token *tokens.Token
	Name  *Symbol
	Def   TypeAsserter
}

func (d *CustomType) String() string {
	return d.Name.String()
}
func (d *CustomType) TokenLiteral() string {
	if d.Token != nil {
		return d.Token.Literal
	}
	return d.Name.String()
}
func (d *CustomType) GetToken() *tokens.Token {
	return d.Token
}
func (d *CustomType) SetType(t TypeAsserter) {
	// no-op
}
func (d *CustomType) GetType() TypeAsserter {
	return d
}
func (d *CustomType) ConstructType(node Node) error {
	// When wrapping a Union (e.g. ExecResult = Result ExecErr StdOut), validate
	// membership without overwriting the inner variant's concrete Type tag.
	if _, isUnion := d.Def.(*Union); isUnion {
		_, err := d.Def.AssertType(node)
		return err
	}
	if st, isStruct := d.Def.(*StructType); isStruct {
		if err := st.ConstructType(node); err != nil {
			return err
		}
		node.SetType(d)
		return nil
	}
	_, err := d.Def.AssertType(node)
	if err != nil {
		return err
	}
	node.SetType(d)
	return nil
}
func (d *CustomType) AssertType(node Node) (Node, error) {
	// Named union: delegate to underlying Union variants
	if _, isUnion := d.Def.(*Union); isUnion {
		if nodeAsserter, ok := node.GetType().(*CustomType); ok && d.Name.Value == nodeAsserter.Name.Value {
			return node, nil
		}
		return d.Def.AssertType(node)
	}

	// First check if node is already typed as this CustomType
	nodeAsserter, ok := node.GetType().(*CustomType)
	if ok {
		if d.Name.Value != nodeAsserter.Name.Value {
			return nil, fmt.Errorf("expected %s but got %s", d.Name.Value, nodeAsserter.Name.Value)
		}
		return node, nil
	}

	// For struct types: check anonymous structs without mutating node
	if _, isStructDef := d.Def.(*StructType); isStructDef {
		if _, isStruct := node.(*Struct); isStruct {
			_, err := d.Def.AssertType(node)
			if err != nil {
				return nil, fmt.Errorf("expected %s: %v", d.Name.Value, err)
			}
			return node, nil
		}
	}

	// For non-struct types or non-struct values: require explicit typing
	return nil, fmt.Errorf("expected %s but got %T", d.Name.Value, node)
}

func (d *CustomType) ZeroValue() Node {
	// Zero value for custom type is the zero value of its underlying definition
	val := d.Def.ZeroValue()
	if _, isUnion := d.Def.(*Union); !isUnion {
		val.SetType(d)
	}
	return val
}

// typefn <name> <args> <body>
// typefn Maybe [t]
//
//	Union Nil t
//
// typefn Result [e t]
//
//	Union e t
type TypeFn struct {
	Token *tokens.Token
	Name  *Symbol
	Args  []*Symbol
	Body  Node
}

func (t *TypeFn) String() string {
	var args []string
	for _, arg := range t.Args {
		args = append(args, arg.String())
	}
	return fmt.Sprintf("type %s [%s] %s", t.Name.String(), strings.Join(args, " "), t.Body.String())
}

func (t *TypeFn) TokenLiteral() string {
	return t.Token.Literal
}

func (t *TypeFn) GetToken() *tokens.Token {
	return t.Token
}

func (t *TypeFn) SetType(ta TypeAsserter) {
	// no-op
}

func (t *TypeFn) GetType() TypeAsserter {
	return nil
}

// typefn Maybe [t] (Union Nil t)
// typefn Result [e t] (Union t e)
// type Exp (Union Nil Int Str Bool Keyword Symbol Struct (List Exp) (Map Str Exp) (Vec Exp))
// Union cannot create new custom types in place
// it can only be used to create a union of existing types
type Union struct {
	Token    *tokens.Token
	Variants []TypeAsserter
}

func (u *Union) String() string {
	if u == ExpType {
		return "Expr"
	}
	var variants []string
	for _, v := range u.Variants {
		if v == u {
			variants = append(variants, "<self>")
			continue
		}
		variants = append(variants, TypeName(v))
	}
	return fmt.Sprintf("(Union %s)", strings.Join(variants, " "))
}

func (u *Union) TokenLiteral() string {
	if u.Token != nil {
		return u.Token.Literal
	}
	return "Union"
}

func (u *Union) GetToken() *tokens.Token {
	return u.Token
}

func (u *Union) SetType(t TypeAsserter) {
	// no-op
}

func (u *Union) GetType() TypeAsserter {
	return u
}

func (u *Union) ConstructType(node Node) error {
	_, err := u.AssertType(node)
	return err
}

func (u *Union) AssertType(node Node) (Node, error) {
	if u == ExpType {
		return node, nil
	}
	var lastErr error
	for _, variant := range u.Variants {
		val, err := variant.AssertType(node)
		if err == nil {
			return val, nil
		}
		lastErr = err
	}
	return nil, fmt.Errorf("no variants matched. last error: %v", lastErr)
}

func (u *Union) ZeroValue() Node {
	// Zero value for union is the zero value of the first variant
	// This is somewhat arbitrary but matches common patterns (e.g., Maybe returns Nil)
	if len(u.Variants) > 0 {
		return u.Variants[0].ZeroValue()
	}
	return &Nil{Token: &tokens.Token{Type: "nil", Literal: "nil"}, Type: ANilType}
}

// Fn [Int Int] Int
type FnType struct {
	Token       *tokens.Token
	TypeParams  []string
	Constraints []*TypeConstraint
	Args        []TypeAsserter
	ReturnType  TypeAsserter
}

// IsGeneric reports whether this function type introduces quantified type variables.
func (d *FnType) IsGeneric() bool {
	return len(d.TypeParams) > 0
}

func (d *FnType) String() string {
	var args []string
	for _, arg := range d.Args {
		args = append(args, TypeName(arg))
	}
	if len(d.Constraints) > 0 {
		return fmt.Sprintf("(Fn [%s] %s where %s)", strings.Join(args, " "), TypeName(d.ReturnType), FormatConstraints(d.Constraints))
	}
	return fmt.Sprintf("(Fn [%s] %s)", strings.Join(args, " "), TypeName(d.ReturnType))
}

func (d *FnType) TokenLiteral() string {
	if d.Token != nil {
		return d.Token.Literal
	}
	return "Fn"
}
func (d *FnType) GetToken() *tokens.Token {
	return d.Token
}
func (d *FnType) SetType(t TypeAsserter) {
	// no-op
}
func (d *FnType) ConstructType(node Node) error {
	// no-op
	return nil
}
func (d *FnType) GetType() TypeAsserter {
	return d
}

// AssertType validates that node is a callable value (*Fn, *BuiltIn, or *ProtocolFn)
// whose signature is compatible with this FnType.
func (d *FnType) AssertType(node Node) (Node, error) {
	switch c := node.(type) {
	case *Fn:
		if fnT, ok := c.Type.(*FnType); ok && IsAssignableTo(fnT, d, false) {
			return c, nil
		}
		return nil, fmt.Errorf("expected %s, got %s", d.String(), TypeName(c.Type))
	case *BuiltIn:
		if fnT, ok := c.Type.(*FnType); ok && IsAssignableTo(fnT, d, false) {
			return c, nil
		}
		return nil, fmt.Errorf("expected %s, got %s", d.String(), TypeName(c.Type))
	case *ProtocolFn:
		if IsAssignableTo(&ProtocolMethodType{Fn: c}, d, false) {
			return c, nil
		}
		return nil, fmt.Errorf("expected %s, got protocol method %s", d.String(), c.Name)
	default:
		return nil, fmt.Errorf("expected %s, got %T", d.String(), node)
	}
}

func (d *FnType) ZeroValue() Node {
	// Functions don't have a meaningful zero value, return nil
	return &Nil{Token: &tokens.Token{Type: "nil", Literal: "nil"}, Type: ANilType}
}

// verdict type
// type concat (Fn [..Str] Str)
// type + (Fn [Int ..Int] Int)
type VariadicType struct {
	Token       *tokens.Token
	ElementType TypeAsserter
}

func (i *VariadicType) String() string {
	return fmt.Sprintf("..%s", TypeName(i.ElementType))
}
func (i *VariadicType) TokenLiteral() string {
	if i.Token != nil {
		return i.Token.Literal
	}
	return ".."
}

func (i *VariadicType) GetToken() *tokens.Token {
	return i.Token
}

func (i *VariadicType) SetType(t TypeAsserter) {
	// no-op
}
func (i *VariadicType) GetType() TypeAsserter {
	return i
}

func (i *VariadicType) ConstructType(node Node) error {
	return nil
}

func (i *VariadicType) AssertType(node Node) (Node, error) {
	args, ok := node.(*List)
	if !ok {
		return nil, fmt.Errorf("expected list but got %T", node)
	}
	if i.ElementType == nil || i.ElementType == ExpType {
		return args, nil
	}
	for _, arg := range args.Value {
		_, err := i.ElementType.AssertType(arg)
		if err != nil {
			return nil, err
		}
	}
	return args, nil
}

func (i *VariadicType) ZeroValue() Node {
	// Zero value for variadic is an empty list
	return &List{Token: tokens.Token{Type: "list", Literal: "()"}, Value: []Node{}, Type: AListType}
}

// Symbol
type SymbolType struct {
	Token *tokens.Token
}

func (i *SymbolType) String() string {
	if i.Token != nil && i.Token.Literal != "" {
		return i.Token.Literal
	}
	return "Symbol"
}
func (i *SymbolType) TokenLiteral() string {
	return i.String()
}

func (i *SymbolType) GetToken() *tokens.Token {
	return i.Token
}

func (i *SymbolType) SetType(t TypeAsserter) {
	// no-op
}
func (i *SymbolType) GetType() TypeAsserter {
	return i
}

func (i *SymbolType) ConstructType(node Node) error {
	return nil
}

func (i *SymbolType) AssertType(node Node) (Node, error) {
	sym, ok := node.(*Symbol)
	if !ok {
		return nil, fmt.Errorf("expected a symbol, got %T", node)
	}
	return sym, nil
}

func (i *SymbolType) ZeroValue() Node {
	// Symbol doesn't have a meaningful zero value, return an empty symbol
	return &Symbol{Value: "", Token: &tokens.Token{Type: "symbol", Literal: ""}, Type: ASymbolType}
}

// Keyword
type KeywordType struct {
	Token *tokens.Token
}

func (k *KeywordType) String() string {
	if k.Token != nil && k.Token.Literal != "" {
		return k.Token.Literal
	}
	return "Keyword"
}
func (k *KeywordType) TokenLiteral() string {
	return k.String()
}
func (k *KeywordType) GetToken() *tokens.Token {
	return k.Token
}
func (k *KeywordType) SetType(t TypeAsserter) {
	// no-op
}
func (k *KeywordType) GetType() TypeAsserter {
	return k
}
func (k *KeywordType) ConstructType(node Node) error {
	val, err := k.AssertType(node)
	if err != nil {
		return err
	}
	val.SetType(k)
	return nil
}
func (k *KeywordType) AssertType(node Node) (Node, error) {
	kw, ok := node.(*Keyword)
	if !ok {
		return nil, fmt.Errorf("expected a keyword, got %T", node)
	}
	return kw, nil
}
func (k *KeywordType) ZeroValue() Node {
	return &Keyword{Value: ":", Token: &tokens.Token{Type: tokens.KEYWORD, Literal: ":"}, Type: k}
}
