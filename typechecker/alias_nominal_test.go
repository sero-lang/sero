package typechecker

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStructTypeAliasAndNominalSemantics(t *testing.T) {
	t.Run("generic struct construction, inference, explicit type args, and field access", func(t *testing.T) {
		code := `
struct Box [t] {
    :value t
}

anno unbox [(Box a)] a
defn unbox [b]
    b :value

let b1 (Box {:value 42})
let b2 ((Box Int) {})
+ (unbox b1) (unbox b2)
`
		typ, err := checkGenericsCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))
	})

	t.Run("generic struct rejects omitting field whose zero value depends on type param without explicit type args", func(t *testing.T) {
		code := `
struct Pair [a] {
    :first a
    :second a
}
let p (Pair {:first 10})
p :second
`
		_, err := checkGenericsCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "omitted field :second depends on a generic type parameter")

		explicit := `
struct Pair [a] {
    :first a
    :second a
}
let p ((Pair Int) {:first 10})
+ (p :first) (p :second)
`
		typ, err := checkGenericsCode(t, explicit)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))
	})

	t.Run("recursive generic struct Node and unguarded cycle rejection", func(t *testing.T) {
		good := `
struct Node [a] {
    :val a
    :next (Maybe (Node a))
}

let n1 (Node {:val 1})
let n2 (Node {:val 2 :next n1})
n2 :val
`
		typ, err := checkGenericsCode(t, good)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))

		bad := `
struct Bad {
    :self Bad
}
`
		_, err = checkGenericsCode(t, bad)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid recursive struct 'Bad'")
	})

	t.Run("type rejects raw struct literal with helpful hint and rejects unguarded cycles", func(t *testing.T) {
		_, err := checkGenericsCode(t, `type User {:name Str}`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "use 'struct User {...}'")

		_, err = checkGenericsCode(t, `type Bad Bad`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid recursive type 'Bad'")

		_, err = checkGenericsCode(t, `type Bad [a] (Bad a)`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid recursive type 'Bad'")
	})

	t.Run("strict nominal isolation: MyInt does not coerce to Int and unwrap extracts inner type", func(t *testing.T) {
		bad := `
type MyInt Int
+ (MyInt 1) 1
`
		_, err := checkGenericsCode(t, bad)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected Int, got MyInt")

		good := `
type MyInt Int
anno inc_my [MyInt] MyInt
defn inc_my [m]
    MyInt (+ (unwrap m) 1)
inc_my (MyInt 5)
`
		typ, err := checkGenericsCode(t, good)
		require.NoError(t, err)
		assert.Equal(t, "MyInt", ast.TypeName(typ))

		unwrapStruct := `
struct User {:name Str}
unwrap (User {:name "a"})
`
		_, err = checkGenericsCode(t, unwrapStruct)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unwrap cannot be used on struct type User")
	})

	t.Run("unnamed structural struct requires exact fields and rejects protocol impl", func(t *testing.T) {
		code := `
alias Opts {:dir Str :verbose Bool}

anno run [Opts] Bool
defn run [o]
    o :verbose

run {:dir "/tmp" :verbose true}
`
		typ, err := checkGenericsCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Bool", ast.TypeName(typ))

		missingField := `
alias Opts {:dir Str :verbose Bool}
anno run [Opts] Bool
defn run [o]
    o :verbose
run {:dir "/tmp"}
`
		_, err = checkGenericsCode(t, missingField)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected {:dir Str :verbose Bool}, got {:dir Str}")

		implUnnamed := `
protocol Printable [a]
    anno show [a] Str

impl Printable {:name Str}
    defn show [u]
        u :name
`
		_, err = checkGenericsCode(t, implUnnamed)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot implement protocol Printable on unnamed struct")
	})

	t.Run("recursive and parameterized alias, plus cycle and non-regular rejection", func(t *testing.T) {
		good := `
alias Tree [a]
    Union a (List (Tree a))

anno accept_int_tree [(Tree Int)] Int
defn accept_int_tree [t]
    match t
        (Int n)
            n
        _
            0

accept_int_tree (list 1 (list 2 3))
`
		typ, err := checkGenericsCode(t, good)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))

		wrongElem := `
alias Tree [a]
    Union a (List (Tree a))

anno accept_int_tree [(Tree Int)] Int
defn accept_int_tree [t]
    0

accept_int_tree (list "not-int")
`
		_, err = checkGenericsCode(t, wrongElem)
		require.Error(t, err)

		for _, bad := range []string{
			`alias Bad Bad`,
			`alias Bad [a] (Bad a)`,
			`alias Bad (Union Int Bad)`,
			`alias Bad [a] (Union a (List (Bad (List a))))`,
		} {
			_, err := checkGenericsCode(t, bad)
			require.Error(t, err, "expected error for %s", bad)
		}
	})

	t.Run("2-arg anno works with generic alias and where constraints", func(t *testing.T) {
		code := `
protocol Printable [a]
    anno show [a] Str

impl Printable Int
    defn show [n]
        str n

alias Formatter [a] (Fn [a] Str)

anno fmt_item (Formatter a)
    where (Printable a)
defn fmt_item [x]
    show x

fmt_item 42
`
		typ, err := checkGenericsCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))
	})

	t.Run("Any vs Expr separation", func(t *testing.T) {
		goodEval := `eval '(+ 1 2)`
		typ, err := checkGenericsCode(t, goodEval)
		require.NoError(t, err)
		assert.Equal(t, "Any", ast.TypeName(typ))

		badEval := `
type MyInt Int
eval (MyInt 1)
`
		_, err = checkGenericsCode(t, badEval)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "eval: expected Expr, got MyInt")

		exprRejectsNominal := `
type MyInt Int
anno take_expr [Expr] Int
defn take_expr [e]
    1
take_expr (MyInt 1)
`
		_, err = checkGenericsCode(t, exprRejectsNominal)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected Expr, got MyInt")

		anyAcceptsAll := `
type MyInt Int
struct User {:name Str}
anno take_any [Any] Int
defn take_any [x]
    1
+ (take_any (MyInt 1)) (take_any (User {:name "a"})) (take_any take_any)
`
		typ, err = checkGenericsCode(t, anyAcceptsAll)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))
	})

	t.Run("generic Result unification and match destructuring vs struct binding", func(t *testing.T) {
		code := `
struct User {:name Str}

anno map_ok [(Fn [a] b) (Result e a)] (Result e b)
defn map_ok [f res]
    match res
        (Ok val)
            Ok (f val)
        (Err err)
            Err err

anno get_name [User] Str
defn get_name [u]
    u :name

anno make_user [Bool] (Result Str User)
defn make_user [ok]
    if ok (Ok (User {:name "alice"})) (Err "missing")

let r (map_ok get_name (make_user true))
match r
    (Ok name)
        name
    (Err msg)
        msg
`
		typ, err := checkGenericsCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))
	})
}
