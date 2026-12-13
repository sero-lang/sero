package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNilAndStrictBoolIfTypechecking(t *testing.T) {
	t.Run("Nil serves as both type and value; unit and nil are free variable names", func(t *testing.T) {
		typ, err := checkCode(t, `Nil`)
		require.NoError(t, err)
		assert.Equal(t, "Nil", ast.TypeName(typ))

		typ, err = checkCode(t, `'Nil`)
		require.NoError(t, err)
		assert.Equal(t, "Nil", ast.TypeName(typ))

		typ, err = checkCode(t, `
anno noop [] Nil
defn noop []
    Nil

noop
`)
		require.NoError(t, err)
		assert.Equal(t, "Nil", ast.TypeName(typ))

		// Lowercase `unit` and `nil` are ordinary variable names now.
		typ, err = checkCode(t, `
let unit "km"
let nil 42
unit
`)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))

		// Old `Unit` type is no longer defined.
		_, err = checkCode(t, `
anno f [Unit] Int
defn f [x]
    1
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "Unit")

		// Lowercase `nil` in type position suggests `Nil`.
		_, err = checkCode(t, `
anno f [nil] Int
defn f [x]
    1
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "Nil")

		// `Nil` cannot be shadowed in let.
		_, err = checkCode(t, `let Nil 5`)
		require.Error(t, err)
	})

	t.Run("protocol impl on Nil works; inherent impl on Nil is rejected", func(t *testing.T) {
		typ, err := checkCode(t, `
protocol Printable [a]
    anno show [a] Str

impl Printable Nil
    defn show [x]
        "Nil"

Nil.show
`)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))

		_, err = checkCode(t, `
impl Nil
    anno show [Nil] Str
    defn show [x]
        "Nil"
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "inherent impl requires a nominal struct, type, or enum, got Nil")
	})

	t.Run("match supports Nil literal and (Nil x) typed binding", func(t *testing.T) {
		typ, err := checkCode(t, `
alias MaybeInt (Union Nil Int)
anno describe [MaybeInt] Str
defn describe [v]
    match v
        Nil
            "nothing"
        n
            "int"

describe Nil
`)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))

		typ, err = checkCode(t, `
anno take_nil [(Union Nil Int)] Int
defn take_nil [v]
    match v
        (Nil _)
            0
        (Int n)
            n

take_nil Nil
`)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))
	})

	t.Run("if requires strict Bool condition", func(t *testing.T) {
		cases := []struct {
			name string
			code string
			want string
		}{
			{name: "Int condition", code: `if 1 "yes" "no"`, want: "if condition must be Bool, got Int"},
			{name: "Str condition", code: `if "hi" 1 2`, want: "if condition must be Bool, got Str"},
			{name: "Nil condition", code: `if Nil 1 2`, want: "if condition must be Bool, got Nil"},
			{name: "Option condition", code: `if (Some 1) 1 2`, want: "if condition must be Bool, got (Option Int)"},
			{name: "None condition", code: `if None 1 2`, want: "if condition must be Bool, got (Option _)"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := checkCode(t, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.want)
			})
		}
	})

	t.Run("1-armed if requires Nil body and returns Nil", func(t *testing.T) {
		typ, err := checkCode(t, `if true Nil`)
		require.NoError(t, err)
		assert.Equal(t, "Nil", ast.TypeName(typ))

		typ, err = checkCode(t, `
anno log_if [Bool] Nil
defn log_if [flag]
    if flag
        do
            let x 1
            Nil

log_if false
`)
		require.NoError(t, err)
		assert.Equal(t, "Nil", ast.TypeName(typ))

		_, err = checkCode(t, `if true 42`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "1-armed if body must have type Nil, got Int")
	})

	t.Run("prelude Option and Result exhaustiveness and Bool exhaustiveness", func(t *testing.T) {
		_, err := checkCode(t, `
anno bad_opt [(Option Int)] Int
defn bad_opt [m]
    match m
        (Some x)
            x
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing None")

		_, err = checkCode(t, `
anno bad_res [(Result Int Str)] Int
defn bad_res [r]
    match r
        (Ok x)
            x
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing Error")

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
