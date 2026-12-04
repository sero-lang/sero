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
concat n ":" c ":" k "=" v ":" (str (+ x y age (items.len)))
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
alias Res (Union (Err MyErr) Output)

anno describe_res [Res] Str
defn describe_res [r]
    match r
        (Err {:kind :not_found :msg m})
            concat "404:" m
        (Err {:msg m})
            concat "ERR:" m
        {:code 0 :stdout s}
            concat "OK:" s
        (Output {:code c :stdout s})
            concat "FAIL:" (str c) ":" s

concat
    , (describe_res (Err (MyErr {:kind :not_found :msg "cmd"})))
    , "|"
    , (describe_res (Err (MyErr {:kind :timeout :msg "slow"})))
    , "|"
    , (describe_res (Output {:code 0 :stdout "hi"}))
    , "|"
    , (describe_res (Output {:code 2 :stdout "oops"}))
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
    struct Unit {}

derive [Eq]
    type Flags (Vec Str)

derive [Eq]
    struct Box [a] {:val a}

derive [Eq]
    type Tag [a] a

[
    (= (Output {:code 0 :stdout "ok"}) (Output {:code 0 :stdout "ok"}))
    (= (Output {:code 0 :stdout "ok"}) (Output {:code 1 :stdout "ok"}))
    (= (Unit {}) (Unit {}))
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
