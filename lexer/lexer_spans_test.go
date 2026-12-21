package lexer

import (
	"testing"

	"github.com/sero-lang/sero/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewLexerWithFileSpans(t *testing.T) {
	const file = "/proj/app/main.sr"

	t.Run("basic tokens and operators", func(t *testing.T) {
		input := "defn f [..xs]\n    (xs.map :name)\n    true false Nil 'a `~x"
		expected := []*tokens.Token{
			{Type: tokens.SYMBOL, Line: 1, Col: 1, EndLine: 1, EndCol: 5, Literal: "defn", FilePath: file},
			{Type: tokens.SYMBOL, Line: 1, Col: 6, EndLine: 1, EndCol: 7, Literal: "f", FilePath: file},
			{Type: tokens.LBRACKET, Line: 1, Col: 8, EndLine: 1, EndCol: 9, Literal: "[", FilePath: file},
			{Type: tokens.SPREAD, Line: 1, Col: 9, EndLine: 1, EndCol: 11, Literal: "..", FilePath: file},
			{Type: tokens.SYMBOL, Line: 1, Col: 11, EndLine: 1, EndCol: 13, Literal: "xs", FilePath: file},
			{Type: tokens.RBRACKET, Line: 1, Col: 13, EndLine: 1, EndCol: 14, Literal: "]", FilePath: file},
			{Type: tokens.INDENT, Line: 2, Col: 1, EndLine: 2, EndCol: 5, Literal: "    ", FilePath: file},
			{Type: tokens.LPAREN, Line: 2, Col: 5, EndLine: 2, EndCol: 6, Literal: "(", FilePath: file},
			{Type: tokens.SYMBOL, Line: 2, Col: 6, EndLine: 2, EndCol: 8, Literal: "xs", FilePath: file},
			{Type: tokens.DOT, Line: 2, Col: 8, EndLine: 2, EndCol: 9, Literal: ".", FilePath: file},
			{Type: tokens.SYMBOL, Line: 2, Col: 9, EndLine: 2, EndCol: 12, Literal: "map", FilePath: file},
			{Type: tokens.KEYWORD, Line: 2, Col: 13, EndLine: 2, EndCol: 18, Literal: ":name", FilePath: file},
			{Type: tokens.RPAREN, Line: 2, Col: 18, EndLine: 2, EndCol: 19, Literal: ")", FilePath: file},
			{Type: tokens.INDENT, Line: 3, Col: 1, EndLine: 3, EndCol: 5, Literal: "    ", FilePath: file},
			{Type: tokens.TRUE, Line: 3, Col: 5, EndLine: 3, EndCol: 9, Literal: "true", FilePath: file},
			{Type: tokens.FALSE, Line: 3, Col: 10, EndLine: 3, EndCol: 15, Literal: "false", FilePath: file},
			{Type: tokens.NIL, Line: 3, Col: 16, EndLine: 3, EndCol: 19, Literal: "Nil", FilePath: file},
			{Type: tokens.QUOTE, Line: 3, Col: 20, EndLine: 3, EndCol: 21, Literal: "'", FilePath: file},
			{Type: tokens.SYMBOL, Line: 3, Col: 21, EndLine: 3, EndCol: 22, Literal: "a", FilePath: file},
			{Type: tokens.BACKQUOTE, Line: 3, Col: 23, EndLine: 3, EndCol: 24, Literal: "`", FilePath: file},
			{Type: tokens.TILD, Line: 3, Col: 24, EndLine: 3, EndCol: 25, Literal: "~", FilePath: file},
			{Type: tokens.SYMBOL, Line: 3, Col: 25, EndLine: 3, EndCol: 26, Literal: "x", FilePath: file},
			{Type: tokens.EOF, Line: 4, Col: 0, EndLine: 4, EndCol: 0, Literal: "EOF", FilePath: file},
		}

		l := NewLexerWithFile(input, file, 1)
		for _, want := range expected {
			assert.Equal(t, want, l.NextToken())
		}
		assert.Empty(t, l.Errors())
	})

	t.Run("decoded literals keep raw source spans", func(t *testing.T) {
		// Digit-grouped int/float, escaped string, multi-line string.
		input := "1,000 -1,234.5e2 \"a\\n\\\"b\\\"\" \"line1\nline2\""
		l := NewLexerWithFile(input, file, 1)

		tokInt := l.NextToken()
		assert.Equal(t, &tokens.Token{
			Type: tokens.INT, Line: 1, Col: 1, EndLine: 1, EndCol: 6, Literal: "1000", FilePath: file,
		}, tokInt)

		tokFloat := l.NextToken()
		assert.Equal(t, &tokens.Token{
			Type: tokens.FLOAT, Line: 1, Col: 7, EndLine: 1, EndCol: 17, Literal: "-1234.5e2", FilePath: file,
		}, tokFloat)

		tokEsc := l.NextToken()
		assert.Equal(t, &tokens.Token{
			Type: tokens.STRING, Line: 1, Col: 18, EndLine: 1, EndCol: 28, Literal: "a\n\"b\"", FilePath: file,
		}, tokEsc)

		tokML := l.NextToken()
		assert.Equal(t, &tokens.Token{
			Type: tokens.STRING, Line: 1, Col: 29, EndLine: 2, EndCol: 7, Literal: "line1\nline2", FilePath: file,
		}, tokML)
		assert.Empty(t, l.Errors())
	})

	t.Run("multi-line doc comment span", func(t *testing.T) {
		input := ";; first line\n;;\n;; third\ndef x 1"
		l := NewLexerWithFile(input, file, 1)

		docTok := l.NextToken()
		assert.Equal(t, &tokens.Token{
			Type:     tokens.DOC_COMMENT,
			Line:     1,
			Col:      1,
			EndLine:  3,
			EndCol:   9,
			Literal:  "first line\n\nthird",
			FilePath: file,
		}, docTok)

		defTok := l.NextToken()
		assert.Equal(t, &tokens.Token{
			Type: tokens.SYMBOL, Line: 4, Col: 1, EndLine: 4, EndCol: 4, Literal: "def", FilePath: file,
		}, defTok)
		assert.Empty(t, l.Errors())
	})

	t.Run("default NewLexer leaves EndLine and EndCol unset", func(t *testing.T) {
		l := NewLexer("def x 1,000")
		tok := l.NextToken()
		require.NotNil(t, tok)
		assert.Equal(t, 0, tok.EndLine)
		assert.Equal(t, 0, tok.EndCol)
		assert.Equal(t, "", tok.FilePath)
	})
}

func TestTokenizeWithTrivia(t *testing.T) {
	const file = "script.sr"
	input := "#!/usr/bin/env sero\n; top comment\n;; doc line\ndefn f [x] ; trailing\n    ; indented comment\n    ;;; triple\n    (+ x 1 ;; inside parens\n    )"

	toks, errs := TokenizeWithTrivia(input, file)
	require.Empty(t, errs)

	var got []tokens.Token
	for _, tok := range toks {
		got = append(got, *tok)
	}

	expected := []tokens.Token{
		{Type: tokens.SHEBANG, Line: 1, Col: 1, EndLine: 1, EndCol: 20, Literal: "#!/usr/bin/env sero", FilePath: file},
		{Type: tokens.COMMENT, Line: 2, Col: 1, EndLine: 2, EndCol: 14, Literal: "; top comment", FilePath: file},
		{Type: tokens.DOC_COMMENT, Line: 3, Col: 1, EndLine: 3, EndCol: 12, Literal: "doc line", FilePath: file},
		{Type: tokens.SYMBOL, Line: 4, Col: 1, EndLine: 4, EndCol: 5, Literal: "defn", FilePath: file},
		{Type: tokens.SYMBOL, Line: 4, Col: 6, EndLine: 4, EndCol: 7, Literal: "f", FilePath: file},
		{Type: tokens.LBRACKET, Line: 4, Col: 8, EndLine: 4, EndCol: 9, Literal: "[", FilePath: file},
		{Type: tokens.SYMBOL, Line: 4, Col: 9, EndLine: 4, EndCol: 10, Literal: "x", FilePath: file},
		{Type: tokens.RBRACKET, Line: 4, Col: 10, EndLine: 4, EndCol: 11, Literal: "]", FilePath: file},
		{Type: tokens.COMMENT, Line: 4, Col: 12, EndLine: 4, EndCol: 22, Literal: "; trailing", FilePath: file},
		{Type: tokens.COMMENT, Line: 5, Col: 5, EndLine: 5, EndCol: 23, Literal: "; indented comment", FilePath: file},
		{Type: tokens.COMMENT, Line: 6, Col: 5, EndLine: 6, EndCol: 15, Literal: ";;; triple", FilePath: file},
		{Type: tokens.INDENT, Line: 7, Col: 1, EndLine: 7, EndCol: 5, Literal: "    ", FilePath: file},
		{Type: tokens.LPAREN, Line: 7, Col: 5, EndLine: 7, EndCol: 6, Literal: "(", FilePath: file},
		{Type: tokens.SYMBOL, Line: 7, Col: 6, EndLine: 7, EndCol: 7, Literal: "+", FilePath: file},
		{Type: tokens.SYMBOL, Line: 7, Col: 8, EndLine: 7, EndCol: 9, Literal: "x", FilePath: file},
		{Type: tokens.INT, Line: 7, Col: 10, EndLine: 7, EndCol: 11, Literal: "1", FilePath: file},
		{Type: tokens.COMMENT, Line: 7, Col: 12, EndLine: 7, EndCol: 28, Literal: ";; inside parens", FilePath: file},
		{Type: tokens.RPAREN, Line: 8, Col: 5, EndLine: 8, EndCol: 6, Literal: ")", FilePath: file},
	}
	assert.Equal(t, expected, got)

	// Plain Tokenize omits SHEBANG and COMMENT trivia.
	plainToks, plainErrs := Tokenize(input, file)
	require.Empty(t, plainErrs)
	for _, tok := range plainToks {
		assert.NotEqual(t, tokens.COMMENT, tok.Type)
		assert.NotEqual(t, tokens.SHEBANG, tok.Type)
		assert.NotEqual(t, tokens.EOF, tok.Type)
	}
}

func TestTokenizeRecoversAfterErrors(t *testing.T) {
	input := "defn f [u]\n    u.\n    \t42\n    99"
	toks, errs := Tokenize(input, "bad.sr")
	require.Len(t, errs, 2)
	assert.Contains(t, errs[0].Error, "Expected .")
	assert.Contains(t, errs[1].Error, "Tabs are not allowed")

	// Tokens after the errors are still produced.
	var literals []string
	for _, tok := range toks {
		if tok.Type != tokens.INDENT {
			literals = append(literals, tok.Literal)
		}
	}
	assert.Equal(t, []string{"defn", "f", "[", "u", "]", "u", "42", "99"}, literals)
}
