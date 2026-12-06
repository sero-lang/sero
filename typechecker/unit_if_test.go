package typechecker

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnitAndStrictBoolIfTypechecking(t *testing.T) {
	t.Run("unit literal has type Unit and nil is no longer defined", func(t *testing.T) {
		typ, err := checkCode(t, `unit`)
		require.NoError(t, err)
		assert.Equal(t, "Unit", ast.TypeName(typ))

		typ, err = checkCode(t, `
anno noop [] Unit
defn noop []
    unit

noop
`)
		require.NoError(t, err)
		assert.Equal(t, "Unit", ast.TypeName(typ))

		_, err = checkCode(t, `nil`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "Undeclared")

		_, err = checkCode(t, `
anno f [Nil] Int
defn f [x]
    1
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "Nil")
	})

	t.Run("if requires strict Bool condition", func(t *testing.T) {
		cases := []struct {
			name string
			code string
			want string
		}{
			{name: "Int condition", code: `if 1 "yes" "no"`, want: "if condition must be Bool, got Int"},
			{name: "Str condition", code: `if "hi" 1 2`, want: "if condition must be Bool, got Str"},
			{name: "Unit condition", code: `if unit 1 2`, want: "if condition must be Bool, got Unit"},
			{name: "Maybe condition", code: `if (Some 1) 1 2`, want: "if condition must be Bool, got (Maybe Int)"},
			{name: "None condition", code: `if None 1 2`, want: "if condition must be Bool, got (Maybe _)"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := checkCode(t, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.want)
			})
		}
	})

	t.Run("1-armed if requires Unit body and returns Unit", func(t *testing.T) {
		typ, err := checkCode(t, `if true unit`)
		require.NoError(t, err)
		assert.Equal(t, "Unit", ast.TypeName(typ))

		typ, err = checkCode(t, `
anno log_if [Bool] Unit
defn log_if [flag]
    if flag
        do
            let x 1
            unit

log_if false
`)
		require.NoError(t, err)
		assert.Equal(t, "Unit", ast.TypeName(typ))

		_, err = checkCode(t, `if true 42`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "1-armed if body must have type Unit, got Int")
	})

	t.Run("prelude Maybe and Result exhaustiveness and Bool exhaustiveness", func(t *testing.T) {
		_, err := checkCode(t, `
anno bad_maybe [(Maybe Int)] Int
defn bad_maybe [m]
    match m
        (Some x)
            x
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing Maybe.None")

		_, err = checkCode(t, `
anno bad_res [(Result Str Int)] Int
defn bad_res [r]
    match r
        (Ok x)
            x
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing Result.Err")

		_, err = checkCode(t, `
anno bad_bool [Bool] Int
defn bad_bool [b]
    match b
        true
            1
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing false")

		typ, err := checkCode(t, `
anno ok_bool [Bool] Int
defn ok_bool [b]
    match b
        true
            1
        false
            0
ok_bool true
`)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))
	})
}
