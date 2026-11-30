package parser

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParserContinuationAndDigitGrouping(t *testing.T) {
	t.Run("aligned Union continuation", func(t *testing.T) {
		code := "type Atom\n    Union Int\n               , Str\n               , Bool\n               , Keyword"
		p := NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)
		assert.Equal(t, "( do ( type Atom ( Union Int Str Bool Keyword ) ) )", p.Program.String())
	})

	t.Run("multi-line let bindings followed by body", func(t *testing.T) {
		code := "let x 1\n    , y 2\n    + x y"
		p := NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)
		assert.Equal(t, "( do ( let x 1 y 2 ( + x y ) ) )", p.Program.String())
	})

	t.Run("deeper indent after comma line opens nested list", func(t *testing.T) {
		code := "type Atom\n    Union Int\n    , Str\n        Bool"
		p := NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)
		assert.Equal(t, "( do ( type Atom ( Union Int Str ( Bool ) ) ) )", p.Program.String())
	})

	t.Run("dedented comma line continues innermost open list of previous logical line", func(t *testing.T) {
		code := "defn f [x]\n    let y 1\n        foo\n    , bar"
		p := NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)
		assert.Equal(t, "( do ( defn f [ x ] ( let y 1 ( foo bar ) ) ) )", p.Program.String())
	})

	t.Run("leading comma without prior line surfaces parser error", func(t *testing.T) {
		p := NewParser(", 1 2")
		p.Parse()
		require.Len(t, p.Errors, 1)
		assert.Equal(t, "Parser error at 1:1: Line continuation ',' has no previous line to continue. \n", p.Errors[0].String())
	})

	t.Run("digit grouping with commas", func(t *testing.T) {
		cases := []struct {
			input string
			want  string
		}{
			{"+ 1,000 2,500", "( do ( + 1000 2500 ) )"},
			{"[1,2,3]", "( do ( [ 123 ] ) )"},
			{"[1, 2, 3]", "( do ( [ 1 2 3 ] ) )"},
			{"[1,000, 2,000]", "( do ( [ 1000 2000 ] ) )"},
			{"+ 1\n,2", "( do ( + 1 2 ) )"},
		}
		for _, tc := range cases {
			p := NewParser(tc.input)
			p.Parse()
			require.Empty(t, p.Errors, tc.input)
			assert.Equal(t, tc.want, p.Program.String(), tc.input)
		}
	})
}
