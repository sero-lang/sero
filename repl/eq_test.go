package repl

import (
	"testing"

	"github.com/sero-lang/sero/evaluator"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestREPLBuiltinEqAndRedefinition(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	// Built-in .= and top-level = across primitives, containers, structs, and prelude Error/Result.
	assert.Equal(t, "true : Bool", evalSession(session, `1.= 1`))
	assert.Equal(t, "false : Bool", evalSession(session, `= 1 2`))
	assert.Equal(t, "true : Bool", evalSession(session, `= 1 1 1`))
	assert.Equal(t, "false : Bool", evalSession(session, `= 1 1 2`))
	assert.Equal(t, "true : Bool", evalSession(session, `"hi".= "hi"`))
	assert.Equal(t, "true : Bool", evalSession(session, `(list 1 2).= (list 1 2)`))
	assert.Equal(t, "false : Bool", evalSession(session, `= [1 2] [1 2 3]`))
	assert.Equal(t, "true : Bool", evalSession(session, `{:a 1 :b "x"}.= {:b "x" :a 1}`))
	assert.Equal(t, "true : Bool", evalSession(session, `'().= '()`))
	assert.Equal(t, "true : Bool", evalSession(session, `= (Error 42) (Error 42)`))
	assert.Equal(t, "(Ok 42) : (Result Int _)", evalSession(session, `Ok 42`))
	assert.Contains(t, evalSession(session, `MissingCtor 42`), "Undeclared function MissingCtor")

	// First-class =, Int.=, and partial functions persist exact static types across lines.
	assert.Equal(t, "<builtin => : (Fn [a a ..a] Bool where (Eq a))", evalSession(session, `=`))
	assert.Equal(t, "<protocol-fn Eq.=> : (Fn [Int Int] Bool)", evalSession(session, `Int.=`))
	assert.Equal(t, "<fn => : (Fn [{:x Int}] Bool)", evalSession(session, `let eq_pt {:x 1}.=`))
	assert.Equal(t, "true : Bool", evalSession(session, `eq_pt {:x 1}`))
	assert.Contains(t, evalSession(session, `eq_pt {:y 1}`), "expected {:x Int}, got {:y Int}")

	assert.Equal(t, "<fn => : (Fn [(List Int)] Bool)", evalSession(session, `let eq_nums (list 1 2).=`))
	assert.Equal(t, "true : Bool", evalSession(session, `eq_nums (list 1 2)`))
	assert.Contains(t, evalSession(session, `eq_nums (list "a")`), "expected (List Int), got (List Str)")

	// Static mismatches and insufficient arity fail cleanly.
	assert.Contains(t, evalSession(session, `= 1 "a"`), "expected Int, got Str")
	assert.Contains(t, evalSession(session, `= 1 1 "a"`), "expected Int, got Str")
	assert.Contains(t, evalSession(session, `= 1`), "expected at least 2 arguments, got 1")
	assert.Contains(t, evalSession(session, `Int.= "a" "b"`), "expected Int, got Str")

	// User nominal impl Eq + same-block usage + live redefinition + atomic rollback.
	assert.Equal(t, "User", evalSession(session, `struct User {:id Int :name Str}`))
	assert.Equal(t, "true : Bool", evalSession(session,
		"impl Eq User\n    defn = [a b]\n        (a :id).= (b :id)\n= (User {:id 1 :name \"a\"}) (User {:id 1 :name \"b\"})"))
	assert.Equal(t, "true : Bool", evalSession(session, `= (User {:id 1 :name "a"}) (User {:id 1 :name "b"}) (User {:id 1 :name "c"})`))
	assert.Equal(t, "false : Bool", evalSession(session, `= (User {:id 1 :name "a"}) (User {:id 1 :name "b"}) (User {:id 2 :name "a"})`))
	assert.Equal(t, "true : Bool", evalSession(session, `(list (User {:id 1 :name "a"})).= (list (User {:id 1 :name "b"}))`))

	// Broken edit to impl Eq User rolls back without corrupting existing impl.
	assert.Contains(t, evalSession(session, "impl Eq User\n    defn = [a b]\n        \"not-a-bool\""), "return type mismatch")
	assert.Equal(t, "true : Bool", evalSession(session, `= (User {:id 1 :name "a"}) (User {:id 1 :name "b"})`))

	// Live edit switching User equality from :id to :name takes effect immediately.
	assert.Equal(t, "Nil : Nil", evalSession(session, "impl Eq User\n    defn = [a b]\n        (a :name).= (b :name)"))
	assert.Equal(t, "false : Bool", evalSession(session, `= (User {:id 1 :name "a"}) (User {:id 1 :name "b"})`))
	assert.Equal(t, "true : Bool", evalSession(session, `= (User {:id 1 :name "a"}) (User {:id 2 :name "a"})`))
	assert.Equal(t, "true : Bool", evalSession(session, `(list (User {:id 1 :name "a"})).= (list (User {:id 2 :name "a"}))`))

	// Verify core module was never mutated by REPL User impls.
	coreMod, err := evaluator.LoadModule("core")
	require.NoError(t, err)
	for _, p := range coreMod.Protocols {
		if p.IsBuiltinEq {
			_, leaked := p.ExactTypes["Nominal:User"]
			assert.False(t, leaked, "REPL impl Eq User must not leak into core module's Eq protocol")
		}
	}
}
