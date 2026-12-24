package repl

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/evaluator"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestREPLVecMethodsAndCoreEmptyIsolation(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	// Built-in Vec inherent messages & core Empty.empty? across REPL lines
	assert.Equal(t, "[10 20 30] : [Int Int Int]", evalSession(session, `def v [10 20 30]`))
	assert.Equal(t, "3 : Int", evalSession(session, `v.count`))
	assert.Equal(t, "false : Bool", evalSession(session, `v.empty?`))
	assert.Equal(t, "true : Bool", evalSession(session, `[].empty?`))
	assert.Equal(t, "(Some 20) : (Option Int)", evalSession(session, `v.nth 1`))
	assert.Equal(t, "None : (Option Int)", evalSession(session, `v.nth 99`))
	assert.Equal(t, "None : (Option _)", evalSession(session, `[].nth 0`))

	assert.Equal(t, "[10 20 30 40] : (Vec Int)", evalSession(session, `def v2 (v.conj 40)`))
	assert.Equal(t, "[10 20 30] : [Int Int Int]", evalSession(session, `v`))
	assert.Contains(t, evalSession(session, `v2.conj "bad"`), "expected Int, got Str")
	assert.Equal(t, "[10 20 30 40 50] : (Vec Int)", evalSession(session, `v2.conj 50`))
	assert.Equal(t, "(Some [99 20 30 40]) : (Option (Vec Int))", evalSession(session, `v2.assoc 0 99`))

	// Partial and unbound first-class type functions persist static types across REPL lines
	assert.Equal(t, "<builtin Vec.conj> : (Fn [(Vec a) a] (Vec a))", evalSession(session, `Vec.conj`))
	assert.Equal(t, "<fn count> : (Fn [] Int)", evalSession(session, `def vcount v.count`))
	assert.Equal(t, "3 : Int", evalSession(session, `vcount`))
	assert.Equal(t, "<fn empty?> : (Fn [] Bool)", evalSession(session, `def eempty [].empty?`))
	assert.Equal(t, "true : Bool", evalSession(session, `eempty`))
	assert.Equal(t, "<fn conj> : (Fn [a] (Vec a))", evalSession(session, `def econj [].conj`))
	assert.Equal(t, "[42] : (Vec Int)", evalSession(session, `econj 42`))
	assert.Equal(t, `["hi"] : (Vec Str)`, evalSession(session, `econj "hi"`))

	// Threading with Vec type functions
	assert.Equal(t, "3 : Int", evalSession(session, `-> [1 2] (Vec.conj 3) (Vec.count)`))

	// Extending core's Empty protocol in REPL works with rollback and never mutates core module
	assert.Equal(t, "Bag", evalSession(session, `struct Bag {:count Int}`))
	assert.Contains(t, evalSession(session, "impl Empty Bag\n    defn empty? [b]\n        \"not-bool\""), "return type mismatch")
	assert.Equal(t, "Nil : Nil", evalSession(session, "impl Empty Bag\n    defn empty? [b]\n        (:count b).= 0"))
	assert.Equal(t, "true : Bool", evalSession(session, `(Bag {:count 0}).empty?`))
	assert.Equal(t, "false : Bool", evalSession(session, `Empty.empty? (Bag {:count 2})`))

	coreMod, err := evaluator.LoadModule("core")
	require.NoError(t, err)
	coreEmpty := coreMod.Exports["Empty"].(*ast.Protocol)
	assert.False(t, coreEmpty.ExactTypes["Nominal:Bag"], "REPL impl Empty Bag must not leak into core module's Empty protocol")
}
