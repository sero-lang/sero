package lexer

import (
	"testing"

	"github.com/sero-lang/sero/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDocComments(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		expected []*tokens.Token
	}{
		{
			name:  "single line doc comment at column 1",
			input: ";; Adds two numbers.\nlet x 1",
			expected: []*tokens.Token{
				{Type: tokens.DOC_COMMENT, Line: 1, Col: 1, Literal: "Adds two numbers."},
				{Type: tokens.SYMBOL, Line: 2, Col: 1, Literal: "let"},
				{Type: tokens.SYMBOL, Line: 2, Col: 5, Literal: "x"},
				{Type: tokens.INT, Line: 2, Col: 7, Literal: "1"},
			},
		},
		{
			name:  "consecutive doc comment lines merge and strip at most one leading space",
			input: ";; First line.\n;;\n;;   indented code\n;;no space\nlet x 1",
			expected: []*tokens.Token{
				{Type: tokens.DOC_COMMENT, Line: 1, Col: 1, Literal: "First line.\n\n  indented code\nno space"},
				{Type: tokens.SYMBOL, Line: 5, Col: 1, Literal: "let"},
				{Type: tokens.SYMBOL, Line: 5, Col: 5, Literal: "x"},
				{Type: tokens.INT, Line: 5, Col: 7, Literal: "1"},
			},
		},
		{
			name:  "blank line splits doc comments into two tokens",
			input: ";; First.\n\n;; Second.\nlet x 1",
			expected: []*tokens.Token{
				{Type: tokens.DOC_COMMENT, Line: 1, Col: 1, Literal: "First."},
				{Type: tokens.DOC_COMMENT, Line: 3, Col: 1, Literal: "Second."},
				{Type: tokens.SYMBOL, Line: 4, Col: 1, Literal: "let"},
				{Type: tokens.SYMBOL, Line: 4, Col: 5, Literal: "x"},
				{Type: tokens.INT, Line: 4, Col: 7, Literal: "1"},
			},
		},
		{
			name:  "ordinary comment splits consecutive doc comments",
			input: ";; First.\n; ordinary\n;; Second.\nlet x 1",
			expected: []*tokens.Token{
				{Type: tokens.DOC_COMMENT, Line: 1, Col: 1, Literal: "First."},
				{Type: tokens.DOC_COMMENT, Line: 3, Col: 1, Literal: "Second."},
				{Type: tokens.SYMBOL, Line: 4, Col: 1, Literal: "let"},
				{Type: tokens.SYMBOL, Line: 4, Col: 5, Literal: "x"},
				{Type: tokens.INT, Line: 4, Col: 7, Literal: "1"},
			},
		},
		{
			name:  "triple and quadruple semicolons remain ordinary comments",
			input: ";;; banner\n;;;; divider\n  ;;; odd indent banner\nlet x 1",
			expected: []*tokens.Token{
				{Type: tokens.SYMBOL, Line: 4, Col: 1, Literal: "let"},
				{Type: tokens.SYMBOL, Line: 4, Col: 5, Literal: "x"},
				{Type: tokens.INT, Line: 4, Col: 7, Literal: "1"},
			},
		},
		{
			name:  "trailing double semicolon after code is ordinary comment",
			input: "let x 1 ;; trailing doc-like comment\n+ x 2",
			expected: []*tokens.Token{
				{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "let"},
				{Type: tokens.SYMBOL, Line: 1, Col: 5, Literal: "x"},
				{Type: tokens.INT, Line: 1, Col: 7, Literal: "1"},
				{Type: tokens.SYMBOL, Line: 2, Col: 1, Literal: "+"},
				{Type: tokens.SYMBOL, Line: 2, Col: 3, Literal: "x"},
				{Type: tokens.INT, Line: 2, Col: 5, Literal: "2"},
			},
		},
		{
			name:  "indented doc comment emits INDENT and merges consecutive lines",
			input: "protocol Show [a]\n    ;; Render a value.\n    ;; Returns Str.\n    anno show [a] Str",
			expected: []*tokens.Token{
				{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "protocol"},
				{Type: tokens.SYMBOL, Line: 1, Col: 10, Literal: "Show"},
				{Type: tokens.LBRACKET, Line: 1, Col: 15, Literal: "["},
				{Type: tokens.SYMBOL, Line: 1, Col: 16, Literal: "a"},
				{Type: tokens.RBRACKET, Line: 1, Col: 17, Literal: "]"},
				{Type: tokens.INDENT, Line: 2, Col: 1, Literal: "    "},
				{Type: tokens.DOC_COMMENT, Line: 2, Col: 5, Literal: "Render a value.\nReturns Str."},
				{Type: tokens.INDENT, Line: 4, Col: 1, Literal: "    "},
				{Type: tokens.SYMBOL, Line: 4, Col: 5, Literal: "anno"},
				{Type: tokens.SYMBOL, Line: 4, Col: 10, Literal: "show"},
				{Type: tokens.LBRACKET, Line: 4, Col: 15, Literal: "["},
				{Type: tokens.SYMBOL, Line: 4, Col: 16, Literal: "a"},
				{Type: tokens.RBRACKET, Line: 4, Col: 17, Literal: "]"},
				{Type: tokens.SYMBOL, Line: 4, Col: 19, Literal: "Str"},
			},
		},
		{
			name:  "doc comments inside struct braces attach to fields",
			input: "struct User {\n    ;; The user's name.\n    ;; Must be non-empty.\n    :name Str ;; trailing\n    ;; The user's age.\n    :age Int\n}",
			expected: []*tokens.Token{
				{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "struct"},
				{Type: tokens.SYMBOL, Line: 1, Col: 8, Literal: "User"},
				{Type: tokens.LBRACE, Line: 1, Col: 13, Literal: "{"},
				{Type: tokens.DOC_COMMENT, Line: 2, Col: 5, Literal: "The user's name.\nMust be non-empty."},
				{Type: tokens.KEYWORD, Line: 4, Col: 5, Literal: ":name"},
				{Type: tokens.SYMBOL, Line: 4, Col: 11, Literal: "Str"},
				{Type: tokens.DOC_COMMENT, Line: 5, Col: 5, Literal: "The user's age."},
				{Type: tokens.KEYWORD, Line: 6, Col: 5, Literal: ":age"},
				{Type: tokens.SYMBOL, Line: 6, Col: 10, Literal: "Int"},
				{Type: tokens.RBRACE, Line: 7, Col: 1, Literal: "}"},
			},
		},
		{
			name:  "double semicolon inside parens and brackets remains ordinary comment",
			input: "(\n    ;; inside parens\n    + 1 2\n)\n[\n    ;; inside brackets\n    1 2\n]",
			expected: []*tokens.Token{
				{Type: tokens.LPAREN, Line: 1, Col: 1, Literal: "("},
				{Type: tokens.SYMBOL, Line: 3, Col: 5, Literal: "+"},
				{Type: tokens.INT, Line: 3, Col: 7, Literal: "1"},
				{Type: tokens.INT, Line: 3, Col: 9, Literal: "2"},
				{Type: tokens.RPAREN, Line: 4, Col: 1, Literal: ")"},
				{Type: tokens.LBRACKET, Line: 5, Col: 1, Literal: "["},
				{Type: tokens.INT, Line: 7, Col: 5, Literal: "1"},
				{Type: tokens.INT, Line: 7, Col: 7, Literal: "2"},
				{Type: tokens.RBRACKET, Line: 8, Col: 1, Literal: "]"},
			},
		},
		{
			name:  "double semicolon on same line after opening brace is ordinary comment",
			input: "{ ;; not line-leading\n    :a 1\n}",
			expected: []*tokens.Token{
				{Type: tokens.LBRACE, Line: 1, Col: 1, Literal: "{"},
				{Type: tokens.KEYWORD, Line: 2, Col: 5, Literal: ":a"},
				{Type: tokens.INT, Line: 2, Col: 8, Literal: "1"},
				{Type: tokens.RBRACE, Line: 3, Col: 1, Literal: "}"},
			},
		},
		{
			name:  "double semicolon inside parens nested in struct brace is ordinary comment",
			input: "struct S {\n    :xs (List\n        ;; ordinary comment inside parens\n        Int)\n}",
			expected: []*tokens.Token{
				{Type: tokens.SYMBOL, Line: 1, Col: 1, Literal: "struct"},
				{Type: tokens.SYMBOL, Line: 1, Col: 8, Literal: "S"},
				{Type: tokens.LBRACE, Line: 1, Col: 10, Literal: "{"},
				{Type: tokens.KEYWORD, Line: 2, Col: 5, Literal: ":xs"},
				{Type: tokens.LPAREN, Line: 2, Col: 9, Literal: "("},
				{Type: tokens.SYMBOL, Line: 2, Col: 10, Literal: "List"},
				{Type: tokens.SYMBOL, Line: 4, Col: 9, Literal: "Int"},
				{Type: tokens.RPAREN, Line: 4, Col: 12, Literal: ")"},
				{Type: tokens.RBRACE, Line: 5, Col: 1, Literal: "}"},
			},
		},
		{
			name:  "empty doc comment line alone",
			input: ";;\nlet x 1",
			expected: []*tokens.Token{
				{Type: tokens.DOC_COMMENT, Line: 1, Col: 1, Literal: ""},
				{Type: tokens.SYMBOL, Line: 2, Col: 1, Literal: "let"},
				{Type: tokens.SYMBOL, Line: 2, Col: 5, Literal: "x"},
				{Type: tokens.INT, Line: 2, Col: 7, Literal: "1"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, lexUntilEOF(t, tc.input))
		})
	}
}

func TestDocCommentInvalidIndent(t *testing.T) {
	l := NewLexer("  ;; odd indent\nlet x 1")
	tok := l.NextToken()
	assert.Nil(t, tok)
	require.Len(t, l.Errors(), 1)
	assert.Contains(t, l.Errors()[0].Error, "Invalid indent")
}
