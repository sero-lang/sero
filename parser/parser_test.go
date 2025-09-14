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
