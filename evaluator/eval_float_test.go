package evaluator

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFloatAndNegativeLiterals(t *testing.T) {
	t.Run("negative int and float arithmetic, rounding, NaN, Inf, conversions, Eq, ToStr, match", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
def a -5
def b 3.14
def c -0.5
def d 1e-2
def pos_inf (1.0./ 0.0)
def neg_inf (-1.0./ 0.0)
def nan_val (0.0./ 0.0)

anno classify_float [Float] Str
defn classify_float [x]
    match x
        0.0
            "zero"
        -0.5
            "neg-half"
        _
            "other"

anno to_expr [Expr] Str
defn to_expr [e]
    match e
        (Float f)
            f.to_str
        _
            "no"

def expr_match (to_expr '3.5)

"|".join [
    ((a.+ 8).to_str)
    ((b.+ c).to_str)
    ((b.* 2.0).to_str)
    ((10.0./ 4.0).to_str)
    ((d.* 100.0).to_str)
    ((-3.7.abs).to_str)
    ((-3.7.floor).to_str)
    ((-3.7.ceil).to_str)
    ((2.5.round).to_str)
    ((pos_inf.inf?).to_str)
    ((neg_inf.inf?).to_str)
    ((nan_val.nan?).to_str)
    ((= nan_val nan_val).to_str)
    ((= -0.0 0.0).to_str)
    ((3.9.to_int).to_str)
    ((-3.9.to_int).to_str)
    ((nan_val.to_int).to_str)
    ((pos_inf.to_int).to_str)
    ((1e25.to_int).to_str)
    ((42.to_float).to_str)
    (("3.25".parse_float).to_str)
    (("-1.5e2".parse_float).to_str)
    (("1_000.0".parse_float).to_str)
    (("nope".parse_float).to_str)
    (classify_float -0.5)
    expr_match
]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t,
			"3|2.64|6.28|2.5|1.0|3.7|-4.0|-3.0|3.0|true|true|true|false|true|(Some 3)|(Some -3)|None|None|None|42.0|(Some 3.25)|(Some -150.0)|None|None|neg-half|3.5",
			val.String())
	})
}
