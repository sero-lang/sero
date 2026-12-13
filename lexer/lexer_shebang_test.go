package lexer

import (
	"testing"

	"github.com/sero-lang/sero/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShebangLine(t *testing.T) {
	t.Run("skips leading shebang and preserves line numbers", func(t *testing.T) {
		input := "#!/usr/bin/env sero\n+ 1 2"
		l := NewLexer(input)

		tok1 := l.NextToken()
		require.NotNil(t, tok1)
		assert.Equal(t, tokens.SYMBOL, tok1.Type)
		assert.Equal(t, "+", tok1.Literal)
		assert.Equal(t, 2, tok1.Line)
		assert.Equal(t, 1, tok1.Col)

		tok2 := l.NextToken()
		require.NotNil(t, tok2)
		assert.Equal(t, tokens.INT, tok2.Type)
		assert.Equal(t, "1", tok2.Literal)
		assert.Equal(t, 2, tok2.Line)
		assert.Equal(t, 3, tok2.Col)

		tok3 := l.NextToken()
		require.NotNil(t, tok3)
		assert.Equal(t, tokens.INT, tok3.Type)
		assert.Equal(t, "2", tok3.Literal)
		assert.Equal(t, 2, tok3.Line)
		assert.Equal(t, 5, tok3.Col)

		eof := l.NextToken()
		require.NotNil(t, eof)
		assert.Equal(t, tokens.EOF, eof.Type)
		assert.Empty(t, l.Errors())
	})

	t.Run("shebang-only file produces clean EOF", func(t *testing.T) {
		l := NewLexer("#!/usr/bin/env sero")
		eof := l.NextToken()
		require.NotNil(t, eof)
		assert.Equal(t, tokens.EOF, eof.Type)
		assert.Empty(t, l.Errors())
	})

	t.Run("shebang only applies at byte 0", func(t *testing.T) {
		l := NewLexer("\n#!/usr/bin/env sero")
		tok := l.NextToken()
		require.NotNil(t, tok)
		assert.Equal(t, tokens.SYMBOL, tok.Type)
		assert.Equal(t, "#!/usr/bin/env", tok.Literal)
		assert.Equal(t, 2, tok.Line)
	})
}
