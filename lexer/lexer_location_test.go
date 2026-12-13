package lexer

import (
	"testing"

	"github.com/sero-lang/sero/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLexerStartLine(t *testing.T) {
	input := "defn add [x y]\n    + x \"bad\""
	expected := []*tokens.Token{
		{Type: tokens.SYMBOL, Line: 5, Col: 1, Literal: "defn"},
		{Type: tokens.SYMBOL, Line: 5, Col: 6, Literal: "add"},
		{Type: tokens.LBRACKET, Line: 5, Col: 10, Literal: "["},
		{Type: tokens.SYMBOL, Line: 5, Col: 11, Literal: "x"},
		{Type: tokens.SYMBOL, Line: 5, Col: 13, Literal: "y"},
		{Type: tokens.RBRACKET, Line: 5, Col: 14, Literal: "]"},
		{Type: tokens.INDENT, Line: 6, Col: 1, Literal: "    "},
		{Type: tokens.SYMBOL, Line: 6, Col: 5, Literal: "+"},
		{Type: tokens.SYMBOL, Line: 6, Col: 7, Literal: "x"},
		{Type: tokens.STRING, Line: 6, Col: 9, Literal: "bad"},
		{Type: tokens.EOF, Line: 7, Col: 0, Literal: "EOF"},
	}

	l := NewLexerWithStartLine(input, 5)
	for _, want := range expected {
		assert.Equal(t, want, l.NextToken())
	}
	assert.Empty(t, l.Errors())

	// Non-positive start line clamps to 1.
	lClamp := NewLexerWithStartLine("+ 1 2", 0)
	tok := lClamp.NextToken()
	require.NotNil(t, tok)
	assert.Equal(t, 1, tok.Line)
	assert.Equal(t, 1, tok.Col)
}

func TestLexerFourSpaceIndentContinuationAndDelimiters(t *testing.T) {
	t.Run("comma continuation", func(t *testing.T) {
		input := "+ 1 2\n  , 3 4\n, 5"
		expected := []*tokens.Token{
			{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "+"},
			{Type: tokens.INT, Line: 1, Col: 3, Literal: "1"},
			{Type: tokens.INT, Line: 1, Col: 5, Literal: "2"},
			{Type: tokens.INT, Line: 2, Col: 5, Literal: "3"},
			{Type: tokens.INT, Line: 2, Col: 7, Literal: "4"},
			{Type: tokens.INT, Line: 3, Col: 3, Literal: "5"},
			{Type: tokens.EOF, Line: 4, Col: 0, Literal: "EOF"},
		}
		l := NewLexer(input)
		for _, want := range expected {
			assert.Equal(t, want, l.NextToken())
		}
		assert.Empty(t, l.Errors())
	})

	t.Run("arbitrary spaces inside delimiters", func(t *testing.T) {
		input := "let x (+ 1\n  2\n     3)\nlet y [\n  1\n  2\n]"
		expected := []*tokens.Token{
			{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "let"},
			{Type: tokens.SYMBOL, Line: 1, Col: 5, Literal: "x"},
			{Type: tokens.LPAREN, Line: 1, Col: 7, Literal: "("},
			{Type: tokens.SYMBOL, Line: 1, Col: 8, Literal: "+"},
			{Type: tokens.INT, Line: 1, Col: 10, Literal: "1"},
			{Type: tokens.INT, Line: 2, Col: 3, Literal: "2"},
			{Type: tokens.INT, Line: 3, Col: 6, Literal: "3"},
			{Type: tokens.RPAREN, Line: 3, Col: 7, Literal: ")"},
			{Type: tokens.SYMBOL, Line: 4, Col: 1, Literal: "let"},
			{Type: tokens.SYMBOL, Line: 4, Col: 5, Literal: "y"},
			{Type: tokens.LBRACKET, Line: 4, Col: 7, Literal: "["},
			{Type: tokens.INT, Line: 5, Col: 3, Literal: "1"},
			{Type: tokens.INT, Line: 6, Col: 3, Literal: "2"},
			{Type: tokens.RBRACKET, Line: 7, Col: 1, Literal: "]"},
			{Type: tokens.EOF, Line: 8, Col: 0, Literal: "EOF"},
		}
		l := NewLexer(input)
		for _, want := range expected {
			assert.Equal(t, want, l.NextToken())
		}
		assert.Empty(t, l.Errors())
	})

	t.Run("tabs allowed inside string literals", func(t *testing.T) {
		l := NewLexer("let s \"a\tb\"")
		assert.Equal(t, &tokens.Token{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "let"}, l.NextToken())
		assert.Equal(t, &tokens.Token{Type: tokens.SYMBOL, Line: 1, Col: 5, Literal: "s"}, l.NextToken())
		assert.Equal(t, &tokens.Token{Type: tokens.STRING, Line: 1, Col: 7, Literal: "a\tb"}, l.NextToken())
		assert.Empty(t, l.Errors())
	})
}

func TestLexerErrorLocations(t *testing.T) {
	cases := []struct {
		name      string
		input     string
		startLine int
		wantLine  int
		wantCol   int
		wantSub   string
	}{
		{
			name:      "unterminated string points to opening quote",
			input:     `let s "unclosed`,
			startLine: 4,
			wantLine:  4,
			wantCol:   7,
			wantSub:   "Unterminated string",
		},
		{
			name:      "stray dot points to dot",
			input:     "let x .",
			startLine: 3,
			wantLine:  3,
			wantCol:   7,
			wantSub:   "Expected .",
		},
		{
			name:      "leading tab rejected at col 1",
			input:     "do\n\t+ 1 2",
			startLine: 10,
			wantLine:  11,
			wantCol:   1,
			wantSub:   "Tabs are not allowed",
		},
		{
			name:      "mid-line tab rejected at exact col",
			input:     "let x \t1",
			startLine: 2,
			wantLine:  2,
			wantCol:   7,
			wantSub:   "Tabs are not allowed",
		},
		{
			name:      "mixed spaces and tab rejected at tab col",
			input:     "do\n  \t+ 1 2",
			startLine: 5,
			wantLine:  6,
			wantCol:   3,
			wantSub:   "Tabs are not allowed",
		},
		{
			name:      "non-multiple of 4 spaces rejected",
			input:     "do\n  + 1 2",
			startLine: 7,
			wantLine:  8,
			wantCol:   1,
			wantSub:   "multiple of 4 spaces",
		},
		{
			name:      "indent jump by two levels rejected",
			input:     "do\n        + 1 2",
			startLine: 7,
			wantLine:  8,
			wantCol:   1,
			wantSub:   "Invalid increase in indent",
		},
		{
			name:      "indent level resets at col 1 so subsequent jump is caught",
			input:     "defn f [x]\n    + x 1\ndefn g [x]\n        + x 1",
			startLine: 1,
			wantLine:  4,
			wantCol:   1,
			wantSub:   "Invalid increase in indent",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l := NewLexerWithStartLine(tc.input, tc.startLine)
			for {
				tok := l.NextToken()
				if tok == nil || tok.Type == tokens.EOF {
					break
				}
			}
			require.NotEmpty(t, l.Errors())
			got := l.Errors()[0]
			assert.Equal(t, tc.wantLine, got.Line)
			assert.Equal(t, tc.wantCol, got.Col)
			assert.Contains(t, got.Error, tc.wantSub)
		})
	}
}
