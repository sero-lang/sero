package repl

import (
	"testing"

	"github.com/sero-lang/sero/evaluator"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestREPLBuiltinToStrAndFormat(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	// Built-in .to_str and auto-imported format across primitives, containers, structs, Option/Result.
	assert.Equal(t, `"42" : Str`, evalSession(session, `42.to_str`))
	assert.Equal(t, `"hello" : Str`, evalSession(session, `"hello".to_str`))
	assert.Equal(t, `"( 1 2 )" : Str`, evalSession(session, `(list 1 2).to_str`))
	assert.Equal(t, `"[ 1 2 ]" : Str`, evalSession(session, `[1 2].to_str`))
	assert.Equal(t, `"{:a 1 :b x}" : Str`, evalSession(session, `{:b "x" :a 1}.to_str`))
	assert.Equal(t, `"(Some 7)" : Str`, evalSession(session, `(Some 7).to_str`))
	assert.Equal(t, `"None" : Str`, evalSession(session, `None.to_str`))
	assert.Equal(t, `"user alice (30)" : Str`, evalSession(session, `format "user {} ({})" "alice" 30`))
	assert.Equal(t, `"{42}" : Str`, evalSession(session, `format "{{{}}}" 42`))

	// Format errors fail cleanly without corrupting session state.
	assert.Contains(t, evalSession(session, `format "{} {}" 1`), "format: not enough arguments")
	assert.Contains(t, evalSession(session, `format "{}" 1 2`), "format: too many arguments")

	// derive [ToStr] + live redefinition + atomic rollback on user struct.
	assert.Equal(t, "Nil : Nil", evalSession(session, "derive [ToStr]\n    struct Item {:id Int :name Str}"))
	assert.Equal(t, `"(Item {:id 1 :name pen})" : Str`, evalSession(session, `(Item {:id 1 :name "pen"}).to_str`))
	assert.Equal(t, `"got (Item {:id 1 :name pen})" : Str`, evalSession(session, `format "got {}" (Item {:id 1 :name "pen"})`))

	// Broken redefinition rolls back cleanly.
	assert.Contains(t, evalSession(session, "impl ToStr Item\n    defn to_str [i]\n        :id i"), "return type mismatch")
	assert.Equal(t, `"(Item {:id 1 :name pen})" : Str`, evalSession(session, `(Item {:id 1 :name "pen"}).to_str`))

	// Valid live redefinition takes effect immediately (including inside containers & format).
	assert.Equal(t, "Nil : Nil", evalSession(session, "impl ToStr Item\n    defn to_str [i]\n        format \"#{}:{}\" (:id i) (:name i)"))
	assert.Equal(t, `"#1:pen" : Str`, evalSession(session, `(Item {:id 1 :name "pen"}).to_str`))
	assert.Equal(t, `"[ #1:pen ]" : Str`, evalSession(session, `[(Item {:id 1 :name "pen"})].to_str`))

	// Verify core module's ToStr protocol was never mutated by REPL User/Item impls.
	coreMod, err := evaluator.LoadModule("core")
	require.NoError(t, err)
	for _, p := range coreMod.Protocols {
		if p.IsBuiltinToStr {
			_, leaked := p.ExactTypes["Nominal:Item"]
			assert.False(t, leaked, "REPL impl ToStr Item must not leak into core module's ToStr protocol")
		}
	}
}
