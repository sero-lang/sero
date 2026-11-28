package evaluator

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefMacroValidation(t *testing.T) {
	cases := []struct {
		name      string
		code      string
		startLine int
		wantLine  int
		wantCol   int
		wantSub   string
	}{
		{
			name:      "indented name and params rejected at indented line col 5",
			code:      "defmacro\n    sum [x y]\n    + x y",
			startLine: 6,
			wantLine:  7,
			wantCol:   5,
			wantSub:   "Expected a symbol for defmacro name",
		},
		{
			name:      "bare defmacro requires name params and body",
			code:      "defmacro",
			startLine: 2,
			wantLine:  2,
			wantCol:   1,
			wantSub:   "defmacro requires a name, parameter vector, and body",
		},
		{
			name:      "missing body rejected",
			code:      "defmacro sum [x y]",
			startLine: 3,
			wantLine:  3,
			wantCol:   1,
			wantSub:   "defmacro requires a name, parameter vector, and body",
		},
		{
			name:      "non-vector parameter list rejected at params token",
			code:      "defmacro sum (x y)\n    `(+ ~x ~y)",
			startLine: 4,
			wantLine:  4,
			wantCol:   14,
			wantSub:   "expected a parameter vector",
		},
		{
			name:      "invalid parameter element rejected",
			code:      "defmacro sum [x 1]\n    `(+ ~x 1)",
			startLine: 5,
			wantLine:  5,
			wantCol:   14,
			wantSub:   "expected a symbol in parameter vector",
		},
		{
			name:      "duplicate parameter rejected",
			code:      "defmacro sum [x x]\n    `(+ ~x ~x)",
			startLine: 5,
			wantLine:  5,
			wantCol:   14,
			wantSub:   "duplicate parameter name 'x'",
		},
		{
			name:      "misplaced spread parameter rejected",
			code:      "defmacro sum [..x y]\n    `(+ ~..x ~y)",
			startLine: 5,
			wantLine:  5,
			wantCol:   14,
			wantSub:   "variadic parameter '..' must be the last parameter",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := ast.NewEnvironment()
			mustLoadBuiltins(t, env)
			p := parser.NewParserWithStartLine(tc.code, tc.startLine)
			p.Parse()
			require.Empty(t, p.Errors)

			_, err := Eval(p.Program, env, nil)
			require.Error(t, err)
			ee, ok := err.(*EvalError)
			require.True(t, ok, "expected *EvalError, got %T (%v)", err, err)
			require.NotNil(t, ee.Token)
			assert.Equal(t, tc.wantLine, ee.Token.Line, "error was: %s", err.Error())
			assert.Equal(t, tc.wantCol, ee.Token.Col, "error was: %s", err.Error())
			assert.Contains(t, err.Error(), tc.wantSub)
		})
	}
}

func TestDefMacroValidStillWorks(t *testing.T) {
	env := ast.NewEnvironment()
	mustLoadBuiltins(t, env)
	code := `defmacro sum [x y]
    ` + "`(+ ~x ~y)" + `

sum 1 2`
	val, err := evalTestCode(t, env, nil, code)
	require.NoError(t, err)
	assert.Equal(t, "3", val.String())
}
