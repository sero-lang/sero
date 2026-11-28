package repl

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func evalSession(session *Session, code string) string {
	var out bytes.Buffer
	session.EvalInput(code, &out)
	return strings.TrimSpace(out.String())
}

func TestREPLRedefineLetTypeAndFlatEnv(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	// Redefine let including self-reference and changing types.
	assert.Equal(t, "10 : Int", evalSession(session, `let x 10`))
	assert.Equal(t, "15 : Int", evalSession(session, `let x (+ x 5)`))
	assert.Equal(t, `"now-str" : Str`, evalSession(session, `let x "now-str"`))

	// Redefine concrete, struct, and parameterized types.
	assert.Equal(t, "UserId", evalSession(session, `type UserId Int`))
	assert.Equal(t, "123 : UserId", evalSession(session, `UserId 123`))
	assert.Equal(t, "UserId", evalSession(session, `type UserId Str`))
	assert.Equal(t, `"abc" : UserId`, evalSession(session, `UserId "abc"`))

	// Existing functions referencing a redefined top-level binding see the updated value.
	assert.Equal(t, "(Fn [] Str)", evalSession(session, `anno read_x [] Str`))
	assert.Equal(t, "<fn read_x> : (Fn [] Str)", evalSession(session, "defn read_x []\n    x"))
	assert.Equal(t, `"now-str" : Str`, evalSession(session, `read_x`))
	assert.Equal(t, `"updated" : Str`, evalSession(session, `let x "updated"`))
	assert.Equal(t, `"updated" : Str`, evalSession(session, `read_x`))

	// Session env remains a single flat frame (no growing frame chain).
	assert.Equal(t, 1, len(session.Env.Frames()))
}

func TestREPLRedefineAnnoDefnAndStrictBodies(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	// Overwrite pending anno before defn.
	assert.Equal(t, "(Fn [Int] Str)", evalSession(session, `anno add [Int] Str`))
	assert.Equal(t, "(Fn [Int Int] Int)", evalSession(session, `anno add [Int Int] Int`))

	// Define add with a bug, verify behavior, then fail an edit and verify rollback.
	assert.Equal(t, "<fn add> : (Fn [Int Int] Int)", evalSession(session, "defn add [x y]\n    + x 1"))
	assert.Equal(t, "3 : Int", evalSession(session, `add 2 3`))

	errOut := evalSession(session, "defn add [x y]\n    \"bad\"")
	assert.Contains(t, errOut, "TypeError")
	assert.Equal(t, "3 : Int", evalSession(session, `add 2 3`))

	// Re-running defn without repeating anno reuses existing function signature.
	assert.Equal(t, "<fn add> : (Fn [Int Int] Int)", evalSession(session, "defn add [x y]\n    + x y"))
	assert.Equal(t, "5 : Int", evalSession(session, `add 2 3`))

	// Changing signature with new anno + defn in one block (even with a stale pending anno first).
	assert.Equal(t, "(Fn [Bool] Bool)", evalSession(session, `anno add [Bool] Bool`))
	assert.Equal(t, "<fn add> : (Fn [Str Str] Str)", evalSession(session, "anno add [Str Str] Str\ndefn add [a b]\n    concat a b"))
	assert.Equal(t, `"hi lm" : Str`, evalSession(session, `add "hi " "lm"`))
	assert.Empty(t, session.Env.LocalAnnos())

	// Strictness is still enforced inside function bodies.
	badBody := "anno bad [Int] Int\ndefn bad [x]\n    let a 1\n    let a 2\n    + x a"
	assert.Contains(t, evalSession(session, badBody), "redefinition of 'a'")
}

func TestREPLRedefineProtocolImplMultiParamAndPointers(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	// 1-param protocol + impl + function referencing protocol directly as existential type.
	proto1 := "protocol Printable [a]\n    anno show [a] Str\n    anno describe [a Str] Str"
	assert.Equal(t, "<protocol Printable>", evalSession(session, proto1))

	impl1 := "impl Printable Int\n    defn show [n]\n        concat \"v1:\" (str n)\n    defn describe [n p]\n        concat p (str n)"
	assert.Equal(t, "nil : Nil", evalSession(session, impl1))

	// Bind both existential function and first-class protocol method alias before replacing impl.
	assert.Equal(t, "(Fn [Printable] Str)", evalSession(session, `anno render [Printable] Str`))
	assert.Equal(t, "<fn render> : (Fn [Printable] Str)", evalSession(session, "defn render [x]\n    show x"))
	assert.Equal(t, "<protocol-fn Printable.show> : (ProtocolMethod Printable.show)", evalSession(session, `let my_show show`))
	assert.Equal(t, `"v1:42" : Str`, evalSession(session, `render 42`))
	assert.Equal(t, `"v1:42" : Str`, evalSession(session, `my_show 42`))

	// Replace impl in place; existing render and my_show pointers see v2 immediately!
	impl2 := "impl Printable Int\n    defn show [n]\n        concat \"v2:\" (str n)\n    defn describe [n p]\n        concat p \"=\" (str n)"
	assert.Equal(t, "nil : Nil", evalSession(session, impl2))
	assert.Equal(t, `"v2:42" : Str`, evalSession(session, `show 42`))
	assert.Equal(t, `"v2:42" : Str`, evalSession(session, `render 42`))
	assert.Equal(t, `"v2:42" : Str`, evalSession(session, `my_show 42`))
	assert.Equal(t, `"num=42" : Str`, evalSession(session, `describe 42 "num"`))

	// Failed impl edit rolls back cleanly, preserving v2.
	badImpl := "impl Printable Int\n    defn show [n]\n        + n 1\n    defn describe [n p]\n        p"
	assert.Contains(t, evalSession(session, badImpl), "TypeError")
	assert.Equal(t, `"v2:42" : Str`, evalSession(session, `show 42`))

	// Duplicate impl for same type within ONE block is still strictly rejected.
	dupInSameBlock := "impl Printable Int\n    defn show [n]\n        \"a\"\n    defn describe [n p]\n        p\nimpl Printable Int\n    defn show [n]\n        \"b\"\n    defn describe [n p]\n        p"
	assert.Contains(t, evalSession(session, dupInSameBlock), "duplicate implementation")
	assert.Equal(t, `"v2:42" : Str`, evalSession(session, `show 42`))

	// Redefining protocol itself clears stale methods (`describe`) and allows pasting protocol + impl together.
	redefBoth := "protocol Printable [a]\n    anno show [a] Str\nimpl Printable Int\n    defn show [n]\n        concat \"v3:\" (str n)"
	assert.Equal(t, "nil : Nil", evalSession(session, redefBoth))
	_, hasDescribe := session.Env.GetLocal("describe")
	assert.False(t, hasDescribe)
	assert.Equal(t, `"v3:7" : Str`, evalSession(session, `show 7`))

	// Multi-param protocol impl replacement including changing the return type param.
	mergeProto := "protocol Merge [a b out]\n    anno merge [a b] out"
	assert.Equal(t, "<protocol Merge>", evalSession(session, mergeProto))
	assert.Equal(t, "nil : Nil", evalSession(session, "impl Merge Str Int Str\n    defn merge [s n]\n        concat s (str n)"))
	assert.Equal(t, `"v2" : Str`, evalSession(session, `merge "v" 2`))

	assert.Equal(t, "nil : Nil", evalSession(session, "impl Merge Str Int Int\n    defn merge [s n]\n        + n 10"))
	assert.Equal(t, "12 : Int", evalSession(session, `merge "v" 2`))

	// Macro-generated impl replacement works too (Phase 1 expands before staging).
	macroDef := "defmacro derive_show [t prefix]\n    `(impl Printable ~t (defn show [x] (concat ~prefix (str x))))"
	assert.Equal(t, "<macro derive_show>", evalSession(session, macroDef))
	assert.Equal(t, "nil : Nil", evalSession(session, `derive_show Int "m1:"`))
	assert.Equal(t, `"m1:9" : Str`, evalSession(session, `show 9`))
	assert.Equal(t, "nil : Nil", evalSession(session, `derive_show Int "m2:"`))
	assert.Equal(t, `"m2:9" : Str`, evalSession(session, `show 9`))
}
