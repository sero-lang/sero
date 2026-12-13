package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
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
				wantErr: "type Items has no function 'count'",
			},
			{
				name:    "protocol method cannot collide with built-in List message",
				code:    "protocol Size [a]\n    anno count [a] Int\nimpl Size (List a)\n    defn count [xs]\n        0",
				wantErr: "protocol function 'count' collides with built-in function 'count' on List",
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

	t.Run("HOFs: map, filter, reduce, and each static inference", func(t *testing.T) {
		cases := []struct {
			name string
			code string
			want string
		}{
			{
				name: "map with unannotated fn preserving type",
				code: `(list 1 2 3).map (fn [x] (+ x 1))`,
				want: "(List Int)",
			},
			{
				name: "map changing element type",
				code: `(list 1 2 3).map (fn [x] (x.to_str))`,
				want: "(List Str)",
			},
			{
				name: "map with Some constructor",
				code: `(list 1 2 3).map Some`,
				want: "(List (Option Int))",
			},
			{
				name: "map with bound method",
				code: `(list 1 2 3).map 10.+`,
				want: "(List Int)",
			},
			{
				name: "map with protocol method",
				code: `
protocol Printable [a]
    anno show [a] Str
impl Printable Int
    defn show [n]
        n.to_str
(list 1 2 3).map Printable.show
`,
				want: "(List Str)",
			},
			{
				name: "unbound List.map on empty list with typed fn",
				code: `
anno inc [Int] Int
defn inc [x] (+ x 1)
List.map '() inc
`,
				want: "(List Int)",
			},
			{
				name: "filter with unannotated predicate",
				code: `(list 1 2 3 4).filter (fn [x] (x.> 2))`,
				want: "(List Int)",
			},
			{
				name: "chained filter and map",
				code: `((list 1 2 3 4).filter (fn [x] (x.> 1))).map (fn [x] (x.to_str))`,
				want: "(List Str)",
			},
			{
				name: "reduce with anonymous fn",
				code: `(list 1 2 3).reduce 0 (fn [acc x] (+ acc x))`,
				want: "Int",
			},
			{
				name: "reduce with variadic builtin +",
				code: `(list 1 2 3).reduce 0 +`,
				want: "Int",
			},
			{
				name: "reduce with empty list accumulator upgrades to (List Int)",
				code: `(list 1 2 3).reduce '() (fn [acc x] (acc.conj (+ x 1)))`,
				want: "(List Int)",
			},
			{
				name: "reduce with None accumulator upgrades to (Option Int)",
				code: `(list 1 2 3).reduce None (fn [_ x] (Some x))`,
				want: "(Option Int)",
			},
			{
				name: "unbound List.reduce",
				code: `List.reduce (list 1 2 3) 0 +`,
				want: "Int",
			},
			{
				name: "each with Str println",
				code: `(list "a" "b" "c").each println`,
				want: "Nil",
			},
			{
				name: "each with anonymous fn returning Nil",
				code: `(list 1 2 3).each (fn [x] (println (x.to_str)))`,
				want: "Nil",
			},
			{
				name: "unbound List.each",
				code: `List.each (list "a" "b" "c") println`,
				want: "Nil",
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

	t.Run("HOF errors: arity, strict Bool filter, strict Nil each, accumulator mismatch, nominal isolation", func(t *testing.T) {
		cases := []struct {
			name    string
			code    string
			wantErr string
		}{
			{
				name:    "filter predicate must return Bool",
				code:    `(list 1 2 3).filter (fn [x] x)`,
				wantErr: "expected Bool, got Int",
			},
			{
				name:    "each callback must return Nil",
				code:    `(list 1 2 3).each (fn [x] (+ x 1))`,
				wantErr: "expected Nil, got Int",
			},
			{
				name:    "map callback wrong arity",
				code:    `(list 1 2 3).map (fn [a b] (+ a b))`,
				wantErr: "fn has 2 parameter(s)",
			},
			{
				name:    "reduce callback wrong arity",
				code:    `(list 1 2 3).reduce 0 (fn [x] x)`,
				wantErr: "fn has 1 parameter(s)",
			},
			{
				name:    "reduce callback mismatched accumulator return type",
				code:    `(list 1 2 3).reduce 0 (fn [acc x] (x.to_str))`,
				wantErr: "expected Int, got Str",
			},
			{
				name:    "map non-callable argument",
				code:    `(list 1 2 3).map 42`,
				wantErr: "List.map: argument 2: expected",
			},
			{
				name:    "strict nominal wrapper does not inherit List.map",
				code:    "type Items (List Int)\n(Items (list 1 2)).map (fn [x] x)",
				wantErr: "type Items has no function 'map'",
			},
			{
				name:    "protocol method cannot collide with built-in List.reduce",
				code:    "protocol Reducible [a]\n    anno reduce [a Int (Fn [Int Int] Int)] Int\nimpl Reducible (List Int)\n    defn reduce [xs init f]\n        init",
				wantErr: "protocol function 'reduce' collides with built-in function 'reduce' on List",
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
