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
	return i.Token.Literal
}
func (i *IntType) TokenLiteral() string {
	return i.Token.Literal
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
	num.SetType(i)
	return num, nil
}

func (i *IntType) ZeroValue() Node {
	return &Number{Value: 0, Token: &tokens.Token{Type: "number", Literal: "0"}}
}

// Str
type StrType struct {
	Token *tokens.Token
}

func (s *StrType) String() string {
	return s.Token.Literal
}
func (s *StrType) TokenLiteral() string {
	return s.Token.Literal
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
	return &String{Value: "", Token: &tokens.Token{Type: "string", Literal: ""}}
}

// Bool
type BoolType struct {
	Token *tokens.Token
}

func (b *BoolType) String() string {
	return b.Token.Literal
}
func (b *BoolType) TokenLiteral() string {
	return b.Token.Literal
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
	return &Boolean{Value: false, Token: &tokens.Token{Type: "boolean", Literal: "false"}}
}

// Nil
type NilType struct {
	Token *tokens.Token
}

func (n *NilType) String() string {
	return n.Token.Literal
}
func (n *NilType) TokenLiteral() string {
	return n.Token.Literal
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
	return &Nil{Token: &tokens.Token{Type: "nil", Literal: "nil"}}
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
	var fields []string
	for _, kv := range m.Entries {
		typeNode, _ := kv.Type.(Node)
		fields = append(fields, fmt.Sprintf("%s %s", kv.Field.String(), typeNode.String()))
	}
	return fmt.Sprintf("{%s}", strings.Join(fields, " "))
}
func (m *StructType) TokenLiteral() string {
	return m.Token.Literal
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
	mp, err := m.AssertType(node)
	if err != nil {
		return err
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
	// Ensure mp.Entries is initialized
	if mp.Entries == nil {
		mp.Entries = make(map[string]*StructField)
	}
	// Check all fields defined in the type
	// Fill in missing fields with zero values (Go-like default values)
	for _, kv := range m.Entries {
		fieldName := kv.Field.String()
		fieldValue, ok := mp.Entries[fieldName]
		if !ok {
			// Field is missing - fill with zero value
			mp.Entries[fieldName] = &StructField{
				Key:   kv.Field,
				Value: kv.Type.ZeroValue(),
			}
		} else {
			// Field exists - check type
			_, err := kv.Type.AssertType(fieldValue.Value)
			if err != nil {
				return nil, err
			}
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
	}
}

// e.g. List Int
type ListType struct {
	Token       *tokens.Token
	ElementType TypeAsserter
}

func (i *ListType) String() string {
	return fmt.Sprintf("List %s", i.Token.Literal)
}
func (i *ListType) TokenLiteral() string {
	return fmt.Sprintf("List %s", i.Token.Literal)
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
	// TODO: bug here, need to assert each element
	args, ok := node.(*List)
	if !ok {
		return nil, fmt.Errorf("expected list")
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
	return &List{Token: tokens.Token{Type: "list", Literal: "()"}, Value: []Node{}}
}

// e.g. Vec Int
type VecType struct {
	Token       *tokens.Token
	ElementType TypeAsserter
}

func (v *VecType) String() string {
	elemNode, _ := v.ElementType.(Node)
	return fmt.Sprintf("(Vec %s)", elemNode.String())
}
func (v *VecType) TokenLiteral() string {
	return fmt.Sprintf("Vec %s", v.Token.Literal)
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
	for _, elem := range vecArgs.Value {
		_, err := v.ElementType.AssertType(elem)
		if err != nil {
			return nil, err
		}
	}
	return vecArgs, nil
}

func (v *VecType) ZeroValue() Node {
	return &Vector{Token: &tokens.Token{Type: "vector", Literal: "[]"}, Value: []Node{}}
}

// e.g. type tuple [Int Str]
type VecLiteralType struct {
	Token       *tokens.Token
	ElementType []TypeAsserter
}

func (v *VecLiteralType) String() string {
	var elements []string
	for _, elem := range v.ElementType {
		node, _ := elem.(Node)
		elements = append(elements, node.String())
	}
	return fmt.Sprintf("[%s]", strings.Join(elements, " "))
}

func (v *VecLiteralType) TokenLiteral() string {
	return fmt.Sprintf("Vec %s", v.Token.Literal)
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
	return &Vector{Token: &tokens.Token{Type: "vector", Literal: "[]"}, Value: elements}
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
	return d.Token.Literal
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
	_, err := d.Def.AssertType(node)
	if err != nil {
		return err
	}
	node.SetType(d)
	return nil
}
func (d *CustomType) AssertType(node Node) (Node, error) {
	// First check if node is already typed as this CustomType
	nodeAsserter, ok := node.GetType().(*CustomType)
	if ok {
		if d.Name.Value != nodeAsserter.Name.Value {
			return nil, fmt.Errorf("expected %s but got %s", d.Name.Value, nodeAsserter.Name.Value)
		}
		return node, nil
	}

	// For struct types: allow implicit type cast from anonymous structs
	// This enables passing {} as ExecConfig and having zero values filled in
	if _, isStructDef := d.Def.(*StructType); isStructDef {
		if _, isStruct := node.(*Struct); isStruct {
			_, err := d.Def.AssertType(node)
			if err != nil {
				return nil, fmt.Errorf("expected %s: %v", d.Name.Value, err)
			}
			// Set the custom type on the node
			node.SetType(d)
			return node, nil
		}
	}

	// For non-struct types or non-struct values: require explicit typing
	return nil, fmt.Errorf("expected %s but got %T", d.Name.Value, node)
}

func (d *CustomType) ZeroValue() Node {
	// Zero value for custom type is the zero value of its underlying definition
	return d.Def.ZeroValue()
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
	return fmt.Sprintf("typefn %s [%s] %s", t.Name.String(), strings.Join(args, " "), t.Body.String())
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
	var variants []string
	for _, v := range u.Variants {
		node, _ := v.(Node)
		variants = append(variants, node.String())
	}
	return fmt.Sprintf("Union %s", strings.Join(variants, " "))
}

func (u *Union) TokenLiteral() string {
	return u.Token.Literal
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
	return nil
}

func (u *Union) AssertType(node Node) (Node, error) {
	var lastErr error
	for _, variant := range u.Variants {
		//fmt.Println(node.String(), node.GetType())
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
	return &Nil{Token: &tokens.Token{Type: "nil", Literal: "nil"}}
}

// Fn [Int Int] Int)
type FnType struct {
	Token      *tokens.Token
	Args       []TypeAsserter
	ReturnType TypeAsserter
}

func (d *FnType) String() string {
	var args []string
	for _, arg := range d.Args {
		argNode, _ := arg.(Node)
		args = append(args, argNode.String())
	}
	returnTypeNode, _ := d.ReturnType.(Node)
	return fmt.Sprintf("Fn [%s] %s", strings.Join(args, " "), returnTypeNode.String())
}

func (d *FnType) TokenLiteral() string {
	return d.Token.Literal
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
func (d *FnType) AssertType(node Node) (Node, error) {
	args, ok := node.(*List)
	if !ok {
		return nil, fmt.Errorf("expected vector but got %T", node)
	}
	for i, arg := range args.Value {
		_, err := d.Args[i].AssertType(arg)
		if err != nil {
			return nil, err
		}
	}
	return args, nil
}

func (d *FnType) ZeroValue() Node {
	// Functions don't have a meaningful zero value, return nil
	return &Nil{Token: &tokens.Token{Type: "nil", Literal: "nil"}}
}

// verdict type
// type concat (Fn [..Str] Str)
// type + (Fn [Int ..Int] Int)
type VariadicType struct {
	Token       *tokens.Token
	ElementType TypeAsserter
}

func (i *VariadicType) String() string {
	return fmt.Sprintf("..%s", i.ElementType.(Node).String())
}
func (i *VariadicType) TokenLiteral() string {
	return i.Token.Literal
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
	return &List{Token: tokens.Token{Type: "list", Literal: "()"}, Value: []Node{}}
}

// Int
type SymbolType struct {
	Token *tokens.Token
}

func (i *SymbolType) String() string {
	return i.Token.Literal
}
func (i *SymbolType) TokenLiteral() string {
	return i.Token.Literal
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
	sym.SetType(i)
	return sym, nil
}

func (i *SymbolType) ZeroValue() Node {
	// Symbol doesn't have a meaningful zero value, return an empty symbol
	return &Symbol{Value: "", Token: &tokens.Token{Type: "symbol", Literal: ""}}
}

// Keyword
type KeywordType struct {
	Token *tokens.Token
}

func (k *KeywordType) String() string {
	return k.Token.Literal
}
func (k *KeywordType) TokenLiteral() string {
	return k.Token.Literal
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
	kw.SetType(k)
	return kw, nil
}
func (k *KeywordType) ZeroValue() Node {
	return &Keyword{Value: ":", Token: &tokens.Token{Type: tokens.KEYWORD, Literal: ":"}, Type: k}
}
