package lexer

import (
	"testing"

	"github.com/sero-lang/sero/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStringEscapes(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{name: "newline", input: `"a\nb"`, want: "a\nb"},
		{name: "tab", input: `"a\tb"`, want: "a\tb"},
		{name: "carriage return", input: `"a\rb"`, want: "a\rb"},
		{name: "double quote", input: `"say \"hi\""`, want: `say "hi"`},
		{name: "backslash", input: `"a\\b"`, want: `a\b`},
		{name: "combined escapes", input: `"line1\n\t\"ok\"\\end\r\n"`, want: "line1\n\t\"ok\"\\end\r\n"},
		{name: "empty string", input: `""`, want: ""},
		{name: "raw multiline string still works", input: "\"a\nb\"", want: "a\nb"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l := NewLexer(tc.input)
			tok := l.NextToken()
			require.Empty(t, l.Errors())
			require.NotNil(t, tok)
			assert.Equal(t, tokens.STRING, tok.Type)
			assert.Equal(t, tc.want, tok.Literal)
		})
	}
}

func TestStringEscapePositions(t *testing.T) {
	l := NewLexer(`let s "a\n\"b\"" 42`)
	assert.Equal(t, &tokens.Token{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "let"}, l.NextToken())
	assert.Equal(t, &tokens.Token{Type: tokens.SYMBOL, Line: 1, Col: 5, Literal: "s"}, l.NextToken())
	assert.Equal(t, &tokens.Token{Type: tokens.STRING, Line: 1, Col: 7, Literal: "a\n\"b\""}, l.NextToken())
	assert.Equal(t, &tokens.Token{Type: tokens.INT, Line: 1, Col: 18, Literal: "42"}, l.NextToken())
	assert.Empty(t, l.Errors())
}

func TestStringEscapeErrors(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		wantSub  string
		wantLine int
		wantCol  int
	}{
		{name: "unknown escape", input: `let s "bad\q"`, wantSub: `Invalid escape sequence '\q'`, wantLine: 1, wantCol: 11},
		{name: "unterminated after backslash at EOF", input: `let s "abc\`, wantSub: "Unterminated string literal", wantLine: 1, wantCol: 7},
		{name: "unterminated after escaped quote", input: `let s "abc\"`, wantSub: "Unterminated string literal", wantLine: 1, wantCol: 7},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l := NewLexer(tc.input)
			for {
				tok := l.NextToken()
				if tok == nil || tok.Type == tokens.EOF {
					break
				}
			}
			require.NotEmpty(t, l.Errors())
			assert.Contains(t, l.Errors()[0].Error, tc.wantSub)
			assert.Equal(t, tc.wantLine, l.Errors()[0].Line)
			assert.Equal(t, tc.wantCol, l.Errors()[0].Col)
		})
	}
}

func TestSymbolAndKeywordValidators(t *testing.T) {
	assert.True(t, IsValidSymbol("foo"))
	assert.True(t, IsValidSymbol("DeployArgs"))
	assert.True(t, IsValidSymbol("--dry-run"))
	assert.True(t, IsValidSymbol("empty?"))
	assert.False(t, IsValidSymbol(""))
	assert.False(t, IsValidSymbol("123"))
	assert.False(t, IsValidSymbol("1foo"))
	assert.True(t, IsValidSymbol("unit"))
	assert.True(t, IsValidSymbol("nil"))
	assert.False(t, IsValidSymbol("Nil"))
	assert.False(t, IsValidSymbol("true"))
	assert.False(t, IsValidSymbol("false"))
	assert.False(t, IsValidSymbol("a b"))
	assert.False(t, IsValidSymbol("a.b"))
	assert.False(t, IsValidSymbol(":a"))
	assert.False(t, IsValidSymbol("a;b"))

	assert.True(t, IsValidKeywordName("port"))
	assert.True(t, IsValidKeywordName("dry_run"))
	assert.True(t, IsValidKeywordName("true"))
	assert.True(t, IsValidKeywordName("0"))
	assert.False(t, IsValidKeywordName(""))
	assert.False(t, IsValidKeywordName("a b"))
	assert.False(t, IsValidKeywordName(":port"))
}
