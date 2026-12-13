package lexer

import (
	"testing"

	"github.com/sero-lang/sero/tokens"
	"github.com/stretchr/testify/assert"
)

func TestNextTokenSimple(t *testing.T) {
	input := "+ 1 2"
	expected := []*tokens.Token{
		{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "+"},
		{Type: tokens.INT, Line: 1, Col: 3, Literal: "1"},
		{Type: tokens.INT, Line: 1, Col: 5, Literal: "2"},
	}
	l := NewLexer(input)
	for _, toTest := range expected {
		got := l.NextToken()
		assert.Equal(t, toTest, got)
	}
}

func TestNextToken(t *testing.T) {
	input := `
def add
    fn (a b)
        + a b
        

add 1 3
`

	expected := []*tokens.Token{
		{Type: tokens.SYMBOL, Line: 2, Col: 1, Literal: "def"},
		{Type: tokens.SYMBOL, Line: 2, Col: 5, Literal: "add"},
		{Type: tokens.INDENT, Line: 3, Col: 1, Literal: "    "},
		{Type: tokens.SYMBOL, Line: 3, Col: 5, Literal: "fn"},
		{Type: tokens.LPAREN, Line: 3, Col: 8, Literal: "("},
		{Type: tokens.SYMBOL, Line: 3, Col: 9, Literal: "a"},
		{Type: tokens.SYMBOL, Line: 3, Col: 11, Literal: "b"},
		{Type: tokens.RPAREN, Line: 3, Col: 12, Literal: ")"},
		{Type: tokens.INDENT, Line: 4, Col: 1, Literal: "        "},
		{Type: tokens.SYMBOL, Line: 4, Col: 9, Literal: "+"},
		{Type: tokens.SYMBOL, Line: 4, Col: 11, Literal: "a"},
		{Type: tokens.SYMBOL, Line: 4, Col: 13, Literal: "b"},
		{Type: tokens.SYMBOL, Line: 7, Col: 1, Literal: "add"},
		{Type: tokens.INT, Line: 7, Col: 5, Literal: "1"},
		{Type: tokens.INT, Line: 7, Col: 7, Literal: "3"},
		{Type: tokens.EOF, Line: 9, Col: 0, Literal: "EOF"},
	}
	l := NewLexer(input)

	for _, toTest := range expected {
		got := l.NextToken()
		assert.Equal(t, toTest, got)
	}
}

func TestString(t *testing.T) {
	t.Run("simple", func(t *testing.T) {
		input := `concat "hello" " " "world"`
		expected := []*tokens.Token{
			{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "concat"},
			{Type: tokens.STRING, Line: 1, Col: 8, Literal: "hello"},
			{Type: tokens.STRING, Line: 1, Col: 16, Literal: " "},
			{Type: tokens.STRING, Line: 1, Col: 20, Literal: "world"},
		}
		l := NewLexer(input)

		for _, toTest := range expected {
			got := l.NextToken()
			assert.Equal(t, toTest, got)
		}
	})

	t.Run("complex", func(t *testing.T) {
		input := `let a (if true "true" "false")`
		expected := []*tokens.Token{
			{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "let"},
			{Type: tokens.SYMBOL, Line: 1, Col: 5, Literal: "a"},
			{Type: tokens.LPAREN, Line: 1, Col: 7, Literal: "("},
			{Type: tokens.SYMBOL, Line: 1, Col: 8, Literal: "if"},
			{Type: tokens.TRUE, Line: 1, Col: 11, Literal: "true"},
			{Type: tokens.STRING, Line: 1, Col: 16, Literal: "true"},
			{Type: tokens.STRING, Line: 1, Col: 23, Literal: "false"},
		}
		l := NewLexer(input)

		for _, toTest := range expected {
			got := l.NextToken()
			assert.Equal(t, toTest, got)
		}
	})
}

func TestClassicList(t *testing.T) {
	input := `+ 1 1 (+ 1 1)`
	expected := []*tokens.Token{
		{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "+"},
		{Type: tokens.INT, Line: 1, Col: 3, Literal: "1"},
		{Type: tokens.INT, Line: 1, Col: 5, Literal: "1"},
		{Type: tokens.LPAREN, Line: 1, Col: 7, Literal: "("},
		{Type: tokens.SYMBOL, Line: 1, Col: 8, Literal: "+"},
		{Type: tokens.INT, Line: 1, Col: 10, Literal: "1"},
		{Type: tokens.INT, Line: 1, Col: 12, Literal: "1"},
		{Type: tokens.RPAREN, Line: 1, Col: 13, Literal: ")"},
		{Type: tokens.EOF, Line: 2, Col: 0, Literal: "EOF"},
	}
	l := NewLexer(input)

	for _, toTest := range expected {
		got := l.NextToken()
		assert.Equal(t, toTest, got)
	}
}

func TestTrueFalse(t *testing.T) {
	t.Run("atomic predicate", func(t *testing.T) {
		input := `if true "yes" false`
		expected := []*tokens.Token{
			{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "if"},
			{Type: tokens.TRUE, Line: 1, Col: 4, Literal: "true"},
			{Type: tokens.STRING, Line: 1, Col: 9, Literal: "yes"},
			{Type: tokens.FALSE, Line: 1, Col: 15, Literal: "false"},
		}
		l := NewLexer(input)

		for _, toTest := range expected {
			got := l.NextToken()
			assert.Equal(t, toTest, got)
		}
	})
}

func TestKeywordTokens(t *testing.T) {
	t.Run("keywords and keyword dot selector", func(t *testing.T) {
		input := `:id :username :id.show`
		expected := []*tokens.Token{
			{Type: tokens.KEYWORD, Line: 1, Col: 1, Literal: ":id"},
			{Type: tokens.KEYWORD, Line: 1, Col: 5, Literal: ":username"},
			{Type: tokens.KEYWORD, Line: 1, Col: 15, Literal: ":id"},
			{Type: tokens.DOT, Line: 1, Col: 18, Literal: "."},
			{Type: tokens.SYMBOL, Line: 1, Col: 19, Literal: "show"},
		}
		l := NewLexer(input)
		for _, want := range expected {
			assert.Equal(t, want, l.NextToken())
		}
		assert.Empty(t, l.Errors())
	})

	t.Run("bare colon and trailing colon rejected", func(t *testing.T) {
		for _, bad := range []string{":", "::foo"} {
			l := NewLexer(bad)
			assert.Nil(t, l.NextToken())
			if assert.NotEmpty(t, l.Errors()) {
				assert.Contains(t, l.Errors()[0].Error, "Expected keyword name after ':'")
			}
		}

		l := NewLexer(":username:")
		assert.Equal(t, &tokens.Token{Type: tokens.KEYWORD, Line: 1, Col: 1, Literal: ":username"}, l.NextToken())
		assert.Nil(t, l.NextToken())
		if assert.NotEmpty(t, l.Errors()) {
			assert.Contains(t, l.Errors()[0].Error, "Expected keyword name after ':'")
		}
	})
}

func TestDotSelectorTokens(t *testing.T) {
	t.Run("field, chain, primitive method, and spread", func(t *testing.T) {
		input := `u.profile.name 1.= 2 (f x).show ..xs (. a b)`
		expected := []*tokens.Token{
			{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "u"},
			{Type: tokens.DOT, Line: 1, Col: 2, Literal: "."},
			{Type: tokens.SYMBOL, Line: 1, Col: 3, Literal: "profile"},
			{Type: tokens.DOT, Line: 1, Col: 10, Literal: "."},
			{Type: tokens.SYMBOL, Line: 1, Col: 11, Literal: "name"},
			{Type: tokens.INT, Line: 1, Col: 16, Literal: "1"},
			{Type: tokens.DOT, Line: 1, Col: 17, Literal: "."},
			{Type: tokens.SYMBOL, Line: 1, Col: 18, Literal: "="},
			{Type: tokens.INT, Line: 1, Col: 20, Literal: "2"},
			{Type: tokens.LPAREN, Line: 1, Col: 22, Literal: "("},
			{Type: tokens.SYMBOL, Line: 1, Col: 23, Literal: "f"},
			{Type: tokens.SYMBOL, Line: 1, Col: 25, Literal: "x"},
			{Type: tokens.RPAREN, Line: 1, Col: 26, Literal: ")"},
			{Type: tokens.DOT, Line: 1, Col: 27, Literal: "."},
			{Type: tokens.SYMBOL, Line: 1, Col: 28, Literal: "show"},
			{Type: tokens.SPREAD, Line: 1, Col: 33, Literal: ".."},
			{Type: tokens.SYMBOL, Line: 1, Col: 35, Literal: "xs"},
			{Type: tokens.LPAREN, Line: 1, Col: 38, Literal: "("},
			{Type: tokens.SYMBOL, Line: 1, Col: 39, Literal: "."},
			{Type: tokens.SYMBOL, Line: 1, Col: 41, Literal: "a"},
			{Type: tokens.SYMBOL, Line: 1, Col: 43, Literal: "b"},
			{Type: tokens.RPAREN, Line: 1, Col: 44, Literal: ")"},
		}
		l := NewLexer(input)
		for _, want := range expected {
			assert.Equal(t, want, l.NextToken())
		}
		assert.Empty(t, l.Errors())
	})

	t.Run("leading dot without receiver emits PREFIX_DOT", func(t *testing.T) {
		l := NewLexer("u .name (.dir \".\")")
		expected := []*tokens.Token{
			{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "u"},
			{Type: tokens.PREFIX_DOT, Line: 1, Col: 3, Literal: "."},
			{Type: tokens.SYMBOL, Line: 1, Col: 4, Literal: "name"},
			{Type: tokens.LPAREN, Line: 1, Col: 9, Literal: "("},
			{Type: tokens.PREFIX_DOT, Line: 1, Col: 10, Literal: "."},
			{Type: tokens.SYMBOL, Line: 1, Col: 11, Literal: "dir"},
			{Type: tokens.STRING, Line: 1, Col: 15, Literal: "."},
			{Type: tokens.RPAREN, Line: 1, Col: 18, Literal: ")"},
		}
		for _, want := range expected {
			assert.Equal(t, want, l.NextToken())
		}
		assert.Empty(t, l.Errors())
	})
}

func TestUnifiedTypeSymbols(t *testing.T) {
	input := "Int Str Bool Nil Symbol Keyword List Vec Map Expr true false unit nil"
	expected := []*tokens.Token{
		{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "Int"},
		{Type: tokens.SYMBOL, Line: 1, Col: 5, Literal: "Str"},
		{Type: tokens.SYMBOL, Line: 1, Col: 9, Literal: "Bool"},
		{Type: tokens.NIL, Line: 1, Col: 14, Literal: "Nil"},
		{Type: tokens.SYMBOL, Line: 1, Col: 18, Literal: "Symbol"},
		{Type: tokens.SYMBOL, Line: 1, Col: 25, Literal: "Keyword"},
		{Type: tokens.SYMBOL, Line: 1, Col: 33, Literal: "List"},
		{Type: tokens.SYMBOL, Line: 1, Col: 38, Literal: "Vec"},
		{Type: tokens.SYMBOL, Line: 1, Col: 42, Literal: "Map"},
		{Type: tokens.SYMBOL, Line: 1, Col: 46, Literal: "Expr"},
		{Type: tokens.TRUE, Line: 1, Col: 51, Literal: "true"},
		{Type: tokens.FALSE, Line: 1, Col: 56, Literal: "false"},
		{Type: tokens.SYMBOL, Line: 1, Col: 62, Literal: "unit"},
		{Type: tokens.SYMBOL, Line: 1, Col: 67, Literal: "nil"},
	}
	l := NewLexer(input)
	for _, toTest := range expected {
		got := l.NextToken()
		assert.Equal(t, toTest, got)
	}
}
