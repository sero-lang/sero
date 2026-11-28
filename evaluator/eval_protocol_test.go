package evaluator

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/parser"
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
type User {:name Str :age Int}
type UserId Int

protocol Printable [a]
    anno show [a] Str
    anno describe [a Str] Str

impl Printable Int
    defn show [n]
        str n
    defn describe [n prefix]
        concat prefix ": Int(" (str n) ")"

impl Printable Str
    defn show [s]
        s
    defn describe [s prefix]
        concat prefix ": Str(" s ")"

impl Printable User
    defn show [u]
        u :name
    defn describe [u prefix]
        concat prefix ": User(" (u :name) ")"

impl Printable UserId
    defn show [id]
        concat "User#" (str id)
    defn describe [id prefix]
        concat prefix ": " (show id)

let u (User {:name "Alice" :age 30})
let id (UserId 42)
concat (describe 7 "n") " | " (describe "hi" "s") " | " (describe u "u") " | " (describe id "id")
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
        str n

type SecretId Int
`
		_, err := evalTestCode(t, env, nil, setup)
		require.NoError(t, err)

		// Without impl Printable SecretId, calling show (SecretId 42) must fail
		_, err = evalTestCode(t, env, nil, `show (SecretId 42)`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no implementation of protocol Printable for SecretId")

		// Explicitly opting in makes SecretId work without affecting Int
		optIn := `
impl Printable SecretId
    defn show [s]
        "***"

concat (show 42) " / " (show (SecretId 42))
`
		val, err := evalTestCode(t, env, nil, optIn)
		require.NoError(t, err)
		assert.Equal(t, "42 / ***", val.String())
	})

	t.Run("Option P1 strict nominal: untagged struct does not match nominal struct impl", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
type User {:name Str}

protocol Printable [a]
    anno show [a] Str

impl Printable User
    defn show [u]
        u :name

show {:name "Alice"}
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
        concat x y
    defn is_empty [x]
        = x ""

concat (str (combine 10 32)) ":" (combine "a" "b") ":" (str (is_empty 0)) ":" (str (is_empty "x"))
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "42:ab:true:false", val.String())

		// Mixed [Int Str] must fail
		_, err = evalTestCode(t, env, nil, `combine 1 "a"`)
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
        concat s (str n)

impl Merge Int Str Str
    defn merge [n s]
        concat (str n) s

concat (merge "v" 2) "," (merge 3 "x")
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
        str n
    defn describe [n prefix]
        concat prefix ":" (str n)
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
		_, err = evalTestCode(t, env, nil, `show "hello"`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no implementation of protocol Printable for Str")

		// Now valid impl Str succeeds cleanly (no stale duplicate)
		goodImpl := `
impl Printable Str
    defn show [s]
        s
    defn describe [s prefix]
        concat prefix ":" s

describe "ok" "status"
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
        str n
    defn describe [n prefix]
        concat prefix "=" (str n)

impl Printable Str
    defn show [s]
        s
    defn describe [s prefix]
        concat prefix "=" s

type SecretId Int

anno render_labeled [Printable Str] Str
defn render_labeled [x label]
    describe x label

anno inspect_val [Expr] Str
defn inspect_val [v]
    match v
        (Printable p)
            concat "printable:" (show p)
        (SecretId s)
            "secret-hidden"
        (Expr other)
            "other"

concat (render_labeled 99 "n") " | " (render_labeled "hi" "s") " | " (inspect_val 7) " | " (inspect_val (SecretId 7))
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "n=99 | s=hi | printable:7 | secret-hidden", val.String())

		// Passing SecretId to render_labeled [Printable Str] must fail statically (Option P1)
		_, err = evalTestCode(t, env, nil, `render_labeled (SecretId 1) "s"`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected Printable, got SecretId")
	})

	t.Run("protocol dispatch on Union, Result, and ExecResult preserving inner StdOut/ExecErr tags", func(t *testing.T) {
		env := setupTestEnv(t)
		typesMod, err := LoadModule("core/types")
		require.NoError(t, err)
		for _, name := range []string{"ExecConfig", "ExecResult", "StdOut", "StdErr", "ExitCode", "ExecErr"} {
			if exp, ok := typesMod.Exports[name]; ok {
				env.Set(name, exp)
			}
		}

		code := `
protocol Format [a]
    anno fmt_val [a] Str

impl Format StdOut
    defn fmt_val [out]
        concat "OK:" out

impl Format ExecErr
    defn fmt_val [err_vec]
        match err_vec
            [code msg]
                concat "ERR(" (str code) ")"

let r1 (exec "printf 'hello'" {})
let r2 (exec "exit 7" {})
concat (fmt_val r1) " | " (fmt_val r2)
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
        (defn show [x] (concat ~prefix (str x)))
        (defn describe [x label] (concat label "=" ~prefix (str x))))

defmacro show_pair [a b]
    ` + "`" + `(concat (show ~a) "+" (show ~b))

type UserId Int
type OrderId Int

derive_printable UserId "U#"
derive_printable OrderId "O#"

concat (show_pair (UserId 1) (OrderId 2)) " | " (describe (UserId 1) "id")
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
        str n

impl Printable Str
    defn show [s]
        s

anno apply_int_fmt [(Fn [Int] Str) Int] Str
defn apply_int_fmt [f x]
    f x

anno apply_any_fmt [(Fn [Printable] Str) Printable] Str
defn apply_any_fmt [f x]
    f x

let f show
concat (f 10) "," (f "ten") "," (apply_int_fmt show 20) "," (apply_any_fmt show "hi")
`
		val, err := evalTestCode(t, env, mod, code)
		require.NoError(t, err)
		assert.Equal(t, "10,ten,20,hi", val.String())

		_, hasProto := mod.Exports["Printable"]
		_, hasMethod := mod.Exports["show"]
		assert.True(t, hasProto, "protocol should be exported to module")
		assert.True(t, hasMethod, "protocol method should be exported to module")
	})
}
