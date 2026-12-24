package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/sero-lang/sero/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func checkSelectorCode(t *testing.T, env *TypeEnv, loader ModuleLoader, code string) (ast.TypeAsserter, error) {
	t.Helper()
	p := parser.NewParser(code)
	p.Parse()
	require.Empty(t, p.Errors, "parse errors: %v", p.Errors)
	_, typ, err := New(loader).Check(p.Program, env)
	return typ, err
}

func TestInherentImplTypeChecking(t *testing.T) {
	t.Run("concrete inherent impl with multiple messages and mutual calls", func(t *testing.T) {
		env := newTestTypeEnv()
		code := `
struct User {:name Str :age Int}

impl User
    anno label [User] Str
    defn label [u]
        :name u
    anno greet [User Str] Str
    defn greet [u prefix]
        ", ".join [prefix (u.label)]

def u (User {:name "alice" :age 30})
u.greet "hello"
`
		got, err := checkSelectorCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, ast.AStrType, got)
	})

	t.Run("generic inherent impl (Box t) with method-level generic", func(t *testing.T) {
		env := newTestTypeEnv()
		code := `
struct Box [t] {:val t}

impl (Box t)
    anno get [(Box t)] t
    defn get [b]
        :val b
    anno map_box [(Box t) (Fn [t] u)] (Box u)
    defn map_box [b f]
        Box {:val (f (:val b))}

def b (Box {:val 41})
def b2 (b.map_box (fn [n] (n.+ 1)))
b2.get
`
		got, err := checkSelectorCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, ast.AIntType, got)
	})

	t.Run("rejects inherent impl errors", func(t *testing.T) {
		cases := []struct {
			name    string
			code    string
			wantErr string
		}{
			{
				name: "missing anno before defn",
				code: `
struct User {:name Str}
impl User
    defn label [u]
        :name u
`,
				wantErr: "Undeclared function User.label",
			},
			{
				name: "msg instead of defn in inherent impl",
				code: `
struct User {:name Str}
impl User
    anno label [User] Str
    msg label [u]
        :name u
`,
				wantErr: "clauses must be (anno ...) and (defn name [args...] body...)",
			},
			{
				name: "msg instead of defn in protocol impl",
				code: `
protocol Show [a]
    anno show [a] Str
impl Show Int
    msg show [n]
        n.to_str
`,
				wantErr: "impl Show clauses must be (defn name [args...] body...)",
			},
			{
				name: "calling associated function on a value receiver rejected",
				code: `
struct User {:name Str}
impl User
    anno from_id [Int] User
    defn from_id [n]
        User {:name (n.to_str)}

def u (User {:name "alice"})
u.from_id 42
`,
				wantErr: "User.from_id is an associated function; call User.from_id instead of on a value",
			},
			{
				name: "calling built-in associated function on a value receiver rejected",
				code: `
"hi".from_codepoint 65
`,
				wantErr: "Str.from_codepoint is an associated function; call Str.from_codepoint instead of on a value",
			},
			{
				name: "duplicate type function on same type",
				code: `
struct User {:name Str}
impl User
    anno label [User] Str
    defn label [u]
        :name u
    anno label [User] Str
    defn label [u]
        "dup"
`,
				wantErr: "duplicate function 'label' in impl User",
			},
			{
				name: "inherent impl on primitive rejected",
				code: `
impl Int
    anno double [Int] Int
    defn double [n]
        n.+ n
`,
				wantErr: "inherent impl requires a nominal struct, type, or enum",
			},
			{
				name: "inherent impl on alias rejected",
				code: `
struct User {:name Str}
alias Account User
impl Account
    anno label [Account] Str
    defn label [u]
        :name u
`,
				wantErr: "cannot define inherent impl on alias 'Account'",
			},
			{
				name: "inherent defn return type mismatch",
				code: `
struct User {:name Str}
impl User
    anno label [User] Str
    defn label [u]
        42
`,
				wantErr: "return type mismatch",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				env := newTestTypeEnv()
				_, err := checkSelectorCode(t, env, nil, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
			})
		}
	})
}

func TestMemberCollisionsAndProtocolAmbiguity(t *testing.T) {
	t.Run("inherent and protocol messages may share names with struct fields", func(t *testing.T) {
		codeInherent := `
struct User {:name Str}
impl User
    anno name [User] Str
    defn name [u]
        "@".concat (:name u)
def u (User {:name "alice"})
":".join [(:name u) (u.name)]
`
		got, err := checkSelectorCode(t, newTestTypeEnv(), nil, codeInherent)
		require.NoError(t, err)
		assert.Equal(t, ast.AStrType, got)

		codeProto := `
struct User {:name Str}
protocol Named [a]
    anno name [a] Str
impl Named User
    defn name [u]
        "#".concat (:name u)
def u (User {:name "alice"})
":".join [(:name u) (u.name)]
`
		got, err = checkSelectorCode(t, newTestTypeEnv(), nil, codeProto)
		require.NoError(t, err)
		assert.Equal(t, ast.AStrType, got)
	})

	t.Run("type function and protocol function with same name collide in both orders", func(t *testing.T) {
		code1 := `
struct User {:name Str}
protocol Show [a]
    anno show [a] Str
impl User
    anno show [User] Str
    defn show [u]
        :name u
impl Show User
    defn show [u]
        :name u
`
		_, err := checkSelectorCode(t, newTestTypeEnv(), nil, code1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "collides with type function 'show'")

		code2 := `
struct User {:name Str}
protocol Show [a]
    anno show [a] Str
impl Show User
    defn show [u]
        :name u
impl User
    anno show [User] Str
    defn show [u]
        :name u
`
		_, err = checkSelectorCode(t, newTestTypeEnv(), nil, code2)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "collides with protocol function 'show'")
	})

	t.Run("same function name in two protocols works on distinct types and disambiguates on same type", func(t *testing.T) {
		codeOK := `
struct User {:name Str}
protocol Display [a]
    anno fmt [a] Str
protocol Debug [a]
    anno fmt [a] Str

impl Display Int
    defn fmt [n]
        n.to_str

impl Debug Str
    defn fmt [s]
        s

impl Display User
    defn fmt [u]
        :name u

impl Debug User
    defn fmt [u]
        "".join ["User(" (:name u) ")"]

def u (User {:name "alice"})
"|".join [(42.fmt) ("hi".fmt) (Display.fmt u) (Debug.fmt u)]
`
		got, err := checkSelectorCode(t, newTestTypeEnv(), nil, codeOK)
		require.NoError(t, err)
		assert.Equal(t, ast.AStrType, got)

		codeAmbig := `
struct User {:name Str}
protocol Display [a]
    anno fmt [a] Str
protocol Debug [a]
    anno fmt [a] Str

impl Display User
    defn fmt [u]
        :name u

impl Debug User
    defn fmt [u]
        "".join ["User(" (:name u) ")"]

def u (User {:name "alice"})
u.fmt
`
		_, err = checkSelectorCode(t, newTestTypeEnv(), nil, codeAmbig)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "ambiguous function 'fmt'")
	})
}

func TestStructAccessAndFirstClassSelectorsTypeChecking(t *testing.T) {
	t.Run("keyword field get and fluent set return struct type and reject invalid accesses", func(t *testing.T) {
		okCode := `
struct Profile {:city Str}
struct User {:name Str :age Int :profile Profile}
def u (User {:name "alice" :age 30 :profile (Profile {:city "Paris"})})
def u2 (:age (:name u "bob") 31)
:city (:city (:profile u2) "Tokyo")
`
		got, err := checkSelectorCode(t, newTestTypeEnv(), nil, okCode)
		require.NoError(t, err)
		assert.Equal(t, ast.AStrType, got)

		badCases := []struct {
			name    string
			code    string
			wantErr string
		}{
			{
				name: "field value type mismatch",
				code: `
struct User {:age Int}
def u (User {:age 1})
:age u "wrong"
`,
				wantErr: "field :age: expected Int, got Str",
			},
			{
				name: "unknown field",
				code: `
struct User {:age Int}
def u (User {:age 1})
:missing u 1
`,
				wantErr: "field :missing does not exist on User",
			},
			{
				name: "dynamic keyword variable rejected on concrete struct",
				code: `
struct User {:age Int}
def u (User {:age 1})
def k :age
k u
`,
				wantErr: "struct field access requires a keyword literal",
			},
			{
				name: "untyped Struct field access rejected",
				code: `
anno take_struct [Struct] Expr
defn take_struct [s]
    :id s
`,
				wantErr: "cannot access fields on untyped Struct",
			},
			{
				name: "dot field access rejected on struct",
				code: `
struct User {:age Int}
def u (User {:age 1})
u.age
`,
				wantErr: "type User has no function 'age'",
			},
			{
				name: "set special form removed",
				code: `
struct User {:age Int}
def u (User {:age 1})
set u :age 2
`,
				wantErr: "Undeclared function set",
			},
			{
				name: "receiver-first struct access rejected with hint",
				code: `
struct User {:age Int}
def u (User {:age 1})
u :age
`,
				wantErr: "u is not callable; use (:field s) for field access",
			},
		}
		for _, tc := range badCases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := checkSelectorCode(t, newTestTypeEnv(), nil, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
			})
		}
	})

	t.Run("bound and unbound first-class message types and callable struct fields", func(t *testing.T) {
		code := `
struct User {:name Str}
struct Button {:on_click (Fn [Str] Str)}

impl User
    anno label [User] Str
    defn label [u]
        :name u
    anno greet [User Str] Str
    defn greet [u prefix]
        prefix.concat (:name u)

protocol Show [a]
    anno show [a] Str

impl Show Int
    defn show [n]
        n.to_str

anno take_bound_0 [(Fn [] Str)] Str
defn take_bound_0 [f]
    f

anno take_bound_1 [(Fn [Str] Str)] Str
defn take_bound_1 [f]
    f "hi "

anno take_unbound [(Fn [User Str] Str) User] Str
defn take_unbound [f u]
    f u "yo "

anno take_int_show [(Fn [Int] Str)] Str
defn take_int_show [f]
    f 99

def u (User {:name "alice"})
def btn (Button {:on_click (fn [s] ("clicked:".concat s))})
def btn2 (:on_click btn (fn [s] ("updated:".concat s)))
def f0 u.label
def f1 u.greet
def u_greet User.greet
def i_show Int.show
"".join [(take_bound_0 f0) (take_bound_1 f1) (take_unbound u_greet u) (take_int_show i_show) ((:on_click btn2) "ok")]
`
		got, err := checkSelectorCode(t, newTestTypeEnv(), nil, code)
		require.NoError(t, err)
		assert.Equal(t, ast.AStrType, got)
	})
}

func TestModuleQualifiedSelectorsTypeChecking(t *testing.T) {
	// Build a mock module exporting User, generic Box, Printable, and add.
	userDef := &ast.NominalDef{
		Name:     &ast.Symbol{Value: "User"},
		IsStruct: true,
		Body: &ast.StructType{
			Entries: map[string]*ast.FieldType{
				":name": {Field: &ast.Keyword{Value: ":name", Token: &tokens.Token{Type: tokens.KEYWORD, Literal: ":name"}}, Type: ast.AStrType},
			},
		},
	}
	userDef.ZeroType = &ast.NominalType{Def: userDef}

	tVar := &ast.TypeVar{Name: "t"}
	boxDef := &ast.NominalDef{
		Name:       &ast.Symbol{Value: "Box"},
		IsStruct:   true,
		TypeParams: []string{"t"},
		Body: &ast.StructType{
			Entries: map[string]*ast.FieldType{
				":val": {Field: &ast.Keyword{Value: ":val", Token: &tokens.Token{Type: tokens.KEYWORD, Literal: ":val"}}, Type: tVar},
			},
		},
	}

	addFn := &ast.Fn{
		Name: "add",
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{ast.AIntType, ast.AIntType},
			ReturnType: ast.AIntType,
		},
	}

	mod := ast.NewModule("m")
	mod.Exports["User"] = userDef
	mod.Exports["Box"] = boxDef
	mod.Exports["add"] = addFn

	loader := func(name string) (*ast.Module, error) {
		return mod, nil
	}

	code := `
import m

anno get_name [m/User] Str
defn get_name [u]
    :name u

anno get_box [(m/Box Int)] Int
defn get_box [b]
    :val b

def u (m/User {:name "alice"})
def b (m/Box {:val (m/add 20 22)})
":".join [(get_name u) ((get_box b).to_str)]
`
	got, err := checkSelectorCode(t, newTestTypeEnv(), loader, code)
	require.NoError(t, err)
	assert.Equal(t, ast.AStrType, got)

	_, err = checkSelectorCode(t, newTestTypeEnv(), loader, "import m\nm/does_not_exist\n")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not export 'does_not_exist'")

	_, err = checkSelectorCode(t, newTestTypeEnv(), loader, "import m\nm.User\n")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot use '.' on module 'm'; use 'm/User' instead")
}
