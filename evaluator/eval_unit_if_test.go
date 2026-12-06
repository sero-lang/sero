package evaluator

import (
	"bytes"
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnitStrictBoolIfAndPreludeEnumsRuntime(t *testing.T) {
	t.Run("unit value, Unit.=, and 1-armed Unit if", func(t *testing.T) {
		var out bytes.Buffer
		WithProcessContext(ProcessContext{Stdout: &out}, func() {
			env := ast.NewEnvironment()
			mustLoadBuiltins(t, env)

			code := `
let r1 (if true (print "ran;"))
let r2 (if false (print "skipped;"))
let eq_u (and_u (= r1 unit) (= r2 unit) (Unit.= r1 r2))
eq_u
`
			_ = code
			code2 := `
let r1 (if true (print "ran;"))
let r2 (if false (print "skipped;"))
list r1 r2 (= r1 unit) (= r2 unit) (Unit.= r1 r2)
`
			val, err := evalTestCode(t, env, nil, code2)
			require.NoError(t, err)
			assert.Equal(t, "( unit unit true true true )", val.String())
		})
		assert.Equal(t, "ran;", out.String())
	})

	t.Run("strict Bool if rejects non-Bool condition and 1-armed non-Unit body", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		_, err := evalTestCode(t, env, nil, `if 1 "a" "b"`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "if condition must be Bool, got Int")

		_, err = evalTestCode(t, env, nil, `if true 42`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "1-armed if body must have type Unit, got Int")
	})

	t.Run("prelude Maybe and Result work without importing core, including Maybe.= and Result.=", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
anno ok_res [Int] (Result Str Int)
defn ok_res [n]
    Ok n

anno err_res [Str] (Result Str Int)
defn err_res [s]
    Err s

let m1 (Some 10)
let m2 None
let r1 (ok_res 7)
let r2 (err_res "boom")

list
    (Maybe.= m1 (Some 10))
    (Maybe.= m1 m2)
    (= m2 None)
    (Result.= r1 (ok_res 7))
    (Result.= r1 r2)
    (Result.= r2 (err_res "boom"))
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( true false true true false true )", val.String())
	})
}
