package lexer

import (
	"testing"

	"github.com/sero-lang/sero/tokens"
	"github.com/stretchr/testify/assert"
)

func TestNegativeAndFloatLiterals(t *testing.T) {
	t.Run("negative ints, floats, scientific notation, and digit grouping", func(t *testing.T) {
		input := `-5 -1,000 3.14 -0.5 1e5 1e-5 -2.5E+3 1,000.25`
		expected := []*tokens.Token{
			{Type: tokens.INT, Line: 1, Col: 1, Literal: "-5"},
			{Type: tokens.INT, Line: 1, Col: 4, Literal: "-1000"},
			{Type: tokens.FLOAT, Line: 1, Col: 11, Literal: "3.14"},
			{Type: tokens.FLOAT, Line: 1, Col: 16, Literal: "-0.5"},
			{Type: tokens.FLOAT, Line: 1, Col: 21, Literal: "1e5"},
			{Type: tokens.FLOAT, Line: 1, Col: 25, Literal: "1e-5"},
			{Type: tokens.FLOAT, Line: 1, Col: 30, Literal: "-2.5E+3"},
			{Type: tokens.FLOAT, Line: 1, Col: 38, Literal: "1000.25"},
		}
		l := NewLexer(input)
		for _, want := range expected {
			assert.Equal(t, want, l.NextToken())
		}
		assert.Empty(t, l.Errors())
	})

	t.Run("dot selectors on numbers and minus symbols stay unambiguous", func(t *testing.T) {
		input := `3.+ 3.14.+ -5.abs -0.5.neg - -> --flag x-1 .5`
		expected := []*tokens.Token{
			{Type: tokens.INT, Line: 1, Col: 1, Literal: "3"},
			{Type: tokens.DOT, Line: 1, Col: 2, Literal: "."},
			{Type: tokens.SYMBOL, Line: 1, Col: 3, Literal: "+"},
			{Type: tokens.FLOAT, Line: 1, Col: 5, Literal: "3.14"},
			{Type: tokens.DOT, Line: 1, Col: 9, Literal: "."},
			{Type: tokens.SYMBOL, Line: 1, Col: 10, Literal: "+"},
			{Type: tokens.INT, Line: 1, Col: 12, Literal: "-5"},
			{Type: tokens.DOT, Line: 1, Col: 14, Literal: "."},
			{Type: tokens.SYMBOL, Line: 1, Col: 15, Literal: "abs"},
			{Type: tokens.FLOAT, Line: 1, Col: 19, Literal: "-0.5"},
			{Type: tokens.DOT, Line: 1, Col: 23, Literal: "."},
			{Type: tokens.SYMBOL, Line: 1, Col: 24, Literal: "neg"},
			{Type: tokens.SYMBOL, Line: 1, Col: 28, Literal: "-"},
			{Type: tokens.SYMBOL, Line: 1, Col: 30, Literal: "->"},
			{Type: tokens.SYMBOL, Line: 1, Col: 33, Literal: "--flag"},
			{Type: tokens.SYMBOL, Line: 1, Col: 40, Literal: "x-1"},
		}
		l := NewLexer(input)
		for _, want := range expected {
			assert.Equal(t, want, l.NextToken())
		}
		// `.5` is rejected because digits are required on both sides of '.'
		assert.Nil(t, l.NextToken())
		assert.NotEmpty(t, l.Errors())
	})
}
