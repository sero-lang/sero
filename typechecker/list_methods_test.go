package typechecker

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListMethodsStaticTypesAndSelectors(t *testing.T) {
	t.Run("unbound List.<msg>, alias.<msg>, and List.empty? signatures", func(t *testing.T) {
		cases := []struct {
			name string
			code string
			want string
		}{
			{name: "List.count", code: `List.count`, want: "(Fn [(List a)] Int)"},
			{name: "List.nth", code: `List.nth`, want: "(Fn [(List a) Int] (Option a))"},
			{name: "List.first", code: `List.first`, want: "(Fn [(List a)] (Option a))"},
			{name: "List.rest", code: `List.rest`, want: "(Fn [(List a)] (List a))"},
			{name: "List.last", code: `List.last`, want: "(Fn [(List a)] (Option a))"},
			{name: "List.conj", code: `List.conj`, want: "(Fn [(List a) a] (List a))"},
			{name: "List.peek", code: `List.peek`, want: "(Fn [(List a)] (Option a))"},
			{name: "List.pop", code: `List.pop`, want: "(Fn [(List a)] (Option (List a)))"},
			{name: "List.concat", code: `List.concat`, want: "(Fn [(List a) (List a)] (List a))"},
			{name: "List.reverse", code: `List.reverse`, want: "(Fn [(List a)] (List a))"},
			{name: "List.take", code: `List.take`, want: "(Fn [(List a) Int] (List a))"},
			{name: "List.drop", code: `List.drop`, want: "(Fn [(List a) Int] (List a))"},
			{name: "List.to_vec", code: `List.to_vec`, want: "(Fn [(List a)] (Vec a))"},
			{name: "List.empty?", code: `List.empty?`, want: "(Fn [(List a)] Bool)"},
			{name: "alias IntList.conj", code: "alias IntList (List Int)\nIntList.conj", want: "(Fn [(List Int) Int] (List Int))"},
			{name: "alias IntList.count", code: "alias IntList (List Int)\nIntList.count", want: "(Fn [(List Int)] Int)"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got, err := checkCode(t, tc.code)
				require.NoError(t, err)
				assert.Equal(t, tc.want, ast.TypeName(got))
			})
		}
	})

	t.Run("bound and direct List.<msg> across concrete, empty, and generic receivers", func(t *testing.T) {
		cases := []struct {
			name string
			code string
			want string
		}{
			{name: "concrete count", code: `(list 1 2).count`, want: "Int"},
			{name: "empty count", code: `(list).count`, want: "Int"},
			{name: "concrete empty?", code: `(list 1 2).empty?`, want: "Bool"},
			{name: "empty empty?", code: `(list).empty?`, want: "Bool"},
			{name: "concrete nth", code: `(list 1 2).nth 0`, want: "(Option Int)"},
			{name: "empty nth", code: `(list).nth 0`, want: "(Option _)"},
			{name: "concrete first", code: `(list 1 2).first`, want: "(Option Int)"},
			{name: "empty first", code: `(list).first`, want: "(Option _)"},
			{name: "concrete rest", code: `(list 1 2).rest`, want: "(List Int)"},
			{name: "concrete last", code: `(list 1 2).last`, want: "(Option Int)"},
			{name: "concrete conj", code: `(list 1 2).conj 0`, want: "(List Int)"},
			{name: "empty conj", code: `(list).conj "hi"`, want: "(List Str)"},
			{name: "bound empty conj", code: `let f (list).conj`, want: "(Fn [a] (List a))"},
			{name: "concrete peek", code: `(list 1 2).peek`, want: "(Option Int)"},
			{name: "concrete pop", code: `(list 1 2).pop`, want: "(Option (List Int))"},
			{name: "concrete concat", code: `(list 1 2).concat (list 3 4)`, want: "(List Int)"},
			{name: "empty receiver concat", code: `(list).concat (list 1 2)`, want: "(List Int)"},
			{name: "empty arg concat", code: `(list 1 2).concat '()`, want: "(List Int)"},
			{name: "concrete reverse", code: `(list 1 2).reverse`, want: "(List Int)"},
			{name: "concrete take", code: `(list 1 2).take 1`, want: "(List Int)"},
			{name: "concrete drop", code: `(list 1 2).drop 1`, want: "(List Int)"},
			{name: "concrete to_vec", code: `(list 1 2).to_vec`, want: "(Vec Int)"},
			{name: "empty to_vec", code: `(list).to_vec`, want: "[]"},
			{
				name: "rigid generic (List a) bound conj",
				code: "anno f [(List a)] (Fn [a] (List a))\ndefn f [xs]\n    xs.conj\nf",
				want: "(Fn [(List a)] (Fn [a] (List a)))",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got, err := checkCode(t, tc.code)
				require.NoError(t, err)
				assert.Equal(t, tc.want, ast.TypeName(got))
			})
		}
	})

	t.Run("errors: type mismatches, nominal isolation, and protocol collision", func(t *testing.T) {
		cases := []struct {
			name    string
			code    string
			wantErr string
		}{
			{
				name:    "conj wrong element type",
				code:    `(list 1 2).conj "bad"`,
				wantErr: "expected Int, got Str",
			},
			{
				name:    "nth non-Int index",
				code:    `(list 1 2).nth "0"`,
				wantErr: "expected Int, got Str",
			},
			{
				name:    "concat mismatched element types",
				code:    `(list 1 2).concat (list "a")`,
				wantErr: "List.concat: argument 2: expected Int, got Str",
			},
			{
				name:    "unbound List.conj mismatched types",
				code:    `List.conj (list "a") 1`,
				wantErr: "List.conj: argument 2: expected Str, got Int",
			},
			{
				name:    "strict nominal wrapper does not inherit List.count",
				code:    "type Items (List Int)\n(Items (list 1 2)).count",
				wantErr: "type Items has no message 'count'",
			},
			{
				name:    "protocol method cannot collide with built-in List message",
				code:    "protocol Size [a]\n    anno count [a] Int\nimpl Size (List a)\n    msg count [xs]\n        0",
				wantErr: "protocol message 'count' collides with built-in message 'count' on List",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := checkCode(t, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
			})
		}
	})
}
