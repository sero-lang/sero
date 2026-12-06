package evaluator

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuiltinStrIntBoolStructMessages(t *testing.T) {
	t.Run("Str messages and escapes work end-to-end", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
let lines (("line1\nline2\n".trim).split "\n")
let split_ok ("--env=FOO=bar".split_once "=")
let split_none ("--flag".split_once "=")
let parsed_neg ("-99".parse_int)
let parsed_bad ("99x".parse_int)
list
    "café".len
    "café".slice 2 4
    "café".slice 0 99
    "--dry-run".starts_with? "--"
    "app.x".ends_with? ".x"
    "a=b".contains? "="
    "  hi\t".trim
    "--port".trim_prefix "--"
    "app.x".trim_suffix ".x"
    "dry-run".replace "-" "_"
    "Hello".upper
    "Hello".lower
    lines
    split_ok
    split_none
    parsed_neg
    parsed_bad
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( 4 (Some fé) None true true true hi port app dry_run HELLO hello [ line1 line2 ] (Some [ --env FOO=bar ]) None (Some -99) None )", val.String())
	})

	t.Run("Int messages work direct, bound, unbound, and in -> pipelines", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
import core [->]
let sub Int.-
let lt5 5.<
let piped
    -> 20
        .- 7
        .+ 2
list (5.+ 3) (5.- 8) (sub 10 4) (lt5 6) (lt5 5) (2.< 3) (2.<= 2) (3.> 2) (2.>= 3) piped
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( 8 -3 6 true false true true true false 15 )", val.String())
	})

	t.Run("Bool.not works direct, unbound, and in -> pipelines", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
import core [-> Empty]
let inv Bool.not
let piped
    -> ("".empty?)
        .not
list (true.not) (false.not) (inv true) piped
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( false true false false )", val.String())
	})

	t.Run("Struct.entries keeps :entries field namespace separate", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
let s {:entries 42 :name "ok"}
list (s :entries) (s.entries)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( 42 ( [ :entries 42 ] [ :name ok ] ) )", val.String())
	})
}
