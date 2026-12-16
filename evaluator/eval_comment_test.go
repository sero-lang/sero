package evaluator

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEvalComments(t *testing.T) {
	cases := []struct {
		name     string
		code     string
		expected string
	}{
		{
			name: "full-line and trailing comments around a function",
			code: `
; this is a comment
; this is another line
anno greet [Str] Str ; signature
defn greet [name]
    ; body comment
    "Hello ".concat name ; build greeting
; call it
greet "sero"
`,
			expected: "Hello sero",
		},
		{
			name: "column-1 comment inside an indented body",
			code: `
anno add [Int Int] Int
defn add [a b]
; does not end the body
    a.+ b
add 3 4
`,
			expected: "7",
		},
		{
			name: "comment inside a multi-line vector",
			code: `
def xs [1 ; one
    2 ; two
    ]
xs
`,
			expected: "[ 1 2 ]",
		},
		{
			name:     "semicolon inside a string is kept",
			code:     `"a;".concat "b" ; joins`,
			expected: "a;b",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := ast.NewEnvironment()
			mustLoadBuiltins(t, env)
			p := parser.NewParser(tc.code)
			p.Parse()
			require.Empty(t, p.Errors)
			evaluated, err := Eval(p.Program, env, nil)
			require.NoError(t, err)
			assert.Equal(t, tc.expected, evaluated.String())
		})
	}
}
