package parser

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParserComments(t *testing.T) {
	t.Run("closing paren inside a comment leaves the list unclosed", func(t *testing.T) {
		p := NewParser("(+ 1 2 ; add)")
		p.Parse()
		require.Len(t, p.Errors, 1)
		assert.Equal(t, "Parser error at 1:1: Expected ). (\n", p.Errors[0].String())
	})

	t.Run("closing paren on the line after a comment", func(t *testing.T) {
		p := NewParser("(+ 1 2 ; add\n)")
		p.Parse()
		require.Empty(t, p.Errors)
		assert.Equal(t, "( do ( ( + 1 2 ) ) )", p.Program.String())
	})

	t.Run("comments are dropped from the program", func(t *testing.T) {
		code := "; header\n; second line\ndefn f [x] ; trailing\n    ; inside body\n    + x 1\n; footer"
		p := NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)

		plain := NewParser("defn f [x]\n    + x 1")
		plain.Parse()
		require.Empty(t, plain.Errors)
		assert.Equal(t, plain.Program.String(), p.Program.String())
	})

	t.Run("comment-only program is empty", func(t *testing.T) {
		p := NewParser("; nothing\n; here")
		p.Parse()
		require.Empty(t, p.Errors)
		assert.Len(t, p.Program.Value, 1) // just the `do` symbol
	})
}
