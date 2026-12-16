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

func TestREPLRedefineDefTypeAndFlatEnv(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	// Redefine let including self-reference and changing types.
	assert.Equal(t, "10 : Int", evalSession(session, `def x 10`))
	assert.Equal(t, "15 : Int", evalSession(session, `def x (x.+ 5)`))
	assert.Equal(t, `"now-str" : Str`, evalSession(session, `def x "now-str"`))

	// Redefine concrete, struct, and parameterized types.
	assert.Equal(t, "UserId", evalSession(session, `type UserId Int`))
	assert.Equal(t, "(UserId 123) : UserId", evalSession(session, `UserId 123`))
	assert.Equal(t, "UserId", evalSession(session, `type UserId Str`))
	assert.Equal(t, `(UserId "abc") : UserId`, evalSession(session, `UserId "abc"`))

	// Existing functions referencing a redefined top-level binding see the updated value.
	assert.Equal(t, "(Fn [] Str)", evalSession(session, `anno read_x [] Str`))
	assert.Equal(t, "<fn read_x> : (Fn [] Str)", evalSession(session, "defn read_x []\n    x"))
	assert.Equal(t, `"now-str" : Str`, evalSession(session, `read_x`))
	assert.Equal(t, `"updated" : Str`, evalSession(session, `def x "updated"`))
	assert.Equal(t, `"updated" : Str`, evalSession(session, `read_x`))

	// Session env remains a single flat frame (no growing frame chain).
	assert.Equal(t, 1, len(session.Env.Frames()))
}

func TestREPLClosuresAndTopLevelRedefinition(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	assert.Equal(t, "10 : Int", evalSession(session, `def offset 10`))
	assert.Equal(t, "(Fn [Int] (Fn [Int] Int))", evalSession(session, `anno make_adder [Int] (Fn [Int] Int)`))
	assert.Equal(t, "<fn make_adder> : (Fn [Int] (Fn [Int] Int))", evalSession(session, "defn make_adder [n]\n    fn [x] ((x.+ n).+ offset)"))
	assert.Equal(t, "<fn> : (Fn [Int] Int)", evalSession(session, `def add5 (make_adder 5)`))
	assert.Equal(t, "16 : Int", evalSession(session, `add5 1`))

	// Redefining top-level `offset` updates what `add5` reads, while `add5` keeps its captured `n = 5`.
	assert.Equal(t, "100 : Int", evalSession(session, `def offset 100`))
	assert.Equal(t, "106 : Int", evalSession(session, `add5 1`))

	// Contextual anonymous fn returned from defn persists its concrete type across REPL lines.
	assert.Equal(t, "(Fn [] (Fn [Int Int] Int))", evalSession(session, `anno make_add [] (Fn [Int Int] Int)`))
	assert.Equal(t, "<fn make_add> : (Fn [] (Fn [Int Int] Int))", evalSession(session, "defn make_add []\n    fn [a b] (a.+ b)"))
	assert.Equal(t, "<fn> : (Fn [Int Int] Int)", evalSession(session, `def add (make_add)`))
	assert.Equal(t, "42 : Int", evalSession(session, `add 40 2`))
}

func TestREPLRedefineAnnoDefnAndStrictBodies(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	// Overwrite pending anno before defn.
	assert.Equal(t, "(Fn [Int] Str)", evalSession(session, `anno add [Int] Str`))
	assert.Equal(t, "(Fn [Int Int] Int)", evalSession(session, `anno add [Int Int] Int`))

	// Define add with a bug, verify behavior, then fail an edit and verify rollback.
	assert.Equal(t, "<fn add> : (Fn [Int Int] Int)", evalSession(session, "defn add [x y]\n    x.+ 1"))
	assert.Equal(t, "3 : Int", evalSession(session, `add 2 3`))

	errOut := evalSession(session, "defn add [x y]\n    \"bad\"")
	assert.Contains(t, errOut, "TypeError")
	assert.Equal(t, "3 : Int", evalSession(session, `add 2 3`))

	// Re-running defn without repeating anno reuses existing function signature.
	assert.Equal(t, "<fn add> : (Fn [Int Int] Int)", evalSession(session, "defn add [x y]\n    x.+ y"))
	assert.Equal(t, "5 : Int", evalSession(session, `add 2 3`))

	// Changing signature with new anno + defn in one block (even with a stale pending anno first).
	assert.Equal(t, "(Fn [Bool] Bool)", evalSession(session, `anno add [Bool] Bool`))
	assert.Equal(t, "<fn add> : (Fn [Str Str] Str)", evalSession(session, "anno add [Str Str] Str\ndefn add [a b]\n    a.concat b"))
	assert.Equal(t, `"hi sero" : Str`, evalSession(session, `add "hi " "sero"`))
	assert.Empty(t, session.Env.LocalAnnos())

	// Strictness is still enforced inside function bodies.
	badBody := "anno bad [Int] Int\ndefn bad [x]\n    def a 1\n    def a 2\n    x.+ a"
	assert.Contains(t, evalSession(session, badBody), "redefinition of 'a'")
}

func TestREPLRedefineProtocolImplMultiParamAndPointers(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	// 1-param protocol + impl + function referencing protocol directly as existential type.
	proto1 := "protocol Printable [a]\n    anno show [a] Str\n    anno describe [a Str] Str"
	assert.Equal(t, "<protocol Printable>", evalSession(session, proto1))

	impl1 := "impl Printable Int\n    defn show [n]\n        \"v1:\".concat (n.to_str)\n    defn describe [n p]\n        p.concat (n.to_str)"
	assert.Equal(t, "Nil : Nil", evalSession(session, impl1))

	// Bind both existential function, concrete cached-key function, and first-class protocol function alias before replacing impl.
	assert.Equal(t, "(Fn [Printable] Str)", evalSession(session, `anno render [Printable] Str`))
	assert.Equal(t, "<fn render> : (Fn [Printable] Str)", evalSession(session, "defn render [x]\n    x.show"))
	assert.Equal(t, "(Fn [Int] Str)", evalSession(session, `anno render_int [Int] Str`))
	assert.Equal(t, "<fn render_int> : (Fn [Int] Str)", evalSession(session, "defn render_int [n]\n    n.show"))
	assert.Equal(t, "<protocol-fn Printable.show> : (ProtocolFn Printable.show)", evalSession(session, `def my_show Printable.show`))
	assert.Equal(t, `"v1:42" : Str`, evalSession(session, `render 42`))
	assert.Equal(t, `"v1:42" : Str`, evalSession(session, `render_int 42`))
	assert.Equal(t, `"v1:42" : Str`, evalSession(session, `my_show 42`))

	// Replace impl in place; existing render, render_int (cached ExactKey), and my_show pointers see v2 immediately!
	impl2 := "impl Printable Int\n    defn show [n]\n        \"v2:\".concat (n.to_str)\n    defn describe [n p]\n        \"=\".join [p (n.to_str)]"
	assert.Equal(t, "Nil : Nil", evalSession(session, impl2))
	assert.Equal(t, `"v2:42" : Str`, evalSession(session, `42.show`))
	assert.Equal(t, `"v2:42" : Str`, evalSession(session, `render 42`))
	assert.Equal(t, `"v2:42" : Str`, evalSession(session, `render_int 42`))
	assert.Equal(t, `"v2:42" : Str`, evalSession(session, `my_show 42`))
	assert.Equal(t, `"num=42" : Str`, evalSession(session, `42.describe "num"`))

	// Failed impl edit rolls back cleanly, preserving v2.
	badImpl := "impl Printable Int\n    defn show [n]\n        n.+ 1\n    defn describe [n p]\n        p"
	assert.Contains(t, evalSession(session, badImpl), "TypeError")
	assert.Equal(t, `"v2:42" : Str`, evalSession(session, `42.show`))

	// Duplicate impl for same type within ONE block is still strictly rejected.
	dupInSameBlock := "impl Printable Int\n    defn show [n]\n        \"a\"\n    defn describe [n p]\n        p\nimpl Printable Int\n    defn show [n]\n        \"b\"\n    defn describe [n p]\n        p"
	assert.Contains(t, evalSession(session, dupInSameBlock), "duplicate implementation")
	assert.Equal(t, `"v2:42" : Str`, evalSession(session, `42.show`))

	// Redefining protocol itself clears stale methods (`describe`) and allows pasting protocol + impl together.
	redefBoth := "protocol Printable [a]\n    anno show [a] Str\nimpl Printable Int\n    defn show [n]\n        \"v3:\".concat (n.to_str)"
	assert.Equal(t, "Nil : Nil", evalSession(session, redefBoth))
	assert.Contains(t, evalSession(session, `42.describe "num"`), "TypeError")
	assert.Equal(t, `"v3:7" : Str`, evalSession(session, `7.show`))

	// Multi-param protocol impl replacement including changing the return type param.
	mergeProto := "protocol Merge [a b out]\n    anno merge [a b] out"
	assert.Equal(t, "<protocol Merge>", evalSession(session, mergeProto))
	assert.Equal(t, "Nil : Nil", evalSession(session, "impl Merge Str Int Str\n    defn merge [s n]\n        s.concat (n.to_str)"))
	assert.Equal(t, `"v2" : Str`, evalSession(session, `"v".merge 2`))

	assert.Equal(t, "Nil : Nil", evalSession(session, "impl Merge Str Int Int\n    defn merge [s n]\n        n.+ 10"))
	assert.Equal(t, "12 : Int", evalSession(session, `"v".merge 2`))

	// Macro-generated impl replacement works too (Phase 1 expands before staging).
	macroDef := "defmacro derive_show [t prefix]\n    `(impl Printable ~t (defn show [x] ((. ~prefix concat) (x.to_str))))"
	assert.Equal(t, "<macro derive_show>", evalSession(session, macroDef))
	assert.Equal(t, "Nil : Nil", evalSession(session, `derive_show Int "m1:"`))
	assert.Equal(t, `"m1:9" : Str`, evalSession(session, `9.show`))
	assert.Equal(t, "Nil : Nil", evalSession(session, `derive_show Int "m2:"`))
	assert.Equal(t, `"m2:9" : Str`, evalSession(session, `9.show`))
}

func TestREPLRedefineBlanketImplAndCoherence(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	assert.Equal(t, "<struct Box>", evalSession(session, `struct Box [t] {:value t}`))
	assert.Equal(t, "<protocol Printable>", evalSession(session, "protocol Printable [a]\n    anno show [a] Str"))
	assert.Equal(t, "Nil : Nil", evalSession(session, "impl Printable Int\n    defn show [n]\n        n.to_str"))

	// Define blanket impl on (Box a) with `where (Printable a)`, plus a closure caching its DispatchKey.
	boxImpl1 := "impl Printable (Box a)\n    where (Printable a)\n    defn show [b]\n        \"\".join [\"B1(\" ((b :value).show) \")\"]"
	assert.Equal(t, "Nil : Nil", evalSession(session, boxImpl1))
	assert.Equal(t, "(Fn [(Box Int)] Str)", evalSession(session, `anno show_int_box [(Box Int)] Str`))
	assert.Equal(t, "<fn show_int_box> : (Fn [(Box Int)] Str)", evalSession(session, "defn show_int_box [b]\n    b.show"))
	assert.Equal(t, `"B1(42)" : Str`, evalSession(session, `(Box {:value 42}).show`))
	assert.Equal(t, `"B1(42)" : Str`, evalSession(session, `show_int_box (Box {:value 42})`))

	// Strict non-overlap coherence still rejects overlapping concrete impl `(Box Int)` in the REPL.
	overlapImpl := "impl Printable (Box Int)\n    defn show [b]\n        \"overlap\""
	assert.Contains(t, evalSession(session, overlapImpl), "overlapping implementation")
	assert.Equal(t, `"B1(42)" : Str`, evalSession(session, `(Box {:value 42}).show`))

	// Replacing the blanket impl itself (even with alpha-renamed type variable `x`) succeeds cleanly
	// and updates committed closures whose lowered *ast.ResolvedRef cached the old DispatchKey.
	boxImpl2 := "impl Printable (Box x)\n    where (Printable x)\n    defn show [b]\n        \"\".join [\"B2(\" ((b :value).show) \")\"]"
	assert.Equal(t, "Nil : Nil", evalSession(session, boxImpl2))
	assert.Equal(t, `"B2(42)" : Str`, evalSession(session, `(Box {:value 42}).show`))
	assert.Equal(t, `"B2(42)" : Str`, evalSession(session, `show_int_box (Box {:value 42})`))

	// Adding a new concrete impl later (`impl Printable Str`) is immediately visible to the
	// committed blanket impl's runtime existential `match` (verifies constraint Protocol remapping).
	assert.Equal(t, "Nil : Nil", evalSession(session, "impl Printable Str\n    defn show [s]\n        s"))
	assert.Equal(t, "(Fn [(Union (Box Int) (Box Str))] Str)", evalSession(session, `anno inspect [(Union (Box Int) (Box Str))] Str`))
	assert.Equal(t, "<fn inspect> : (Fn [(Union (Box Int) (Box Str))] Str)", evalSession(session, "defn inspect [v]\n    match v\n        (Printable p)\n            p.show\n        _\n            \"no\""))
	assert.Equal(t, `"B2(hello)" : Str`, evalSession(session, `inspect (Box {:value "hello"})`))
}

func TestREPLRedefineInherentImplAndRollback(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	assert.Equal(t, "User", evalSession(session, `struct User {:name Str :age Int}`))
	assert.Equal(t, `(User {:age 30 :name "alice"}) : User`, evalSession(session, `def u (User {:name "alice" :age 30})`))

	// Define inherent messages on User.
	impl1 := "impl User\n    anno greet [User Str] Str\n    defn greet [u prefix]\n        \", \".join [prefix (u :name)]\n    anno label [User] Str\n    defn label [u]\n        u :name"
	assert.Equal(t, "Nil : Nil", evalSession(session, impl1))
	assert.Equal(t, `"hi, alice" : Str`, evalSession(session, `u.greet "hi"`))
	assert.Equal(t, `"alice" : Str`, evalSession(session, `u.label`))

	// Failed inherent impl edit rolls back cleanly without clobbering working methods.
	badImpl := "impl User\n    anno greet [User Str] Str\n    defn greet [u prefix]\n        42"
	assert.Contains(t, evalSession(session, badImpl), "return type mismatch")
	assert.Equal(t, `"hi, alice" : Str`, evalSession(session, `u.greet "hi"`))
	assert.Equal(t, `"alice" : Str`, evalSession(session, `u.label`))

	// Redefining a single inherent message updates it while preserving untouched sibling methods.
	impl2 := "impl User\n    anno greet [User Str] Str\n    defn greet [u prefix]\n        \"! \".join [prefix (u :name)]"
	assert.Equal(t, "Nil : Nil", evalSession(session, impl2))
	assert.Equal(t, `"yo! alice" : Str`, evalSession(session, `u.greet "yo"`))
	assert.Equal(t, `"alice" : Str`, evalSession(session, `u.label`))

	// Updating a struct field via keyword set returns a shallow copy without mutating the original.
	assert.Equal(t, `(User {:age 30 :name "bob"}) : User`, evalSession(session, `def u2 (u :name "bob")`))
	assert.Equal(t, `"yo! alice" : Str`, evalSession(session, `u.greet "yo"`))
	assert.Equal(t, `"yo! bob" : Str`, evalSession(session, `u2.greet "yo"`))

	// Unwrapping a generic nominal struct preserves its concrete unnamed StructType across REPL lines.
	assert.Equal(t, `<struct Box>`, evalSession(session, `struct Box [a] {:val a}`))
	assert.Equal(t, `{:val 42} : {:val Int}`, evalSession(session, `def raw (unwrap (Box {:val 42}))`))
	assert.Equal(t, `42 : Int`, evalSession(session, `raw :val`))
}

func TestREPLEnumDefinitionAndImplRedefinition(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	assert.Equal(t, "Color", evalSession(session, "enum Color\n    Red\n    Rgb Int Int Int"))
	assert.Equal(t, "Red : Color", evalSession(session, `def c Red`))
	assert.Equal(t, "(Rgb 1 2 3) : Color", evalSession(session, `def rgb (Rgb 1 2 3)`))

	impl1 := "impl Color\n    anno label [Color] Str\n    defn label [c]\n        match c\n            Red\n                \"red\"\n            (Rgb _ _ _)\n                \"rgb\""
	assert.Equal(t, "Nil : Nil", evalSession(session, impl1))
	assert.Equal(t, `"red" : Str`, evalSession(session, `c.label`))
	assert.Equal(t, `"rgb" : Str`, evalSession(session, `rgb.label`))

	// Failed edit rolls back cleanly.
	badImpl := "impl Color\n    anno label [Color] Str\n    defn label [c]\n        match c\n            Red\n                \"only-red\""
	assert.Contains(t, evalSession(session, badImpl), "non-exhaustive match")
	assert.Equal(t, `"red" : Str`, evalSession(session, `c.label`))

	// Successful edit replaces inherent impl.
	impl2 := "impl Color\n    anno label [Color] Str\n    defn label [c]\n        match c\n            Red\n                \"RED\"\n            (Rgb r _ _)\n                \"R=\".concat (r.to_str)"
	assert.Equal(t, "Nil : Nil", evalSession(session, impl2))
	assert.Equal(t, `"RED" : Str`, evalSession(session, `c.label`))
	assert.Equal(t, `"R=1" : Str`, evalSession(session, `rgb.label`))
}
