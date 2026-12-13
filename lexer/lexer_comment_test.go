package lexer

import (
	"testing"

	"github.com/sero-lang/sero/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// lexUntilEOF collects every token before EOF. It fails the test if the lexer
// reports an error or never reaches EOF.
func lexUntilEOF(t *testing.T, input string) []*tokens.Token {
	t.Helper()
	l := NewLexer(input)
	var toks []*tokens.Token
	for i := 0; i < 1000; i++ {
		tok := l.NextToken()
		require.Empty(t, l.Errors())
		require.NotNil(t, tok)
		if tok.Type == tokens.EOF {
			return toks
		}
		toks = append(toks, tok)
	}
	t.Fatalf("lexer did not reach EOF")
	return nil
}

func TestComments(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		expected []*tokens.Token
	}{
		{
			name:  "consecutive full-line comments",
			input: "; this is a comment\n; this is another line\n+ 1 2",
			expected: []*tokens.Token{
				{Type: tokens.SYMBOL, Line: 3, Col: 1, Literal: "+"},
				{Type: tokens.INT, Line: 3, Col: 3, Literal: "1"},
				{Type: tokens.INT, Line: 3, Col: 5, Literal: "2"},
			},
		},
		{
			name:     "comment-only input",
			input:    "; just a comment",
			expected: nil,
		},
		{
			name:  "trailing comment after a complete expression",
			input: "+ 1 2 ; add",
			expected: []*tokens.Token{
				{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "+"},
				{Type: tokens.INT, Line: 1, Col: 3, Literal: "1"},
				{Type: tokens.INT, Line: 1, Col: 5, Literal: "2"},
			},
		},
		{
			name:  "closing paren inside a comment is not lexed",
			input: "(+ 1 2 ; add)",
			expected: []*tokens.Token{
				{Type: tokens.LPAREN, Line: 1, Col: 1, Literal: "("},
				{Type: tokens.SYMBOL, Line: 1, Col: 2, Literal: "+"},
				{Type: tokens.INT, Line: 1, Col: 4, Literal: "1"},
				{Type: tokens.INT, Line: 1, Col: 6, Literal: "2"},
			},
		},
		{
			name:  "comment inside delimiters closed on a later line",
			input: "[1 ; one\n 2 ; two\n]",
			expected: []*tokens.Token{
				{Type: tokens.LBRACKET, Line: 1, Col: 1, Literal: "["},
				{Type: tokens.INT, Line: 1, Col: 2, Literal: "1"},
				{Type: tokens.INT, Line: 2, Col: 2, Literal: "2"},
				{Type: tokens.RBRACKET, Line: 3, Col: 1, Literal: "]"},
			},
		},
		{
			name:  "indented comment-only line emits no INDENT",
			input: "defn f [x]\n    ; body comment\n    + x 1",
			expected: []*tokens.Token{
				{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "defn"},
				{Type: tokens.SYMBOL, Line: 1, Col: 6, Literal: "f"},
				{Type: tokens.LBRACKET, Line: 1, Col: 8, Literal: "["},
				{Type: tokens.SYMBOL, Line: 1, Col: 9, Literal: "x"},
				{Type: tokens.RBRACKET, Line: 1, Col: 10, Literal: "]"},
				{Type: tokens.INDENT, Line: 3, Col: 1, Literal: "    "},
				{Type: tokens.SYMBOL, Line: 3, Col: 5, Literal: "+"},
				{Type: tokens.SYMBOL, Line: 3, Col: 7, Literal: "x"},
				{Type: tokens.INT, Line: 3, Col: 9, Literal: "1"},
			},
		},
		{
			name:  "column-1 comment does not close an indented block",
			input: "defn f [x]\n    + x 1\n; note\n    + x 2",
			expected: []*tokens.Token{
				{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "defn"},
				{Type: tokens.SYMBOL, Line: 1, Col: 6, Literal: "f"},
				{Type: tokens.LBRACKET, Line: 1, Col: 8, Literal: "["},
				{Type: tokens.SYMBOL, Line: 1, Col: 9, Literal: "x"},
				{Type: tokens.RBRACKET, Line: 1, Col: 10, Literal: "]"},
				{Type: tokens.INDENT, Line: 2, Col: 1, Literal: "    "},
				{Type: tokens.SYMBOL, Line: 2, Col: 5, Literal: "+"},
				{Type: tokens.SYMBOL, Line: 2, Col: 7, Literal: "x"},
				{Type: tokens.INT, Line: 2, Col: 9, Literal: "1"},
				{Type: tokens.INDENT, Line: 4, Col: 1, Literal: "    "},
				{Type: tokens.SYMBOL, Line: 4, Col: 5, Literal: "+"},
				{Type: tokens.SYMBOL, Line: 4, Col: 7, Literal: "x"},
				{Type: tokens.INT, Line: 4, Col: 9, Literal: "2"},
			},
		},
		{
			name:  "comment with odd indentation is not an indent error",
			input: "+ 1 2\n  ; odd indent\n+ 3 4",
			expected: []*tokens.Token{
				{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "+"},
				{Type: tokens.INT, Line: 1, Col: 3, Literal: "1"},
				{Type: tokens.INT, Line: 1, Col: 5, Literal: "2"},
				{Type: tokens.SYMBOL, Line: 3, Col: 1, Literal: "+"},
				{Type: tokens.INT, Line: 3, Col: 3, Literal: "3"},
				{Type: tokens.INT, Line: 3, Col: 5, Literal: "4"},
			},
		},
		{
			name:  "comment after a leading-comma continuation",
			input: "+ 1 2\n, 3 ; three",
			expected: []*tokens.Token{
				{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "+"},
				{Type: tokens.INT, Line: 1, Col: 3, Literal: "1"},
				{Type: tokens.INT, Line: 1, Col: 5, Literal: "2"},
				{Type: tokens.INT, Line: 2, Col: 3, Literal: "3"},
			},
		},
		{
			name:  "semicolon inside a string is not a comment",
			input: `str "a;b" ; real comment`,
			expected: []*tokens.Token{
				{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "str"},
				{Type: tokens.STRING, Line: 1, Col: 5, Literal: "a;b"},
			},
		},
		{
			name:  "semicolon terminates a symbol",
			input: "x;y",
			expected: []*tokens.Token{
				{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "x"},
			},
		},
		{
			name:  "triple semicolon and trailing double semicolon are ordinary comments",
			input: ";;; section\nlet x 1 ;; trailing",
			expected: []*tokens.Token{
				{Type: tokens.SYMBOL, Line: 2, Col: 1, Literal: "let"},
				{Type: tokens.SYMBOL, Line: 2, Col: 5, Literal: "x"},
				{Type: tokens.INT, Line: 2, Col: 7, Literal: "1"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, lexUntilEOF(t, tc.input))
		})
	}
}
