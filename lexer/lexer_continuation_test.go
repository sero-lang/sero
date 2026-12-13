package lexer

import (
	"testing"

	"github.com/sero-lang/sero/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func collectTokens(t *testing.T, input string) ([]*tokens.Token, []*LexerError) {
	t.Helper()
	l := NewLexer(input)
	var got []*tokens.Token
	for {
		tok := l.NextToken()
		if tok == nil {
			break
		}
		if tok.Type == tokens.EOF {
			break
		}
		got = append(got, tok)
	}
	return got, l.Errors()
}

func TestLexerContinuation(t *testing.T) {
	t.Run("aligned union continuation emits no INDENT for comma lines", func(t *testing.T) {
		input := "type Atom\n    Union Int\n               , Str\n               , Bool\n               , Keyword"
		expected := []*tokens.Token{
			{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "type"},
			{Type: tokens.SYMBOL, Line: 1, Col: 6, Literal: "Atom"},
			{Type: tokens.INDENT, Line: 2, Col: 1, Literal: "    "},
			{Type: tokens.SYMBOL, Line: 2, Col: 5, Literal: "Union"},
			{Type: tokens.SYMBOL, Line: 2, Col: 11, Literal: "Int"},
			{Type: tokens.SYMBOL, Line: 3, Col: 18, Literal: "Str"},
			{Type: tokens.SYMBOL, Line: 4, Col: 18, Literal: "Bool"},
			{Type: tokens.SYMBOL, Line: 5, Col: 18, Literal: "Keyword"},
		}
		got, errs := collectTokens(t, input)
		require.Empty(t, errs)
		assert.Equal(t, expected, got)
	})

	t.Run("lenient indentation allows col-1, same-indent, and dedented continuations", func(t *testing.T) {
		input := "defn f [x]\n    let y 1\n        foo\n    , bar\n, baz"
		expected := []*tokens.Token{
			{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "defn"},
			{Type: tokens.SYMBOL, Line: 1, Col: 6, Literal: "f"},
			{Type: tokens.LBRACKET, Line: 1, Col: 8, Literal: "["},
			{Type: tokens.SYMBOL, Line: 1, Col: 9, Literal: "x"},
			{Type: tokens.RBRACKET, Line: 1, Col: 10, Literal: "]"},
			{Type: tokens.INDENT, Line: 2, Col: 1, Literal: "    "},
			{Type: tokens.SYMBOL, Line: 2, Col: 5, Literal: "let"},
			{Type: tokens.SYMBOL, Line: 2, Col: 9, Literal: "y"},
			{Type: tokens.INT, Line: 2, Col: 11, Literal: "1"},
			{Type: tokens.INDENT, Line: 3, Col: 1, Literal: "        "},
			{Type: tokens.SYMBOL, Line: 3, Col: 9, Literal: "foo"},
			{Type: tokens.SYMBOL, Line: 4, Col: 7, Literal: "bar"},
			{Type: tokens.SYMBOL, Line: 5, Col: 3, Literal: "baz"},
		}
		got, errs := collectTokens(t, input)
		require.Empty(t, errs)
		assert.Equal(t, expected, got)
	})

	t.Run("blank lines and commented-out comma lines before continuation", func(t *testing.T) {
		input := "type Atom\n    Union Int\n\n    ; , Str\n    , Bool"
		expected := []*tokens.Token{
			{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "type"},
			{Type: tokens.SYMBOL, Line: 1, Col: 6, Literal: "Atom"},
			{Type: tokens.INDENT, Line: 2, Col: 1, Literal: "    "},
			{Type: tokens.SYMBOL, Line: 2, Col: 5, Literal: "Union"},
			{Type: tokens.SYMBOL, Line: 2, Col: 11, Literal: "Int"},
			{Type: tokens.SYMBOL, Line: 5, Col: 7, Literal: "Bool"},
		}
		got, errs := collectTokens(t, input)
		require.Empty(t, errs)
		assert.Equal(t, expected, got)
	})

	t.Run("trailing comma does not continue the next indented line", func(t *testing.T) {
		input := "+ 1 2,\n    3"
		expected := []*tokens.Token{
			{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "+"},
			{Type: tokens.INT, Line: 1, Col: 3, Literal: "1"},
			{Type: tokens.INT, Line: 1, Col: 5, Literal: "2"},
			{Type: tokens.INDENT, Line: 2, Col: 1, Literal: "    "},
			{Type: tokens.INT, Line: 2, Col: 5, Literal: "3"},
		}
		got, errs := collectTokens(t, input)
		require.Empty(t, errs)
		assert.Equal(t, expected, got)
	})

	t.Run("leading comma without a previous line errors", func(t *testing.T) {
		cases := []struct {
			name    string
			input   string
			wantRow int
			wantCol int
		}{
			{"column 1", ", 1 2", 1, 1},
			{"indented", "    , 1 2", 1, 5},
			{"after leading comment and blank line", "; header\n\n  , 1 2", 3, 3},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				l := NewLexer(tc.input)
				tok := l.NextToken()
				assert.Nil(t, tok)
				require.Len(t, l.Errors(), 1)
				assert.Equal(t, tc.wantRow, l.Errors()[0].Line)
				assert.Equal(t, tc.wantCol, l.Errors()[0].Col)
				assert.Equal(t, "Line continuation ',' has no previous line to continue.", l.Errors()[0].Error)
			})
		}
	})
}

func TestLexerCommaDigitGrouping(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		expected []*tokens.Token
	}{
		{
			name:  "thousands separators",
			input: "+ 1,000 1,000,000",
			expected: []*tokens.Token{
				{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "+"},
				{Type: tokens.INT, Line: 1, Col: 3, Literal: "1000"},
				{Type: tokens.INT, Line: 1, Col: 9, Literal: "1000000"},
			},
		},
		{
			name:  "no space after comma groups digits in vector",
			input: "[1,2,3]",
			expected: []*tokens.Token{
				{Type: tokens.LBRACKET, Line: 1, Col: 1, Literal: "["},
				{Type: tokens.INT, Line: 1, Col: 2, Literal: "123"},
				{Type: tokens.RBRACKET, Line: 1, Col: 7, Literal: "]"},
			},
		},
		{
			name:  "space after comma separates vector items",
			input: "[1, 2, 3]",
			expected: []*tokens.Token{
				{Type: tokens.LBRACKET, Line: 1, Col: 1, Literal: "["},
				{Type: tokens.INT, Line: 1, Col: 2, Literal: "1"},
				{Type: tokens.INT, Line: 1, Col: 5, Literal: "2"},
				{Type: tokens.INT, Line: 1, Col: 8, Literal: "3"},
				{Type: tokens.RBRACKET, Line: 1, Col: 9, Literal: "]"},
			},
		},
		{
			name:  "grouped numbers separated by comma-space and trailing comma",
			input: "[1,000, 2,000,]",
			expected: []*tokens.Token{
				{Type: tokens.LBRACKET, Line: 1, Col: 1, Literal: "["},
				{Type: tokens.INT, Line: 1, Col: 2, Literal: "1000"},
				{Type: tokens.INT, Line: 1, Col: 9, Literal: "2000"},
				{Type: tokens.RBRACKET, Line: 1, Col: 15, Literal: "]"},
			},
		},
		{
			name:  "newline before leading comma without space stays two tokens",
			input: "1\n,2",
			expected: []*tokens.Token{
				{Type: tokens.INT, Line: 1, Col: 1, Literal: "1"},
				{Type: tokens.INT, Line: 2, Col: 2, Literal: "2"},
			},
		},
		{
			name:  "double comma splits into two numbers",
			input: "1,,000",
			expected: []*tokens.Token{
				{Type: tokens.INT, Line: 1, Col: 1, Literal: "1"},
				{Type: tokens.INT, Line: 1, Col: 4, Literal: "000"},
			},
		},
		{
			name:  "grouped integer as dot receiver",
			input: "1,000.show",
			expected: []*tokens.Token{
				{Type: tokens.INT, Line: 1, Col: 1, Literal: "1000"},
				{Type: tokens.DOT, Line: 1, Col: 6, Literal: "."},
				{Type: tokens.SYMBOL, Line: 1, Col: 7, Literal: "show"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, errs := collectTokens(t, tc.input)
			require.Empty(t, errs)
			assert.Equal(t, tc.expected, got)
		})
	}
}
