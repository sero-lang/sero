package parser

import (
	"testing"

	"github.com/sero-lang/lm/ast"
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

func TestParser(t *testing.T) {
	input := `
let add
	fn (a b)
		+ a b

add 1 3
`

	parser := NewParser(input)
	parser.Parse()

	expectedAST := []ast.Node{
		&ast.Let{
			Token:  &tokens.Token{Type: "SYMBOL", Line: 2, Col: 1, Literal: "let"},
			Symbol: &ast.Symbol{Token: &tokens.Token{Type: "SYMBOL", Line: 2, Col: 5, Literal: "add"}, Value: "add"},

			Value: &ast.Fn{
				Token: &tokens.Token{Type: "SYMBOL", Line: 3, Col: 2, Literal: "fn"},
				Args: &ast.List{
					Value: []ast.Node{

						&ast.Symbol{Token: &tokens.Token{Type: "SYMBOL", Line: 3, Col: 6, Literal: "a"}, Value: "a"},
						&ast.Symbol{Token: &tokens.Token{Type: "SYMBOL", Line: 3, Col: 8, Literal: "b"}, Value: "b"},
					},
				},
				Body: &ast.List{
					Value: []ast.Node{
						&ast.Call{
							Token:  &tokens.Token{Type: "SYMBOL", Line: 4, Col: 3, Literal: "+"},
							Caller: &ast.Symbol{Token: &tokens.Token{Type: "SYMBOL", Line: 4, Col: 3, Literal: "+"}, Value: "+"},

							Params: &ast.List{
								Value: []ast.Node{

									&ast.Symbol{Token: &tokens.Token{Type: "SYMBOL", Line: 4, Col: 5, Literal: "a"}, Value: "a"},
									&ast.Symbol{Token: &tokens.Token{Type: "SYMBOL", Line: 4, Col: 7, Literal: "b"}, Value: "b"},
								},
							},
						},
					},
				},
			},
		},
		&ast.Call{
			Token:  &tokens.Token{Type: "SYMBOL", Line: 6, Col: 1, Literal: "add"},
			Caller: &ast.Symbol{Token: &tokens.Token{Type: "SYMBOL", Line: 6, Col: 1, Literal: "add"}, Value: "add"},
			Params: &ast.List{
				Value: []ast.Node{

					&ast.Number{Token: &tokens.Token{Type: "INT", Line: 6, Col: 5, Literal: "1"}, Value: 1},
					&ast.Number{Token: &tokens.Token{Type: "INT", Line: 6, Col: 7, Literal: "3"}, Value: 3},
				},
			},
		},
	}
	for i, test := range expectedAST {
		assert.Equal(t, test, parser.Program.Value[i])
	}
}

func TestClassicList(t *testing.T) {
	input := "+ 1 1 (+ 1 1)"
	// input := "+ 1 1"

	parser := NewParser(input)
	parser.Parse()

	expected := []ast.Node{
		&ast.Call{
			Token:  &tokens.Token{Type: "SYMBOL", Line: 1, Col: 1, Literal: "+"},
			Caller: &ast.Symbol{Token: &tokens.Token{Type: "SYMBOL", Line: 1, Col: 1, Literal: "+"}, Value: "+"},
			Params: &ast.List{
				Value: []ast.Node{
					&ast.Number{Token: &tokens.Token{Type: "INT", Line: 1, Col: 3, Literal: "1"}, Value: 1},
					&ast.Number{Token: &tokens.Token{Type: "INT", Line: 1, Col: 5, Literal: "1"}, Value: 1},
					&ast.Call{
						Token:  &tokens.Token{Type: "SYMBOL", Line: 1, Col: 8, Literal: "+"},
						Caller: &ast.Symbol{Token: &tokens.Token{Type: "SYMBOL", Line: 1, Col: 8, Literal: "+"}, Value: "+"},
						Params: &ast.List{
							Value: []ast.Node{
								&ast.Number{Token: &tokens.Token{Type: "INT", Line: 1, Col: 10, Literal: "1"}, Value: 1},
								&ast.Number{Token: &tokens.Token{Type: "INT", Line: 1, Col: 12, Literal: "1"}, Value: 1},
							},
						},
					},
				},
			},
		},
	}

	for i, test := range expected {
		assert.Equal(t, test, parser.Program.Value[i])
	}
}

func TestIf(t *testing.T) {
	input := "if true :true :false"
	// input := "+ 1 1"

	parser := NewParser(input)
	parser.Parse()

	expected := []ast.Node{
		&ast.If{
			Token:     &tokens.Token{Type: "SYMBOL", Line: 1, Col: 1, Literal: "if"},
			Predicate: &ast.Boolean{Token: &tokens.Token{Type: "true", Line: 1, Col: 4, Literal: "true"}, Value: true},

			IfTrue: &ast.Keyword{Token: &tokens.Token{Type: "KEYWORD", Line: 1, Col: 9, Literal: ":true"}, Value: ":true"},
			Else:   &ast.Keyword{Token: &tokens.Token{Type: "KEYWORD", Line: 1, Col: 15, Literal: ":false"}, Value: ":false"},
		},
	}

	for i, test := range expected {
		assert.Equal(t, test, parser.Program.Value[i])
	}
}

func TestLet(t *testing.T) {
	input := `let val (if true :true :false)`

	parser := NewParser(input)
	parser.Parse()

	expected := []ast.Node{
		&ast.Let{
			Token:  &tokens.Token{Type: "SYMBOL", Line: 1, Col: 1, Literal: "let"},
			Symbol: &ast.Symbol{Token: &tokens.Token{Type: tokens.SYMBOL, Line: 1, Col: 5, Literal: "val"}, Value: "val"},
			Value: &ast.If{
				Token:     &tokens.Token{Type: "SYMBOL", Line: 1, Col: 10, Literal: "if"},
				Predicate: &ast.Boolean{Token: &tokens.Token{Type: "true", Line: 1, Col: 13, Literal: "true"}, Value: true},

				IfTrue: &ast.Keyword{Token: &tokens.Token{Type: "KEYWORD", Line: 1, Col: 18, Literal: ":true"}, Value: ":true"},
				Else:   &ast.Keyword{Token: &tokens.Token{Type: "KEYWORD", Line: 1, Col: 24, Literal: ":false"}, Value: ":false"},
			},
		},
	}

	for i, test := range expected {
		assert.Equal(t, test, parser.Program.Value[i])
	}
}
