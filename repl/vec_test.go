package repl

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/evaluator"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestREPLVecMethodsAndCoreEmptyIsolation(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	// Built-in Vec inherent messages & core Empty.empty? across REPL lines
	assert.Equal(t, "[10 20 30] : [Int Int Int]", evalSession(session, `let v [10 20 30]`))
	assert.Equal(t, "3 : Int", evalSession(session, `v.len`))
	assert.Equal(t, "false : Bool", evalSession(session, `v.empty?`))
	assert.Equal(t, "true : Bool", evalSession(session, `[].empty?`))
	assert.Equal(t, "(Some 20) : (Option Int)", evalSession(session, `v.get 1`))
	assert.Equal(t, "None : (Option Int)", evalSession(session, `v.get 99`))
	assert.Equal(t, "None : (Option _)", evalSession(session, `[].get 0`))

	assert.Equal(t, "[10 20 30 40] : (Vec Int)", evalSession(session, `let v2 (v.push 40)`))
	assert.Equal(t, "[10 20 30] : [Int Int Int]", evalSession(session, `v`))
	assert.Contains(t, evalSession(session, `v2.push "bad"`), "expected Int, got Str")
	assert.Equal(t, "[10 20 30 40 50] : (Vec Int)", evalSession(session, `v2.push 50`))
	assert.Equal(t, "(Some [99 20 30 40]) : (Option (Vec Int))", evalSession(session, `v2.set 0 99`))

	// Bound and unbound first-class messages persist static types across REPL lines
	assert.Equal(t, "<builtin Vec.push> : (Fn [(Vec a) a] (Vec a))", evalSession(session, `Vec.push`))
	assert.Equal(t, "<msg len> : (Fn [] Int)", evalSession(session, `let vlen v.len`))
	assert.Equal(t, "3 : Int", evalSession(session, `vlen`))
	assert.Equal(t, "<msg empty?> : (Fn [] Bool)", evalSession(session, `let eempty [].empty?`))
	assert.Equal(t, "true : Bool", evalSession(session, `eempty`))
	assert.Equal(t, "<msg push> : (Fn [a] (Vec a))", evalSession(session, `let epush [].push`))
	assert.Equal(t, "[42] : (Vec Int)", evalSession(session, `epush 42`))
	assert.Equal(t, `["hi"] : (Vec Str)`, evalSession(session, `epush "hi"`))

	// Threading with Vec messages
	assert.Equal(t, "3 : Int", evalSession(session, `-> [1 2] (Vec.push 3) Vec.len`))

	// Extending core's Empty protocol in REPL works with rollback and never mutates core module
	assert.Equal(t, "Bag", evalSession(session, `struct Bag {:count Int}`))
	assert.Contains(t, evalSession(session, "impl Empty Bag\n    msg empty? [b]\n        \"not-bool\""), "return type mismatch")
	assert.Equal(t, "unit : Unit", evalSession(session, "impl Empty Bag\n    msg empty? [b]\n        = (b :count) 0"))
	assert.Equal(t, "true : Bool", evalSession(session, `(Bag {:count 0}).empty?`))
	assert.Equal(t, "false : Bool", evalSession(session, `Empty.empty? (Bag {:count 2})`))

	coreMod, err := evaluator.LoadModule("core")
	require.NoError(t, err)
	coreEmpty := coreMod.Exports["Empty"].(*ast.Protocol)
	assert.False(t, coreEmpty.ExactTypes["Nominal:Bag"], "REPL impl Empty Bag must not leak into core module's Empty protocol")
}
