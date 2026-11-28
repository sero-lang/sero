package parser

import (
	"testing"

	"github.com/sero-lang/lm/tokens"
	"github.com/stretchr/testify/assert"
)

func TestNextToken(t *testing.T) {
	input := "+ 1 3"
	parser := NewParser(input)

	parser.NextToken()
	assert.Equal(t, tokens.INDENT, parser.token.Type)
	assert.Equal(t, parser.token.Literal, "")

	parser.NextToken()
	assert.Equal(t, tokens.SYMBOL, parser.token.Type)
	assert.Equal(t, parser.token.Literal, "+")
}

func TestLexerErrorsDoNotPanic(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		wantSub string
	}{
		{name: "unterminated string", input: `let s "hello`, wantSub: "Unterminated string"},
		{name: "stray dot", input: `.`, wantSub: "Expected ."},
		{name: "mid-line tab", input: "let x \t1", wantSub: "Tabs are not allowed"},
		{name: "leading tab", input: "do\n\t+ 1 2", wantSub: "Tabs are not allowed"},
		{name: "non-multiple of 4 spaces", input: "do\n  + 1 2", wantSub: "multiple of 4 spaces"},
		{name: "indent jump by two", input: "do\n        + 1 2", wantSub: "Invalid increase in indent"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := NewParser(tc.input)
			assert.NotPanics(t, func() {
				p.Parse()
			})
			if assert.NotEmpty(t, p.Errors) {
				assert.Contains(t, p.Errors[0].String(), tc.wantSub)
			}
		})
	}
}
