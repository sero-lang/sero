package parser

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParserWithStartLineAndTopLevelTokens(t *testing.T) {
	code := "defn add [x y]\n    + x y\nlet q '(1 2)\nlet b `(+ 1 2)"
	p := NewParserWithStartLine(code, 5)
	p.Parse()
	require.Empty(t, p.Errors)

	// Program is (do (defn ...) (let q ...) (let b ...))
	require.Len(t, p.Program.Value, 4)

	defnList, ok := p.Program.Value[1].(*ast.List)
	require.True(t, ok)
	assert.Equal(t, 5, defnList.GetToken().Line)
	assert.Equal(t, 1, defnList.GetToken().Col)

	bodyList, ok := defnList.Value[3].(*ast.List)
	require.True(t, ok)
	assert.Equal(t, 6, bodyList.GetToken().Line)
	assert.Equal(t, 1, bodyList.GetToken().Col)
	assert.Equal(t, 6, bodyList.Value[0].GetToken().Line)
	assert.Equal(t, 5, bodyList.Value[0].GetToken().Col)

	quoteLet, ok := p.Program.Value[2].(*ast.List)
	require.True(t, ok)
	assert.Equal(t, 7, quoteLet.GetToken().Line)
	assert.Equal(t, 1, quoteLet.GetToken().Col)
	quoteNode := quoteLet.Value[2]
	assert.Equal(t, 7, quoteNode.GetToken().Line)
	assert.Equal(t, 7, quoteNode.GetToken().Col)

	backquoteLet, ok := p.Program.Value[3].(*ast.List)
	require.True(t, ok)
	bqNode := backquoteLet.Value[2]
	assert.Equal(t, 8, bqNode.GetToken().Line)
	assert.Equal(t, 7, bqNode.GetToken().Col)
}

func TestParserUnclosedDelimiterAndOffsetErrors(t *testing.T) {
	cases := []struct {
		name      string
		input     string
		startLine int
		wantLine  int
		wantCol   int
		wantSub   string
	}{
		{
			name:      "unclosed paren reports opening paren",
			input:     "let x (+ 1 2",
			startLine: 3,
			wantLine:  3,
			wantCol:   7,
			wantSub:   "Expected ).",
		},
		{
			name:      "unclosed bracket reports opening bracket",
			input:     "let xs [1 2",
			startLine: 4,
			wantLine:  4,
			wantCol:   8,
			wantSub:   "Expected ].",
		},
		{
			name:      "unclosed brace reports opening brace",
			input:     "let u {:name \"a\"",
			startLine: 5,
			wantLine:  5,
			wantCol:   7,
			wantSub:   "Expected }.",
		},
		{
			name:      "lexer error keeps offset line and col",
			input:     "do\n  + 1 2",
			startLine: 10,
			wantLine:  11,
			wantCol:   1,
			wantSub:   "multiple of 4 spaces",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := NewParserWithStartLine(tc.input, tc.startLine)
			p.Parse()
			require.NotEmpty(t, p.Errors)
			err := p.Errors[0]
			require.NotNil(t, err.Token)
			assert.Equal(t, tc.wantLine, err.Token.Line)
			assert.Equal(t, tc.wantCol, err.Token.Col)
			assert.Contains(t, err.String(), tc.wantSub)
		})
	}
}

func TestParserMultiLineVector(t *testing.T) {
	code := "let xs [\n    1\n    2\n]"
	p := NewParser(code)
	p.Parse()
	require.Empty(t, p.Errors)
	require.Len(t, p.Program.Value, 2)
	letList, ok := p.Program.Value[1].(*ast.List)
	require.True(t, ok)
	vec, ok := letList.Value[2].(*ast.Vector)
	require.True(t, ok)
	assert.Len(t, vec.Value, 2)
}
