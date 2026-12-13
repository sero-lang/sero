package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenericDefnScopedTypeParams(t *testing.T) {
	t.Run("type params are in scope for type expressions inside generic defn bodies", func(t *testing.T) {
		got, err := checkConcCode(t, `
anno make_box [a] (Chan a)
defn make_box [x]
    let ch ((Chan a) 1)
    let _ (ch.send x)
    ch

anno make_res_chan [Int (Fn [] (Result a e))] (Chan (Result a e))
defn make_res_chan [cap f]
    let ch ((Chan (Result a e)) cap)
    let _ (ch.send (f))
    ch

let c1 (make_box "hi")
let c2 (make_res_chan 2 (fn [] (if true (Ok 7) (Error "e"))))
[(c1.recv) (c2.recv)]
`)
		require.NoError(t, err)
		assert.Equal(t, "[(Option Str) (Option (Result Int Str))]", ast.TypeName(got))
	})

	t.Run("value parameter and let bindings shadow generic type param names cleanly", func(t *testing.T) {
		got, err := checkConcCode(t, `
anno id [a] a
defn id [a]
    a

anno shadow_let [a] Int
defn shadow_let [x]
    let a 42
    a

[(id "ok") (shadow_let true)]
`)
		require.NoError(t, err)
		assert.Equal(t, "[Str Int]", ast.TypeName(got))
	})

	t.Run("rejects using a generic type param directly as a runtime value", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			code    string
			wantErr string
		}{
			{
				name:    "bare indented line",
				code:    "anno bad [a] a\ndefn bad [x]\n    a",
				wantErr: "Undeclared symbol a",
			},
			{
				name:    "atom in call argument",
				code:    "anno bad [a] Str\ndefn bad [x]\n    \"\".concat a",
				wantErr: "Undeclared symbol a",
			},
			{
				name:    "call head",
				code:    "anno bad [a] a\ndefn bad [x]\n    a x",
				wantErr: "Undeclared function a",
			},
			{
				name:    "dot selector receiver",
				code:    "anno bad [a] Int\ndefn bad [x]\n    a.len",
				wantErr: "Undeclared symbol a",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, err := checkConcCode(t, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
			})
		}
	})
}

func TestMergeFnTypesWithWildcardEnums(t *testing.T) {
	t.Run("merges thunk vectors returning Ok and Error into homogeneous Result thunks", func(t *testing.T) {
		got, err := checkConcCode(t, `
anno run_all [(Vec (Fn [] (Result a e)))] (Result a e)
defn run_all [tasks]
    let first ((tasks.nth 0).unwrap_or (fn [] (run_all tasks)))
    first

let tasks [
    (fn [] (Ok 1))
    (fn [] (Error "bad"))
    (fn [] (Ok 3))
]
run_all tasks
`)
		require.NoError(t, err)
		assert.Equal(t, "(Result Int Str)", ast.TypeName(got))
	})

	t.Run("if branches returning wildcard Option thunks merge into homogeneous FnType", func(t *testing.T) {
		got, err := checkConcCode(t, `
let f
    if true
        fn [] None
        fn [] (Some 42)
f
`)
		require.NoError(t, err)
		assert.Equal(t, "(Option Int)", ast.TypeName(got))
	})

	t.Run("generic unifyBoundVar merges FnTypes returning wildcard Result variants", func(t *testing.T) {
		got, err := checkConcCode(t, `
anno pick [Bool a a] a
defn pick [cond x y]
    if cond x y

let f (pick true (fn [] (Ok 10)) (fn [] (Error "oops")))
f
`)
		require.NoError(t, err)
		assert.Equal(t, "(Result Int Str)", ast.TypeName(got))
	})

	t.Run("incompatible FnType enum returns stay a Union without unsound widening", func(t *testing.T) {
		got, err := checkConcCode(t, `
let f
    if true
        fn [] (Some 1)
        fn [] (Some "one")
f
`)
		require.NoError(t, err)
		assert.Equal(t, "(Union (Fn [] (Option Int)) (Fn [] (Option Str)))", ast.TypeName(got))
	})
}
