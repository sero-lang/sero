package repl

import (
	"bytes"
	"strings"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestREPLDocAcrossPromptsAndRedefinition(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	var out bytes.Buffer

	// Prompt 1: standalone doc comment stays pending
	session.EvalInput(";; Adds two integers.", &out)
	assert.Contains(t, out.String(), "Nil")
	require.NotNil(t, session.Env.PendingDoc())
	assert.Equal(t, "Adds two integers.", session.Env.PendingDoc().Text)

	// Prompt 2: anno passes pending doc through
	out.Reset()
	session.EvalInput("anno add [Int Int] Int", &out)
	assert.NotContains(t, out.String(), "Error")
	require.NotNil(t, session.Env.PendingDoc())
	assert.Equal(t, "add", session.Env.PendingDoc().TargetAnno)

	// Prompt 3: defn consumes pending doc
	out.Reset()
	session.EvalInput("defn add [x y]\n    + x y", &out)
	assert.NotContains(t, out.String(), "Error")
	assert.Nil(t, session.Env.PendingDoc())

	fnNode, ok := session.Env.Get("add")
	require.True(t, ok)
	assert.Equal(t, "Adds two integers.", fnNode.(*ast.Fn).Doc)

	// Redefining add without a new doc comment does not inherit the old doc
	out.Reset()
	session.EvalInput("defn add [x y]\n    + x (+ y 1)", &out)
	assert.NotContains(t, out.String(), "Error")
	fnNode, ok = session.Env.Get("add")
	require.True(t, ok)
	assert.Equal(t, "", fnNode.(*ast.Fn).Doc)

	// Redefining let clears old binding doc unless a new doc is provided
	out.Reset()
	session.EvalInput(";; First doc.\nlet x 1", &out)
	assert.NotContains(t, out.String(), "Error")
	doc, hasDoc := session.Env.GetBindingDoc("x")
	assert.True(t, hasDoc)
	assert.Equal(t, "First doc.", doc)

	out.Reset()
	session.EvalInput("let x 2", &out)
	assert.NotContains(t, out.String(), "Error")
	_, hasDoc = session.Env.GetBindingDoc("x")
	assert.False(t, hasDoc)

	// Failed non-declaration prompt after standalone doc rolls back cleanly without losing pending doc
	out.Reset()
	session.EvalInput(";; Next constant.", &out)
	require.NotNil(t, session.Env.PendingDoc())

	out.Reset()
	session.EvalInput("+ 1 2", &out)
	assert.Contains(t, out.String(), "TypeError")
	require.NotNil(t, session.Env.PendingDoc())
	assert.Equal(t, "Next constant.", session.Env.PendingDoc().Text)

	out.Reset()
	session.EvalInput("let y 99", &out)
	assert.NotContains(t, out.String(), "Error")
	assert.Nil(t, session.Env.PendingDoc())
	doc, hasDoc = session.Env.GetBindingDoc("y")
	assert.True(t, hasDoc)
	assert.Equal(t, "Next constant.", doc)
}

func TestREPLNonTTYMultiLineDocBlock(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	input := ";; Line 1.\n;; Line 2.\nanno inc [Int] Int\ndefn inc [x]\n    + x 1\n\ninc 41\n"
	var out bytes.Buffer
	runNonTTY(session, strings.NewReader(input), &out)

	assert.NotContains(t, out.String(), "Error")
	assert.Contains(t, out.String(), "42 : Int")

	fnNode, ok := session.Env.Get("inc")
	require.True(t, ok)
	assert.Equal(t, "Line 1.\nLine 2.", fnNode.(*ast.Fn).Doc)
}

func TestREPLIndentDocCommentHelpers(t *testing.T) {
	assert.True(t, isDocCommentLine([]rune(";; hello")))
	assert.True(t, isDocCommentLine([]rune("    ;; indented")))
	assert.True(t, isDocCommentLine([]rune(";;")))
	assert.False(t, isDocCommentLine([]rune("; ordinary")))
	assert.False(t, isDocCommentLine([]rune(";;; banner")))
	assert.False(t, isDocCommentLine([]rune("let x 1 ;; trailing")))

	// Single-line `;;` stays open at indent 0 so multiline doc + declaration can be typed together
	lines := [][]rune{[]rune(";; doc line")}
	assert.False(t, ShouldSubmit(lines, 0, len(lines[0])))
	assert.Equal(t, 0, NextLineIndent(lines, 0))

	// Blank second line submits standalone `;;`
	lines2 := [][]rune{[]rune(";; doc line"), []rune("")}
	assert.True(t, ShouldSubmit(lines2, 1, 0))

	// Ordinary `;` and `;;;` still submit immediately on line 1
	assert.True(t, ShouldSubmit([][]rune{[]rune("; comment")}, 0, 9))
	assert.True(t, ShouldSubmit([][]rune{[]rune(";;; banner")}, 0, 10))
}
