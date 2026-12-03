package parser

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQuasiquoteVectorsAndStructs(t *testing.T) {
	cases := []struct {
		name string
		code string
		want string
	}{
		{
			name: "top-level vector quasiquote",
			code: "`[1 ~x ~..ys]",
			want: "( do ( ` [ 1 ~ x ~ .. ys ] ) )",
		},
		{
			name: "inline vector quasiquote",
			code: "let v `[1 ~x ~..ys]",
			want: "( do ( let v ( ` [ 1 ~ x ~ .. ys ] ) ) )",
		},
		{
			name: "top-level struct quasiquote with unquoted values",
			code: "`{:a ~x :b (+ ~y 1)}",
			want: "( do ( ` {:a ~x :b ( + ~ y 1 )} ) )",
		},
		{
			name: "inline struct quasiquote with unquoted call and dot expr",
			code: "let s `{:name ~u.name :port ~(get_port)}",
			want: "( do ( let s ( ` {:name ~( . u name ) :port ~( get_port )} ) ) )",
		},
		{
			name: "list quasiquote containing vector and struct unquotes",
			code: "`(defn ~name [~arg] (User {:name ~arg :count (+ ~n 1)}))",
			want: "( do ( ` ( defn ~ name [ ~ arg ] ( User {:count ( + ~ n 1 ) :name ~arg} ) ) ) )",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := NewParser(tc.code)
			p.Parse()
			require.Empty(t, p.Errors)
			assert.Equal(t, tc.want, p.Program.String())
		})
	}
}

func TestQuasiquoteStructErrors(t *testing.T) {
	cases := []struct {
		name    string
		code    string
		wantSub string
	}{
		{
			name:    "bare tilde before closing brace",
			code:    "`{:a ~}",
			wantSub: "Expected expression after '~'",
		},
		{
			name:    "splice in struct value position rejected",
			code:    "`{:a ~..xs}",
			wantSub: "Unquote-splicing '~..' is not allowed in struct field value position",
		},
		{
			name:    "inline backquote before atom rejected",
			code:    "let x `foo",
			wantSub: "Expected (, [, or {",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := NewParser(tc.code)
			p.Parse()
			require.NotEmpty(t, p.Errors)
			assert.Contains(t, p.Errors[0].String(), tc.wantSub)
		})
	}
}
