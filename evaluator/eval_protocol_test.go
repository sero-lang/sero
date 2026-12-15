package evaluator

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func evalTestCode(t *testing.T, env *ast.Environment, module *ast.Module, code string) (ast.Node, error) {
	t.Helper()
	p := parser.NewParser(code)
	p.Parse()
	require.Empty(t, p.Errors, "parse errors: %v", p.Errors)
	return Eval(p.Program, env, module)
}

func TestProtocol(t *testing.T) {
	t.Run("multi-method Printable for Int, Str, User struct, and nominal UserId", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
struct User {:name Str :age Int}
type UserId Int

protocol Printable [a]
    anno show [a] Str
    anno describe [a Str] Str

impl Printable Int
    defn show [n]
        n.to_str
    defn describe [n prefix]
        "".join [prefix ": Int(" (n.to_str) ")"]

impl Printable Str
    defn show [s]
        s
    defn describe [s prefix]
        "".join [prefix ": Str(" s ")"]

impl Printable User
    defn show [u]
        u :name
    defn describe [u prefix]
        "".join [prefix ": User(" (u :name) ")"]

impl Printable UserId
    defn show [id]
        "User#".concat ((unwrap id).to_str)
    defn describe [id prefix]
        ": ".join [prefix (id.show)]

let u (User {:name "Alice" :age 30})
let id (UserId 42)
" | ".join [(7.describe "n") ("hi".describe "s") (u.describe "u") (id.describe "id")]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "n: Int(7) | s: Str(hi) | u: User(Alice) | id: User#42", val.String())
	})

	t.Run("Option P1 strict nominal: wrapper type does not inherit underlying impl", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		setup := `
protocol Printable [a]
    anno show [a] Str

impl Printable Int
    defn show [n]
        n.to_str

type SecretId Int
`
		_, err := evalTestCode(t, env, nil, setup)
		require.NoError(t, err)

		// Without impl Printable SecretId, calling Printable.show (SecretId 42) or (SecretId 42).show must fail
		_, err = evalTestCode(t, env, nil, `Printable.show (SecretId 42)`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no implementation of protocol Printable for SecretId")

		_, err = evalTestCode(t, env, nil, `(SecretId 42).show`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "SecretId does not implement function 'show' (protocol Printable)")

		// Explicitly opting in makes SecretId work without affecting Int
		optIn := `
impl Printable SecretId
    defn show [s]
        "***"

" / ".join [(42.show) ((SecretId 42).show)]
`
		val, err := evalTestCode(t, env, nil, optIn)
		require.NoError(t, err)
		assert.Equal(t, "42 / ***", val.String())
	})

	t.Run("Option P1 strict nominal: untagged struct does not match nominal struct impl", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
struct User {:name Str}

protocol Printable [a]
    anno show [a] Str

impl Printable User
    defn show [u]
        u :name

Printable.show {:name "Alice"}
`
		_, err := evalTestCode(t, env, nil, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no implementation of protocol Printable")
	})

	t.Run("symmetric binary protocol Combinable rejects mixed types", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
protocol Combinable [a]
    anno combine [a a] a
    anno is_empty [a] Bool

impl Combinable Int
    defn combine [x y]
        + x y
    defn is_empty [x]
        = x 0

impl Combinable Str
    defn combine [x y]
        x.concat y
    defn is_empty [x]
        = x ""

":".join [((10.combine 32).to_str) ("a".combine "b") ((0.is_empty).to_str) (("x".is_empty).to_str)]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "42:ab:true:false", val.String())

		// Mixed [Int Str] must fail
		_, err = evalTestCode(t, env, nil, `1.combine "a"`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no implementation of protocol Combinable")
	})

	t.Run("multi-parameter protocol Merge and duplicate dispatch rejection", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
protocol Merge [a b out]
    anno merge [a b] out

impl Merge Str Int Str
    defn merge [s n]
        s.concat (n.to_str)

impl Merge Int Str Str
    defn merge [n s]
        (n.to_str).concat s

",".join [("v".merge 2) (3.merge "x")]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "v2,3x", val.String())

		// Conflicting impl with same dispatch args [Str Int] and different return type must fail
		conflict := `
impl Merge Str Int Int
    defn merge [s n]
        n
`
		_, err = evalTestCode(t, env, nil, conflict)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "duplicate implementation")
	})

	t.Run("transactional rollback on failed impl leaves protocol untouched", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		setup := `
protocol Printable [a]
    anno show [a] Str
    anno describe [a Str] Str

impl Printable Int
    defn show [n]
        n.to_str
    defn describe [n prefix]
        ":".join [prefix (n.to_str)]
`
		_, err := evalTestCode(t, env, nil, setup)
		require.NoError(t, err)

		// Second method has wrong return type -> entire impl Str must roll back cleanly
		badImpl := `
impl Printable Str
    defn show [s]
        s
    defn describe [s prefix]
        42
`
		_, err = evalTestCode(t, env, nil, badImpl)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "return type mismatch")

		// Str must NOT be partially registered for show
		_, err = evalTestCode(t, env, nil, `Printable.show "hello"`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no implementation of protocol Printable for Str")

		// Now valid impl Str succeeds cleanly (no stale duplicate)
		goodImpl := `
impl Printable Str
    defn show [s]
        s
    defn describe [s prefix]
        ":".join [prefix s]

"ok".describe "status"
`
		val, err := evalTestCode(t, env, nil, goodImpl)
		require.NoError(t, err)
		assert.Equal(t, "status:ok", val.String())
	})

	t.Run("1-param protocol as TypeAsserter in anno and match", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
protocol Printable [a]
    anno show [a] Str
    anno describe [a Str] Str

impl Printable Int
    defn show [n]
        n.to_str
    defn describe [n prefix]
        "=".join [prefix (n.to_str)]

impl Printable Str
    defn show [s]
        s
    defn describe [s prefix]
        "=".join [prefix s]

type SecretId Int

anno render_labeled [Printable Str] Str
defn render_labeled [x label]
    x.describe label

anno inspect_val [(Union Int Str SecretId)] Str
defn inspect_val [v]
    match v
        (Printable p)
            "printable:".concat (p.show)
        (SecretId s)
            "secret-hidden"
        _
            "other"

" | ".join [(render_labeled 99 "n") (render_labeled "hi" "s") (inspect_val 7) (inspect_val (SecretId 7))]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "n=99 | s=hi | printable:7 | secret-hidden", val.String())

		// Passing SecretId to render_labeled [Printable Str] must fail statically (Option P1)
		_, err = evalTestCode(t, env, nil, `render_labeled (SecretId 1) "s"`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected Printable, got SecretId")
	})

	t.Run("protocol dispatch on Union preserving inner nominal tags", func(t *testing.T) {
		env := setupTestEnv(t)

		code := `
type Good Str
type Bad [Int Str]

protocol Format [a]
    anno fmt_val [a] Str

impl Format Good
    defn fmt_val [out]
        "OK:".concat (unwrap out)

impl Format Bad
    defn fmt_val [err_vec]
        match (unwrap err_vec)
            [code msg]
                "".join ["ERR(" (code.to_str) ")"]

anno make_res [Bool] (Union Bad Good)
defn make_res [ok]
    if ok (Good "hello") (Bad [7 "boom"])

let r1 (make_res true)
let r2 (make_res false)
" | ".join [(r1.fmt_val) (r2.fmt_val)]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "OK:hello | ERR(7)", val.String())
	})

	t.Run("macro synergy: macro generating impl and macro calling protocol method", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
protocol Printable [a]
    anno show [a] Str
    anno describe [a Str] Str

defmacro derive_printable [type_name prefix]
    ` + "`" + `(impl Printable ~type_name
        (defn show [x] ("".join [~prefix ((unwrap x).to_str)]))
        (defn describe [x label] ("".join [label "=" ~prefix ((unwrap x).to_str)])))

defmacro show_pair [a b]
    ` + "`" + `("+".join [((. ~a show)) ((. ~b show))])

type UserId Int
type OrderId Int

derive_printable UserId "U#"
derive_printable OrderId "O#"

" | ".join [(show_pair (UserId 1) (OrderId 2)) ((UserId 1).describe "id")]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "U#1+O#2 | id=U#1", val.String())

		// Macro generating a type-invalid impl must be caught statically in Phase 2
		badMacro := `
defmacro bad_derive [type_name]
    ` + "`" + `(impl Printable ~type_name
        (defn show [x] 123)
        (defn describe [x label] label))

type BadId Int
bad_derive BadId
`
		_, err = evalTestCode(t, env, nil, badMacro)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "return type mismatch")
	})

	t.Run("first-class protocol methods and module export", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		mod := ast.NewModule("test_proto")

		code := `
protocol Printable [a]
    anno show [a] Str

impl Printable Int
    defn show [n]
        n.to_str

impl Printable Str
    defn show [s]
        s

anno apply_int_fmt [(Fn [Int] Str) Int] Str
defn apply_int_fmt [f x]
    f x

anno apply_any_fmt [(Fn [Printable] Str) Printable] Str
defn apply_any_fmt [f x]
    f x

let f Printable.show
",".join [(f 10) (f "ten") (apply_int_fmt Int.show 20) (apply_int_fmt Printable.show 21) (apply_any_fmt Printable.show "hi")]
`
		val, err := evalTestCode(t, env, mod, code)
		require.NoError(t, err)
		assert.Equal(t, "10,ten,20,21,hi", val.String())

		_, hasProto := mod.Exports["Printable"]
		_, hasMethod := mod.Exports["show"]
		assert.True(t, hasProto, "protocol should be exported to module")
		assert.False(t, hasMethod, "protocol method must not pollute module flat exports")
		assert.NotEmpty(t, mod.Protocols, "module should track registered protocols")
	})

	t.Run("default protocol methods inherited, overridden, macro-expanded, and generic", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
import core [derive format or]

protocol Greet [a]
    where (Eq a)
    anno name [a] Str
    anno greet [a] Str
    defn greet [x]
        format "hello, {}!" (x.name)
    anno same_greeting? [a a] Bool
    defn same_greeting? [x y]
        or (= x y) (= (x.greet) (y.greet))

derive [Eq]
    struct Person {:name Str}

derive [Eq]
    struct Bot {:id Int}

impl Greet Person
    defn name [p]
        p :name

impl Greet Bot
    defn name [b]
        format "bot-{}" (b :id)
    defn greet [b]
        format "BEEP {}" (b.name)

anno run_greet [a] Str (where (Greet a))
defn run_greet [x]
    x.greet

let p1 (Person {:name "alice"})
let p2 (Person {:name "alice"})
let b1 (Bot {:id 7})
"|".join [(p1.greet) (run_greet p1) (b1.greet) (run_greet b1) ((p1.same_greeting? p2).to_str)]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "hello, alice!|hello, alice!|BEEP bot-7|BEEP bot-7|true", val.String())
	})
}
