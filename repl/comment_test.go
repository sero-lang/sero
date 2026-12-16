package repl

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStripComment(t *testing.T) {
	assert.Equal(t, "+ 1 2 ", string(stripComment([]rune("+ 1 2 ; add"))))
	assert.Equal(t, `str "a;b" `, string(stripComment([]rune(`str "a;b" ; c`))))
	assert.Equal(t, "", string(stripComment([]rune("; only"))))
	assert.True(t, isBlankOrCommentLine([]rune("    ; indented comment")))
	assert.False(t, isBlankOrCommentLine([]rune("x ; c")))
}

func TestShouldSubmitWithComments(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		submit bool
	}{
		{"comment-only line", "; just a note", true},
		{"trailing comment after expression", "+ 1 2 ; add", true},
		{"closing paren inside comment keeps paren open", "(+ 1 2 ; add)", false},
		{"opening delimiters inside comment are ignored", "+ 1 2 ; ( [ {", true},
		{"quote inside comment does not open a string", `+ 1 2 ; "`, true},
		{"defn header with trailing comment opens a block", "defn add [x y] ; adds", false},
		{"block keyword inside comment is ignored", "; defn add [x y]", true},
		{"paren closed on the next line", "(+ 1 2 ; add\n)", true},
		{"comment line inside block does not submit", "defn add [x y]\n    ; comment", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lines := toRuneLines(tc.input)
			row := len(lines) - 1
			assert.Equal(t, tc.submit, ShouldSubmit(lines, row, len(lines[row])))
		})
	}
}

func TestNextLineIndentWithComments(t *testing.T) {
	assert.Equal(t, 1, NextLineIndent(toRuneLines("defn add [x y] ; adds"), 0))
	assert.Equal(t, 0, NextLineIndent(toRuneLines("+ 1 2 ; {"), 0))
	assert.Equal(t, 1, NextLineIndent(toRuneLines("defn add [x y]\n    ; comment"), 1))
}

func TestSessionCommentOnlyInputPrintsNothing(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	var out bytes.Buffer
	session.EvalInput("; just a comment", &out)
	assert.Equal(t, "", out.String())

	out.Reset()
	session.EvalInput("1.+ 2 ; add", &out)
	assert.Contains(t, out.String(), "3")

	out.Reset()
	session.EvalInput("(1.+ 2 ; add)", &out)
	assert.Contains(t, out.String(), "Expected )")
}
