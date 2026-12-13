package evaluator

import (
	"bytes"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNilStrictBoolIfAndPreludeEnumsRuntime(t *testing.T) {
	t.Run("Nil value, Eq.=, Nil.=, and 1-armed Nil if", func(t *testing.T) {
		var out bytes.Buffer
		WithProcessContext(ProcessContext{Stdout: &out}, func() {
			env := ast.NewEnvironment()
			mustLoadBuiltins(t, env)

			code := `
import core/io [print]
let r1 (if true (print "ran;"))
let r2 (if false (print "skipped;"))
list r1 r2 (= r1 Nil) (= r2 Nil) (Eq.= r1 r2) (Nil.= r2)
`
			val, err := evalTestCode(t, env, nil, code)
			require.NoError(t, err)
			assert.Equal(t, "( Nil Nil true true true true )", val.String())
		})
		assert.Equal(t, "ran;", out.String())
	})

	t.Run("unit and nil are free variable names and protocol impl on Nil works", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
protocol Printable [a]
    anno show [a] Str

impl Printable Nil
    defn show [x]
        "nothing"

let unit "km"
let nil 5
list unit nil (Nil.show) (Printable.show Nil)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( km 5 nothing nothing )", val.String())
	})

	t.Run("strict Bool if rejects non-Bool condition and 1-armed non-Nil body", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		_, err := evalTestCode(t, env, nil, `if 1 "a" "b"`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "if condition must be Bool, got Int")

		_, err = evalTestCode(t, env, nil, `if Nil "a" "b"`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "if condition must be Bool, got Nil")

		_, err = evalTestCode(t, env, nil, `if true 42`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "1-armed if body must have type Nil, got Int")
	})

	t.Run("prelude Option and Result work without importing core, including Option.=, Result.=, and inherent methods", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
anno ok_res [Int] (Result Int Str)
defn ok_res [n]
    Ok n

anno err_res [Str] (Result Int Str)
defn err_res [s]
    Error s

let m1 (Some 10)
let m2 None
let r1 (ok_res 7)
let r2 (err_res "boom")

list
    (Option.= m1 (Some 10))
    (Option.= m1 m2)
    (= m2 None)
    (Result.= r1 (ok_res 7))
    (Result.= r1 r2)
    (Result.= r2 (err_res "boom"))
    (m1.some?)
    (m1.none?)
    (m2.some?)
    (m2.none?)
    (m1.unwrap_or 0)
    (m2.unwrap_or 99)
    (r1.ok?)
    (r1.error?)
    (r2.ok?)
    (r2.error?)
    (r1.unwrap_or 0)
    (r2.unwrap_or 42)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( true false true true false true true false false true 10 99 true false false true 7 42 )", val.String())
	})
}
