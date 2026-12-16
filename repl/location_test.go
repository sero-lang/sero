package repl

import (
	"bytes"
	"strings"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFormatLinePromptAndRendererAlignment(t *testing.T) {
	assert.Equal(t, "[1] ", formatLinePrompt(1, 1))
	assert.Equal(t, "[9] ", formatLinePrompt(9, 9))
	assert.Equal(t, "[ 9] ", formatLinePrompt(9, 10))
	assert.Equal(t, "[10] ", formatLinePrompt(10, 10))
	assert.Equal(t, "[ 99] ", formatLinePrompt(99, 101))
	assert.Equal(t, "[100] ", formatLinePrompt(100, 101))

	var out bytes.Buffer
	ren := NewRenderer(&out, func() int { return 80 }, 9)
	buf := NewBuffer()
	buf.SetText("defn inc [x]")
	ren.Render(buf)
	assert.Contains(t, out.String(), "[9] defn inc [x]")
	assert.NotContains(t, out.String(), ">>>")

	// Crossing 9 -> 10 pads line 9 to "[ 9] " so both lines align vertically.
	out.Reset()
	buf.SetText("defn inc [x]\n    + x 1")
	ren.Render(buf)
	assert.Contains(t, out.String(), "[ 9] defn inc [x]\r\n[10]     + x 1")
	assert.NotContains(t, out.String(), "...")

	// Shrinking back to 1 line restores "[9] ".
	out.Reset()
	buf.SetText("defn inc [x]")
	ren.Render(buf)
	assert.Contains(t, out.String(), "[9] defn inc [x]")
}

func TestSessionCumulativeErrorLineAndColumn(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)
	assert.Equal(t, 1, session.NextLine())

	eval := func(code string) string {
		var out bytes.Buffer
		session.EvalInput(code, &out)
		return strings.TrimSpace(out.String())
	}

	// Line 1: anno add
	assert.Equal(t, "(Fn [Int Int] Int)", eval("anno add [Int Int] Int"))
	assert.Equal(t, 2, session.NextLine())

	// Lines 2-3: arg type mismatch on line 3 col 9 (`    x.+ "bad"`)
	errOut := eval("defn add [x y]\n    x.+ \"bad\"")
	assert.Equal(t, "TypeError: 3:9: Int.+: argument 2: expected Int, got Str", errOut)
	assert.Equal(t, 4, session.NextLine())

	// Lines 4-5: return type mismatch on line 5 col 5 (`    "oops"`)
	errOut = eval("defn add [x y]\n    \"oops\"")
	assert.Equal(t, "TypeError: 5:5: defn add: return type mismatch: expected Int, got Str", errOut)
	assert.Equal(t, 6, session.NextLine())

	// Lines 6-7: valid defn
	assert.Equal(t, "<fn add> : (Fn [Int Int] Int)", eval("defn add [x y]\n    x.+ y"))
	assert.Equal(t, 8, session.NextLine())

	// Line 8: call arg mismatch on line 8 col 7 (`add 2 "x"`)
	assert.Equal(t, "TypeError: 8:7: add: argument 2: expected Int, got Str", eval(`add 2 "x"`))
	assert.Equal(t, 9, session.NextLine())

	// Line 9: lexer error preserves cumulative line & exact col (`let s "unclosed`)
	assert.Contains(t, eval(`def s "unclosed`), "Parser error at 9:7: Unterminated string literal")
	assert.Equal(t, 10, session.NextLine())

	// Lines 10-12: recovered runtime panic still advances line counter
	_, err = session.Env.Set("__test_panic", &ast.BuiltIn{
		Token: &tokens.Token{Type: "builtin", Literal: "__test_panic"},
		EvalFn: func(_ *ast.List) (ast.Node, error) {
			panic("synthetic test panic")
		},
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{ast.AIntType},
			ReturnType: ast.AIntType,
		},
	})
	require.NoError(t, err)
	assert.Contains(t, eval("do\n    1.+ 2\n    __test_panic 99"), "Runtime panic:")
	assert.Equal(t, 13, session.NextLine())

	// Line 13: undeclared symbol reports line 13 col 1
	assert.Equal(t, "TypeError: 13:1: Undeclared symbol nope", eval("nope"))
	assert.Equal(t, 14, session.NextLine())

	// Line 14: missing module import reports line 14 col 8
	assert.Contains(t, eval("import non_existent_mod_xyz"), "Eval: 14:8: cannot load module")
	assert.Equal(t, 15, session.NextLine())

	// Lines 15-17: invalid indented defmacro name reports line 16 col 5
	assert.Contains(t, eval("defmacro\n    sum [x y]\n    + x y"), "Eval: 16:5: Expected a symbol for defmacro name")
	assert.Equal(t, 18, session.NextLine())
}

func TestEditorDrawnLinesForBlankEnterAndMultilineCancel(t *testing.T) {
	var renderOut bytes.Buffer

	runEditor := func(keys string, startLine int) (string, int, error) {
		renderOut.Reset()
		ed := &Editor{
			out: &renderOut,
			buf: NewBuffer(),
		}
		kr := NewKeyReader(strings.NewReader(keys))
		ren := NewRenderer(&renderOut, func() int { return 80 }, startLine)
		return ed.readLoop(kr, ren)
	}

	// Blank Enter leaves 1 prompt line on screen.
	code, drawn, err := runEditor("\r", 4)
	require.NoError(t, err)
	assert.Equal(t, "", code)
	assert.Equal(t, 1, drawn)
	assert.Contains(t, renderOut.String(), "[4] ")

	// Multi-line Ctrl+C leaves 2 prompt lines on screen.
	_, drawn, err = runEditor("defn f [x]\r+ x 1\x03", 9)
	assert.ErrorIs(t, err, ErrInterrupted)
	assert.Equal(t, 2, drawn)
	assert.Contains(t, renderOut.String(), "[ 9] defn f [x]\r\n[10]     + x 1")
	assert.True(t, strings.HasSuffix(renderOut.String(), "^C\r\n"))
}

func TestRunNonTTYPipedLineNumbersAcrossBlankLines(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	input := strings.Join([]string{
		"anno add [Int Int] Int", // line 1
		"defn add [x y]",         // line 2
		"    x.+ y",              // line 3
		"",                       // line 4 (blank ends multi-line defn)
		"",                       // line 5 (extra blank)
		`add 2 "bad"`,            // line 6 -> error at 6:7
		"",
	}, "\n")

	var out bytes.Buffer
	runNonTTY(session, strings.NewReader(input), &out)

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	require.Equal(t, 3, len(lines))
	assert.Equal(t, "(Fn [Int Int] Int)", lines[0])
	assert.Equal(t, "<fn add> : (Fn [Int Int] Int)", lines[1])
	assert.Equal(t, "TypeError: 6:7: add: argument 2: expected Int, got Str", lines[2])
}
