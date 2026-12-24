package typechecker_test

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/evaluator"
	"github.com/sero-lang/sero/parser"
	"github.com/sero-lang/sero/typechecker"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func checkWithStartLine(t *testing.T, code string, startLine int) error {
	t.Helper()
	env := ast.NewEnvironment()
	_, err := evaluator.LoadBuiltins(env)
	require.NoError(t, err)

	p := parser.NewParserWithStartLine(code, startLine)
	p.Parse()
	require.Empty(t, p.Errors)

	expanded, err := evaluator.MacroExpand(p.Program, env, nil)
	require.NoError(t, err)

	_, _, err = typechecker.New(evaluator.LoadModule).Check(expanded, typechecker.FromEnv(env))
	return err
}

func TestTypeErrorLocations(t *testing.T) {
	cases := []struct {
		name      string
		code      string
		startLine int
		wantLine  int
		wantCol   int
		wantSub   string
	}{
		{
			name:      "call argument mismatch points to offending arg",
			code:      `1.+ "a"`,
			startLine: 1,
			wantLine:  1,
			wantCol:   5,
			wantSub:   "argument 2: expected Int, got Str",
		},
		{
			name:      "call argument mismatch with startLine offset",
			code:      "def x 1\nx.+ \"bad\"",
			startLine: 10,
			wantLine:  11,
			wantCol:   5,
			wantSub:   "argument 2: expected Int, got Str",
		},
		{
			name:      "indented call argument mismatch points to exact visual col",
			code:      "anno add [Int Int] Int\ndefn add [x y]\n    x.+ \"bad\"",
			startLine: 1,
			wantLine:  3,
			wantCol:   9,
			wantSub:   "argument 2: expected Int, got Str",
		},
		{
			name:      "defn return type mismatch points to final body expression",
			code:      "anno add [Int Int] Int\ndefn add [x y]\n    def z (x.+ y)\n    \"oops\"",
			startLine: 4,
			wantLine:  7,
			wantCol:   5,
			wantSub:   "return type mismatch: expected Int, got Str",
		},
		{
			name:      "defn missing anno points to function name",
			code:      "defn foo [x]\n    x",
			startLine: 3,
			wantLine:  3,
			wantCol:   6,
			wantSub:   "Undeclared function foo",
		},
		{
			name:      "generic call arg mismatch points to offending arg",
			code:      `List.conj (list "a") 1`,
			startLine: 2,
			wantLine:  2,
			wantCol:   22,
			wantSub:   "List.conj: argument 2",
		},
		{
			name:      "type construction mismatch points to bad value",
			code:      "type MyInt Int\nMyInt \"bad\"",
			startLine: 5,
			wantLine:  6,
			wantCol:   7,
			wantSub:   "cannot construct MyInt from Str",
		},
		{
			name: "impl return type mismatch points to method body expression",
			code: `protocol Printable [a]
    anno show [a] Str
impl Printable Int
    defn show [n]
        n.+ 1`,
			startLine: 1,
			wantLine:  5,
			wantCol:   10,
			wantSub:   "impl Printable.show: return type mismatch: expected Str, got Int",
		},
		{
			name: "single-dispatch protocol call without impl points to message name",
			code: `protocol Printable [a]
    anno show [a] Str
impl Printable Int
    defn show [n]
        n.to_str
true.show`,
			startLine: 1,
			wantLine:  6,
			wantCol:   6,
			wantSub:   "does not implement function 'show'",
		},
		{
			name: "protocol non-dispatch arg mismatch points to offending arg",
			code: `protocol Printable [a]
    anno describe [a Str] Str
impl Printable Int
    defn describe [n prefix]
        prefix.concat (n.to_str)
42.describe 99`,
			startLine: 1,
			wantLine:  6,
			wantCol:   13,
			wantSub:   "describe: argument 2: expected Str, got Int",
		},
		{
			name:      "struct missing field points to field name",
			code:      "def u {:name \"alice\"}\n:age u",
			startLine: 1,
			wantLine:  2,
			wantCol:   1,
			wantSub:   "field :age does not exist",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkWithStartLine(t, tc.code, tc.startLine)
			require.Error(t, err)
			te, ok := err.(*typechecker.TypeError)
			require.True(t, ok, "expected *typechecker.TypeError, got %T (%v)", err, err)
			require.NotNil(t, te.Token)
			assert.Equal(t, tc.wantLine, te.Token.Line, "error was: %s", err.Error())
			assert.Equal(t, tc.wantCol, te.Token.Col, "error was: %s", err.Error())
			assert.Contains(t, err.Error(), tc.wantSub)
		})
	}
}
