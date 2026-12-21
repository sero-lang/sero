package parser

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewParserWithFilePopulatesSpansAndFilePath(t *testing.T) {
	const file = "/workspace/math.sr"
	code := ";; Adds one.\ndefn inc [x]\n    x.+ 1,000"
	p := NewParserWithFile(code, file)
	p.Parse()
	require.Empty(t, p.Errors)

	// Program: (do (doc "Adds one.") (defn inc [x] ((. x +) 1000)))
	require.Len(t, p.Program.Value, 3)
	assert.Equal(t, file, p.Program.Value[0].GetToken().FilePath)

	docList, ok := p.Program.Value[1].(*ast.List)
	require.True(t, ok)
	assert.Equal(t, file, docList.GetToken().FilePath)
	assert.Equal(t, 1, docList.GetToken().Line)
	assert.Equal(t, 1, docList.GetToken().Col)
	assert.Equal(t, 1, docList.GetToken().EndLine)
	assert.Equal(t, 13, docList.GetToken().EndCol)

	defnList, ok := p.Program.Value[2].(*ast.List)
	require.True(t, ok)
	assert.Equal(t, file, defnList.GetToken().FilePath)
	assert.Equal(t, 2, defnList.GetToken().Line)
	assert.Equal(t, 1, defnList.GetToken().Col)
	assert.Equal(t, 2, defnList.GetToken().EndLine)
	assert.Equal(t, 5, defnList.GetToken().EndCol)

	nameSym, ok := defnList.Value[1].(*ast.Symbol)
	require.True(t, ok)
	assert.Equal(t, file, nameSym.Token.FilePath)
	assert.Equal(t, 2, nameSym.Token.Line)
	assert.Equal(t, 6, nameSym.Token.Col)
	assert.Equal(t, 2, nameSym.Token.EndLine)
	assert.Equal(t, 9, nameSym.Token.EndCol)

	bodyList, ok := defnList.Value[3].(*ast.List)
	require.True(t, ok)
	numNode, ok := bodyList.Value[1].(*ast.Number)
	require.True(t, ok)
	assert.Equal(t, int64(1000), numNode.Value)
	assert.Equal(t, file, numNode.Token.FilePath)
	assert.Equal(t, 3, numNode.Token.Line)
	assert.Equal(t, 9, numNode.Token.Col)
	assert.Equal(t, 3, numNode.Token.EndLine)
	assert.Equal(t, 14, numNode.Token.EndCol)
}

func TestNewParserWithFileStampsLexerErrorFilePath(t *testing.T) {
	const file = "/workspace/broken.sr"
	p := NewParserWithFile("do\n  1", file)
	p.Parse()
	require.NotEmpty(t, p.Errors)
	require.NotNil(t, p.Errors[0].Token)
	assert.Equal(t, file, p.Errors[0].Token.FilePath)
	assert.Equal(t, 2, p.Errors[0].Token.Line)
	assert.Equal(t, 1, p.Errors[0].Token.Col)
}
