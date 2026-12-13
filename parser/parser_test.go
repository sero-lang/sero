package parser

import (
	"testing"

	"github.com/sero-lang/sero/tokens"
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

func TestDotSelectorParsing(t *testing.T) {
	cases := []struct {
		name string
		code string
		want string
	}{
		{
			name: "field read",
			code: `u.name`,
			want: `( do ( ( . u name ) ) )`,
		},
		{
			name: "chained fields",
			code: `u.profile.name`,
			want: `( do ( ( . ( . u profile ) name ) ) )`,
		},
		{
			name: "message call with args",
			code: `u.describe "prefix"`,
			want: `( do ( ( . u describe ) prefix ) )`,
		},
		{
			name: "primitive message operator",
			code: `1.= 2`,
			want: `( do ( ( . 1 = ) 2 ) )`,
		},
		{
			name: "parenthesized expression receiver",
			code: `(get_user 1).name`,
			want: `( do ( ( . ( get_user 1 ) name ) ) )`,
		},
		{
			name: "quoted empty list receiver with postfix dot",
			code: `'().show`,
			want: `( do ( ( . ( ' ( ) ) show ) ) )`,
		},
		{
			name: "quoted dot expression stays plain list",
			code: `'(u.name)`,
			want: `( do ( ( ' ( ( . u name ) ) ) ) )`,
		},
		{
			name: "keyword-keyed struct literal",
			code: `{:name "alice" :age 30}`,
			want: `( do ( {:age 30 :name alice} ) )`,
		},
		{
			name: "keyword with postfix dot selector",
			code: `:id.show`,
			want: `( do ( ( . :id show ) ) )`,
		},
		{
			name: "leading prefix dot selector",
			code: `.dir`,
			want: `( do ( ( . dir ) ) )`,
		},
		{
			name: "leading prefix dot selector with arguments",
			code: `(.dir ".")`,
			want: `( do ( ( ( . dir ) . ) ) )`,
		},
		{
			name: "space before dot does not attach to prior expr",
			code: `u .name`,
			want: `( do ( u ( . name ) ) )`,
		},
		{
			name: "leading dot followed by postfix dot chain",
			code: `./script.sh`,
			want: `( do ( ( . ( . /script ) sh ) ) )`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := NewParser(tc.code)
			p.Parse()
			assert.Empty(t, p.Errors, "unexpected parse errors: %v", p.Errors)
			assert.Equal(t, tc.want, p.Program.String())
		})
	}

	t.Run("non-keyword struct key rejected", func(t *testing.T) {
		p := NewParser(`{name "alice"}`)
		p.Parse()
		if assert.NotEmpty(t, p.Errors) {
			assert.Contains(t, p.Errors[0].String(), "Struct key must be a keyword.")
		}
	})
}
