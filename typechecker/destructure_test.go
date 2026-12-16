package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefDestructuring(t *testing.T) {
	t.Run("unnamed struct, nominal struct, nested struct, tuple, nominal wrapper, wildcard", func(t *testing.T) {
		code := `
struct Profile {:city Str}
struct User {:name Str :age Int :profile Profile}
type Flags (Vec Str)

def {:a x :b y} {:a 10 :b "hi"}
def {:name n :profile {:city c}} (User {:name "alice" :age 30 :profile (Profile {:city "Paris"})})
def (User {:age age}) (User {:name "bob" :age 40 :profile (Profile {:city "Rome"})})
def [k v] ["env" "prod"]
def (Flags items) (Flags ["v" "q"])
def _ (x.+ age)
":".join [n c y k v ((items.count).to_str)]
`
		typ, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))
	})

	t.Run("generic nominal struct and wrapper destructuring", func(t *testing.T) {
		code := `
struct Box [a] {:val a}
type Wrap [a] a

def {:val n} (Box {:val 42})
def (Wrap s) (Wrap "ok")
":".join [s ((n.+ 1).to_str)]
`
		typ, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))
	})

	t.Run("rejects dynamic Vec in def", func(t *testing.T) {
		code := `
anno f [(Vec Int)] Int
defn f [xs]
    def [a b] xs
    a.+ b
`
		_, err := checkCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot destructure dynamic (Vec Int) in def/let")
	})

	t.Run("rejects tuple length mismatch in def", func(t *testing.T) {
		code := `def [a b c] [1 2]`
		_, err := checkCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "vector pattern has 3 elements, but target tuple has 2")
	})

	t.Run("rejects unknown struct field in def", func(t *testing.T) {
		code := `
struct User {:name Str}
def {:missing m} (User {:name "a"})
`
		_, err := checkCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "struct User has no field :missing")
	})

	t.Run("rejects refutable union pattern in def", func(t *testing.T) {
		code := `
type Fail [e] e
anno f [(Union (Fail Str) Int)] Int
defn f [r]
    def (Fail msg) r
    1
`
		_, err := checkCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot destructure nominal pattern Fail against")
	})

	t.Run("rejects literal pattern in def", func(t *testing.T) {
		code := `def 1 1`
		_, err := checkCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot use refutable pattern 1 in def/let")
	})

	t.Run("rejects duplicate binding name in same pattern", func(t *testing.T) {
		code := `def [x x] [1 2]`
		_, err := checkCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "duplicate binding 'x' in pattern")
	})
}

func TestLetSpecialForm(t *testing.T) {
	t.Run("sequential bindings, destructuring, outer shadowing, and isolation", func(t *testing.T) {
		code := `
struct User {:name Str :age Int}
def x 100
def r
    let [x 10
         y (x.+ 5)
         {:name n :age a} (User {:name "ada" :age y})]
        a.+ x
x.+ r
`
		typ, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))
	})

	t.Run("let bindings do not leak outside let", func(t *testing.T) {
		code := `
let [secret 42]
    secret
secret
`
		_, err := checkCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "Undeclared symbol secret")
	})

	t.Run("rejects duplicate binding in same let frame", func(t *testing.T) {
		code := `
let [x 1
     x 2]
    x
`
		_, err := checkCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "redefinition of 'x'")
	})

	t.Run("rejects odd binding vector and missing body", func(t *testing.T) {
		_, err := checkCode(t, `let [x 1 y] x`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "even number of forms")

		_, err = checkCode(t, `let [x 1]`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "let requires a binding vector and at least one body expression")
	})

	t.Run("bidirectional expected type flows into let body", func(t *testing.T) {
		code := `
anno make_adder [Int] (Fn [Int] Int)
defn make_adder [base]
    let [offset (base.+ 1)]
        fn [x]
            x.+ offset
`
		typ, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "(Fn [Int] (Fn [Int] Int))", ast.TypeName(typ))
	})
}

func TestDeepMatchPatterns(t *testing.T) {
	t.Run("nested struct and nominal struct patterns with union narrowing", func(t *testing.T) {
		code := `
struct Case {:name Str :score Int}
struct Group {:title Str :items (List Case)}
alias Item (Union Case Group)

anno label [Item] Str
defn label [it]
    match it
        (Case {:name n :score s})
            "=".join [n (s.to_str)]
        {:title t}
            t
`
		typ, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "(Fn [(Union Case Group)] Str)", ast.TypeName(typ))
	})

	t.Run("refutable nested pattern does NOT prematurely subtract variant from residual union", func(t *testing.T) {
		code := `
struct MyErr {:kind Keyword :msg Str}
type Fail [e] e
alias Res [e t] (Union (Fail e) t)

anno handle [(Res MyErr Int)] Str
defn handle [r]
    match r
        (Fail {:kind :not_found :msg m})
            "missing:".concat m
        (Fail {:msg m})
            "other:".concat m
        n
            (n.+ 1).to_str
`
		typ, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "(Fn [(Union (Fail MyErr) Int)] Str)", ast.TypeName(typ))
	})

	t.Run("nested vector and literal patterns", func(t *testing.T) {
		code := `
anno describe_pair [[Int [Str Int]]] Str
defn describe_pair [p]
    match p
        [0 [label _]]
            "zero:".concat label
        [n [label k]]
            ":".join [label ((n.+ k).to_str)]
`
		typ, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "(Fn [[Int [Str Int]]] Str)", ast.TypeName(typ))
	})

	t.Run("rejects unknown field in struct match pattern", func(t *testing.T) {
		code := `
struct User {:name Str}
anno f [User] Str
defn f [u]
    match u
        {:bogus b}
            "x"
`
		_, err := checkCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "struct User has no field :bogus")
	})

	t.Run("rejects duplicate binding in match pattern", func(t *testing.T) {
		code := `
anno f [[Int Int]] Int
defn f [p]
    match p
        [x x]
            x
`
		_, err := checkCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "duplicate binding 'x' in pattern")
	})
}

func TestUnwrapNominalStructAndParamDestructuring(t *testing.T) {
	t.Run("unwrap extracts unnamed struct from concrete and generic nominal structs", func(t *testing.T) {
		code := `
struct User {:name Str :age Int}
struct Box [a] {:val a}

def u (User {:name "ada" :age 36})
def raw (unwrap u)
def raw_box (unwrap (Box {:val 42}))
def rebuilt (User raw)
((raw :age).+ (raw_box :val)).+ (rebuilt :age)
`
		typ, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))
	})

	t.Run("unwrap rejects non-nominal values including unnamed structs", func(t *testing.T) {
		_, err := checkCode(t, `unwrap {:a 1}`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unwrap expects a nominal struct or type")
	})

	t.Run("defn, inherent msg, protocol msg, and anonymous fn support deep irrefutable parameter destructuring", func(t *testing.T) {
		code := `
struct Profile {:city Str}
struct User {:name Str :profile Profile}
type Flags (Vec Str)
type Box [a] a

protocol Labelable [a]
    anno label [a] Str

impl Labelable User
    defn label [{:name n :profile {:city c}}]
        "@".join [n c]

impl Flags
    anno count_items [Flags] Int
    defn count_items [(Flags items)]
        items.count

anno combine [User [Str Int] (Box Int) Str ..Int] Str
defn combine [(User {:name n}) [k v] (Box b) _ .._]
    ":".join [n k ((v.+ b).to_str)]

anno apply_pair [(Fn [[Int Int]] Int) [Int Int]] Int
defn apply_pair [f p]
    f p

anno apply_flags [(Fn [Flags] Int) Flags] Int
defn apply_flags [f fl]
    f fl

anno make_fns [] (Vec (Fn [Int] Int))
defn make_fns []
    [(fn [x] (x.+ 1)) (fn [_] 0)]

def u (User {:name "alice" :profile (Profile {:city "Paris"})})
def r1 (combine u ["p" 10] (Box 5) "ignored" 1 2 3)
def r2 (u.label)
def r3 (apply_pair (fn [[a b]] (a.+ b)) [2 3])
def r4 (apply_flags (fn [(Flags xs)] (xs.count)) (Flags ["a" "b"]))
def r5 ((fn [{:name n} ..rest] (":".join [n (rest.to_str)])) u 9)
def fns (make_fns)
"|".join [r1 r2 (r3.to_str) (r4.to_str) r5 ((fns.count).to_str)]
`
		typ, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))
	})

	t.Run("rejects duplicate bindings across parameters, refutable params, inline annotations, and destructured spread", func(t *testing.T) {
		dupAcross := `
struct A {:x Int}
struct B {:x Int}
anno f [A B] Int
defn f [{:x v} {:x v}]
    v
`
		_, err := checkCode(t, dupAcross)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "duplicate binding 'v' in pattern")

		refutableParam := `
anno f [Int] Int
defn f [1]
    1
`
		_, err = checkCode(t, refutableParam)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot use refutable pattern 1")

		dynamicVecParam := `
anno f [(Vec Int)] Int
defn f [[a b]]
    a.+ b
`
		_, err = checkCode(t, dynamicVecParam)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot destructure dynamic (Vec Int)")

		spreadPattern := `
anno f [..Int] Int
defn f [..[a b]]
    a.+ b
`
		_, err = checkCode(t, spreadPattern)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected a symbol after '..'")

		inlineDefnAnnot := `
anno f [Int] Int
defn f [(Int x)]
    x
`
		_, err = checkCode(t, inlineDefnAnnot)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot destructure nominal pattern Int against Int")

		inlineMsgAnnot := `
struct S {:v Int}
impl S
    anno get [S Int] Int
    defn get [s (Int x)]
        (s :v).+ x
`
		_, err = checkCode(t, inlineMsgAnnot)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot destructure nominal pattern Int against Int")
	})
}
