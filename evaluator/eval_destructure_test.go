package evaluator

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func mustEvalDestructure(t *testing.T, code string, env *ast.Environment) ast.Node {
	t.Helper()
	p := parser.NewParser(code)
	p.Parse()
	require.Empty(t, p.Errors, "parse errors: %v", p.Errors)
	res, err := Eval(p.Program, env, nil)
	require.NoError(t, err)
	return res
}

func TestEvalLetDestructuring(t *testing.T) {
	t.Run("structs, nested structs, tuples, nominal wrappers, wildcards", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
struct Profile {:city Str}
struct User {:name Str :age Int :profile Profile}
type Flags (Vec Str)

let {:a x :b y} {:a 10 :b 20}
let {:name n :profile {:city c}} (User {:name "alice" :age 30 :profile (Profile {:city "Paris"})})
let (User {:age age}) (User {:name "bob" :age 5 :profile (Profile {:city "Rome"})})
let [k v] ["env" "prod"]
let (Flags items) (Flags ["v" "q"])
let _ (+ x y)
concat n ":" c ":" k "=" v ":" ((+ x y age (items.count)).to_str)
`
		got := mustEvalDestructure(t, code, env)
		assert.Equal(t, "alice:Paris:env=prod:37", got.String())
	})

	t.Run("top-level destructured let exports all bound names from module", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		mod := &ast.Module{Exports: make(map[string]ast.Node)}

		code := `
let {:x exported_x :y exported_y} {:x 7 :y 8}
let [exported_a _] [100 200]
+ exported_x exported_y exported_a
`
		p := parser.NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)
		got, err := Eval(p.Program, env, mod)
		require.NoError(t, err)
		assert.Equal(t, "115", got.String())
		assert.Equal(t, "7", mod.Exports["exported_x"].String())
		assert.Equal(t, "8", mod.Exports["exported_y"].String())
		assert.Equal(t, "100", mod.Exports["exported_a"].String())
		_, hasWildcard := mod.Exports["_"]
		assert.False(t, hasWildcard)
	})
}

func TestEvalLocal(t *testing.T) {
	t.Run("scoped sequential bindings, outer shadowing, and destructuring", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
struct Pair {:first Int :second Int}
let x 100
let res
    local [x 10
           y (+ x 5)
           {:first a :second b} (Pair {:first x :second y})]
        + a b
+ x res
`
		got := mustEvalDestructure(t, code, env)
		assert.Equal(t, "125", got.String())
	})

	t.Run("separate if branches can reuse the same local binding name without collision", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
anno pick [Bool Int] Int
defn pick [flag n]
    if flag
        local [tmp (+ n 10)]
            + tmp 1
        local [tmp (+ n 100)]
            + tmp 2

+ (pick true 5) (pick false 5)
`
		got := mustEvalDestructure(t, code, env)
		assert.Equal(t, "123", got.String())
	})

	t.Run("macro expansion runs inside local values and body while keeping patterns verbatim", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
import core [->]
type Wrap Int

local [(Wrap n) (Wrap (-> 5 (.+ 3)))
       doubled (-> n (.+ n))]
    -> doubled
        .+ 1
`
		got := mustEvalDestructure(t, code, env)
		assert.Equal(t, "17", got.String())
	})
}

func TestEvalDeepMatch(t *testing.T) {
	env := setupTestEnv(t)

	code := `
struct MyErr {:kind Keyword :msg Str}
struct Output {:code Int :stdout Str}
alias Res (Result Output MyErr)

anno describe_res [Res] Str
defn describe_res [r]
    match r
        (Error {:kind :not_found :msg m})
            concat "404:" m
        (Error {:msg m})
            concat "ERR:" m
        (Ok {:code 0 :stdout s})
            concat "OK:" s
        (Ok (Output {:code c :stdout s}))
            concat "FAIL:" (c.to_str) ":" s

concat
    , (describe_res (Error (MyErr {:kind :not_found :msg "cmd"})))
    , "|"
    , (describe_res (Error (MyErr {:kind :timeout :msg "slow"})))
    , "|"
    , (describe_res (Ok (Output {:code 0 :stdout "hi"})))
    , "|"
    , (describe_res (Ok (Output {:code 2 :stdout "oops"})))
`
	got := mustEvalDestructure(t, code, env)
	assert.Equal(t, "404:cmd|ERR:slow|OK:hi|FAIL:2:oops", got.String())
}

func TestEvalDeriveEq(t *testing.T) {
	t.Run("concrete struct, empty struct, concrete type, parameterized struct and type", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
import core [derive]

derive [Eq]
    struct Output {
        :code Int
        :stdout Str
    }

derive [Eq]
    struct EmptyStruct {}

derive [Eq]
    type Flags (Vec Str)

derive [Eq]
    struct Box [a] {:val a}

derive [Eq]
    type Tag [a] a

[
    (= (Output {:code 0 :stdout "ok"}) (Output {:code 0 :stdout "ok"}))
    (= (Output {:code 0 :stdout "ok"}) (Output {:code 1 :stdout "ok"}))
    (= (EmptyStruct {}) (EmptyStruct {}))
    (= (Flags ["a" "b"]) (Flags ["a" "b"]))
    (= (Flags ["a"]) (Flags ["b"]))
    (= (Box {:val 42}) (Box {:val 42}))
    (= (Box {:val 42}) (Box {:val 99}))
    (= (Tag "x") (Tag "x"))
    (= (Tag "x") (Tag "y"))
]
`
		got := mustEvalDestructure(t, code, env)
		assert.Equal(t, "[ true false true true false true false true false ]", got.String())
	})

	t.Run("derive [Eq] rejects struct with non-Eq field at Phase 2", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
import core [derive]

derive [Eq]
    struct Bad {:f (Fn [Int] Int)}
`
		p := parser.NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)
		_, err := Eval(p.Program, env, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "Eq")
	})
}

func TestUnwrapNominalStructAndParamDestructuringRuntime(t *testing.T) {
	t.Run("unwrap extracts underlying unnamed struct from concrete and generic nominal structs", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
struct User {:name Str :age Int}
struct Box [a] {:val a}

let u (User {:name "alice" :age 30})
let raw (unwrap u)
let raw_box (unwrap (Box {:val 42}))
let rebuilt (User raw)
let first_entry
    match ((raw.entries).first)
        (Some [k (Int v)])
            concat "(Some [ " (k.to_str) " " (v.to_str) " ])"
        _
            "none"
concat (raw :name) ":" ((raw :age).to_str) ":" ((raw_box :val).to_str) ":" ((= raw (unwrap rebuilt)).to_str) ":" first_entry
`
		got := mustEvalDestructure(t, code, env)
		assert.Equal(t, `alice:30:42:true:(Some [ :age 30 ])`, got.String())
	})

	t.Run("parameter destructuring runs in defn, inherent msg, protocol msg, and anonymous fn (including IIFE, HOF, struct/vec literals)", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
import core [->]

struct Profile {:city Str}
struct User {:name Str :profile Profile}
type Flags (Vec Str)
type Tag [a] a

protocol Labelable [a]
    anno label [a] Str

impl Labelable User
    msg label [{:name n :profile {:city c}}]
        concat n "@" c

impl Flags
    anno count_all [Flags] Int
    msg count_all [(Flags items)]
        items.count

anno summarize [User [Str Int] (Tag Str) Str ..Int] Str
defn summarize [(User {:name n}) [k v] (Tag t) _ ..rest]
    concat n "|" k "=" (v.to_str) "|" t "|" (rest.to_str)

anno map_list [(Fn [a] b) (List a)] (List b)
defn map_list [f xs]
    match (xs.first)
        None
            '()
        (Some head)
            (map_list f (xs.rest)).conj (f head)

struct Handler {:on_user (Fn [User] Str)}

let u (User {:name "ada" :profile (Profile {:city "London"})})
let h (Handler {:on_user (fn [{:name n :profile {:city c}}] (concat n " in " c))})
let fl (Flags ["v" "q"])
let from_defn (summarize u ["port" 8080] (Tag "prod") "skip" 1 2)
let from_proto (u.label)
let from_inherent (fl.count_all)
let from_hof (map_list (fn [(Tag s)] (concat "#" s)) (list (Tag "a") (Tag "b")))
let from_iife (-> u (fn [{:name n}] (concat "hi:" n)))
let from_handler ((h :on_user) u)
let from_var_iife ((fn [_ ..xs] (xs.to_str)) "ignored" 7 8)
concat from_defn " / " from_proto " / " (from_inherent.to_str) " / " (from_hof.to_str) " / " from_iife " / " from_handler " / " from_var_iife
`
		got := mustEvalDestructure(t, code, env)
		assert.Equal(t, "ada|port=8080|prod|( 1 2 ) / ada@London / 2 / ( #a #b ) / hi:ada / ada in London / ( 7 8 )", got.String())
	})
}
