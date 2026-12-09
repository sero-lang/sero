package typechecker

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVecMethodsStaticTypesAndSelectors(t *testing.T) {
	t.Run("unbound Vec.<msg>, alias.<msg>, and Empty.empty? signatures", func(t *testing.T) {
		cases := []struct {
			name string
			code string
			want string
		}{
			{name: "Vec.count", code: `Vec.count`, want: "(Fn [(Vec a)] Int)"},
			{name: "Vec.nth", code: `Vec.nth`, want: "(Fn [(Vec a) Int] (Option a))"},
			{name: "Vec.assoc", code: `Vec.assoc`, want: "(Fn [(Vec a) Int a] (Option (Vec a)))"},
			{name: "Vec.conj", code: `Vec.conj`, want: "(Fn [(Vec a) a] (Vec a))"},
			{name: "Vec.first", code: `Vec.first`, want: "(Fn [(Vec a)] (Option a))"},
			{name: "Vec.rest", code: `Vec.rest`, want: "(Fn [(Vec a)] (Vec a))"},
			{name: "Vec.last", code: `Vec.last`, want: "(Fn [(Vec a)] (Option a))"},
			{name: "Vec.peek", code: `Vec.peek`, want: "(Fn [(Vec a)] (Option a))"},
			{name: "Vec.pop", code: `Vec.pop`, want: "(Fn [(Vec a)] (Option (Vec a)))"},
			{name: "Vec.concat", code: `Vec.concat`, want: "(Fn [(Vec a) (Vec a)] (Vec a))"},
			{name: "Vec.reverse", code: `Vec.reverse`, want: "(Fn [(Vec a)] (Vec a))"},
			{name: "Vec.take", code: `Vec.take`, want: "(Fn [(Vec a) Int] (Vec a))"},
			{name: "Vec.drop", code: `Vec.drop`, want: "(Fn [(Vec a) Int] (Vec a))"},
			{name: "Vec.subvec", code: `Vec.subvec`, want: "(Fn [(Vec a) Int Int] (Option (Vec a)))"},
			{name: "Vec.to_list", code: `Vec.to_list`, want: "(Fn [(Vec a)] (List a))"},
			{name: "Vec.empty?", code: `Vec.empty?`, want: "(Fn [(Vec a)] Bool)"},
			{name: "Empty.empty?", code: `Empty.empty?`, want: "(ProtocolMethod Empty.empty?)"},
			{name: "alias Ints.conj", code: "alias Ints (Vec Int)\nInts.conj", want: "(Fn [(Vec Int) Int] (Vec Int))"},
			{name: "alias Ints.count", code: "alias Ints (Vec Int)\nInts.count", want: "(Fn [(Vec Int)] Int)"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got, err := checkCode(t, tc.code)
				require.NoError(t, err)
				assert.Equal(t, tc.want, ast.TypeName(got))
			})
		}
	})

	t.Run("bound v.<msg> signatures across concrete, empty, heterogeneous, and generic receivers", func(t *testing.T) {
		cases := []struct {
			name string
			code string
			want string
		}{
			{name: "concrete count", code: `let f [1 2].count`, want: "(Fn [] Int)"},
			{name: "bare concrete count auto-calls", code: `[1 2].count`, want: "Int"},
			{name: "empty count", code: `let f [].count`, want: "(Fn [] Int)"},
			{name: "bare empty count auto-calls", code: `[].count`, want: "Int"},
			{name: "concrete empty?", code: `let f [1 2].empty?`, want: "(Fn [] Bool)"},
			{name: "bare concrete empty? auto-calls", code: `[1 2].empty?`, want: "Bool"},
			{name: "empty empty?", code: `let f [].empty?`, want: "(Fn [] Bool)"},
			{name: "bare empty empty? auto-calls", code: `[].empty?`, want: "Bool"},
			{name: "concrete nth", code: `[1 2].nth`, want: "(Fn [Int] (Option Int))"},
			{name: "empty nth", code: `[].nth`, want: "(Fn [Int] (Option _))"},
			{name: "concrete assoc", code: `[1 2].assoc`, want: "(Fn [Int Int] (Option (Vec Int)))"},
			{name: "empty assoc", code: `[].assoc`, want: "(Fn [Int a] (Option (Vec a)))"},
			{name: "concrete conj", code: `[1 2].conj`, want: "(Fn [Int] (Vec Int))"},
			{name: "empty conj", code: `[].conj`, want: "(Fn [a] (Vec a))"},
			{name: "concrete first", code: `[1 2].first`, want: "(Option Int)"},
			{name: "empty first", code: `[].first`, want: "(Option _)"},
			{name: "concrete rest", code: `[1 2].rest`, want: "(Vec Int)"},
			{name: "concrete last", code: `[1 2].last`, want: "(Option Int)"},
			{name: "concrete peek", code: `[1 2].peek`, want: "(Option Int)"},
			{name: "concrete pop", code: `[1 2].pop`, want: "(Option (Vec Int))"},
			{name: "concrete concat", code: `[1 2].concat [3 4]`, want: "(Vec Int)"},
			{name: "empty receiver concat", code: `[].concat [1 2]`, want: "(Vec Int)"},
			{name: "empty arg concat", code: `[1 2].concat []`, want: "(Vec Int)"},
			{name: "concrete reverse", code: `[1 2].reverse`, want: "(Vec Int)"},
			{name: "concrete take", code: `[1 2].take 1`, want: "(Vec Int)"},
			{name: "concrete drop", code: `[1 2].drop 1`, want: "(Vec Int)"},
			{name: "concrete subvec", code: `[1 2 3].subvec 0 2`, want: "(Option (Vec Int))"},
			{name: "concrete to_list", code: `[1 2].to_list`, want: "(List Int)"},
			{name: "heterogeneous conj", code: `[1 "a"].conj`, want: "(Fn [(Union Int Str)] (Vec (Union Int Str)))"},
			{name: "heterogeneous nth", code: `[1 "a"].nth`, want: "(Fn [Int] (Option (Union Int Str)))"},
			{
				name: "rigid generic (Vec a) bound conj",
				code: "anno f [(Vec a)] (Fn [a] (Vec a))\ndefn f [v]\n    v.conj\nf",
				want: "(Fn [(Vec a)] (Fn [a] (Vec a)))",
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

	t.Run("direct calls, bare 0-arg calls, union receivers, match narrowing, and HOFs", func(t *testing.T) {
		code := `
anno map_list [(Fn [a] b) (List a)] (List b)
defn map_list [f xs]
    '()

anno is_empty_generic [a] Bool
    where (Empty a)
defn is_empty_generic [x]
    x.empty?

anno is_empty_vec [(Vec a)] Bool
defn is_empty_vec [v]
    v.empty?

anno conj_all [(Vec a) a] (Vec a)
defn conj_all [v x]
    v.conj x

anno nth_or [a (Vec a) Int] a
defn nth_or [fallback v idx]
    match (v.nth idx)
        None
            fallback
        (Some val)
            val

anno update_or_keep [(Vec a) Int a] (Vec a)
defn update_or_keep [v idx val]
    match (v.assoc idx val)
        None
            v
        (Some updated)
            updated

anno bare_count [(Vec Int)] Int
defn bare_count [v]
    v.count

anno bare_empty [(Vec Int)] Bool
defn bare_empty [v]
    v.empty?

let u (if true [1 2] [1 2 3])
let u_count (u.count)
let u_conj (u.conj 4)
let u_empty (u.empty?)

let e_count ([].count)
let e_empty ([].empty?)
let e_nth ([].nth 0)
let e_conj ([].conj "hi")
let e_assoc ([].assoc 0 42)

alias FnVec (Vec (Fn [Int] Int))
let fs (FnVec [])
let fs2 (fs.conj (fn [x] (+ x 1)))
let fs3 (fs2.assoc 0 (fn [x] (+ x 2)))

let m1 (map_list Vec.count (list [1] [2 3]))
let m2 (map_list Empty.empty? (list [1] [2 3]))
let m3 (is_empty_generic [1 2])
let m4 (is_empty_vec (conj_all [1 2] 3))
let g1 (nth_or 0 [10 20] 1)
let up1 (update_or_keep [10 20] 0 99)
let b1 (bare_count up1)
let b2 (bare_empty u_conj)
let b3 (Vec.empty? e_conj)
let f0 [1 2].count
let f0_copy f0
let f0_res
    f0
let f0_paren (f0)
let g0 [].nth
let g0_res (g0 0)
[u_count u_empty e_count e_empty g1 b1 b2 b3 f0_copy f0_res f0_paren e_nth g0_res]
`
		got, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "[Int Bool Int Bool Int Int Bool Bool (Fn [] Int) Int Int (Option _) (Option _)]", ast.TypeName(got))
	})

	t.Run("errors: type mismatches, nominal isolation, and protocol collision", func(t *testing.T) {
		cases := []struct {
			name    string
			code    string
			wantErr string
		}{
			{
				name:    "conj wrong element type",
				code:    `[1 2].conj "bad"`,
				wantErr: "expected Int, got Str",
			},
			{
				name:    "nth non-Int index",
				code:    `[1 2].nth "0"`,
				wantErr: "expected Int, got Str",
			},
			{
				name:    "assoc wrong element type",
				code:    `[1 2].assoc 0 "bad"`,
				wantErr: "expected Int, got Str",
			},
			{
				name:    "assoc wrong index type",
				code:    `[1 2].assoc "0" 1`,
				wantErr: "expected Int, got Str",
			},
			{
				name:    "concat mismatched element types",
				code:    `[1 2].concat ["a"]`,
				wantErr: "Vec.concat: argument 2: expected Int, got Str",
			},
			{
				name:    "bound conj wrong element type",
				code:    "let p [1 2].conj\np \"bad\"",
				wantErr: "expected Int, got Str",
			},
			{
				name:    "alias conj wrong element type",
				code:    "alias Ints (Vec Int)\nInts.conj [1 2] \"bad\"",
				wantErr: "expected Int, got Str",
			},
			{
				name:    "heterogeneous conj incompatible type",
				code:    `[1 "a"].conj true`,
				wantErr: "expected (Union Int Str), got Bool",
			},
			{
				name:    "too many arguments to count",
				code:    `[1 2].count 1`,
				wantErr: "Vec.count: expected 1 arguments, got 2",
			},
			{
				name:    "strict nominal wrapper does not inherit Vec.count",
				code:    "type Scores (Vec Int)\n(Scores [1 2]).count",
				wantErr: "type Scores has no message 'count'",
			},
			{
				name:    "strict nominal wrapper does not inherit Empty",
				code:    "type Scores (Vec Int)\n(Scores [1 2]).empty?",
				wantErr: "Scores does not implement message 'empty?' (protocol Empty)",
			},
			{
				name:    "bare Expr cannot call Vec.count without narrowing",
				code:    "anno f [Expr] Int\ndefn f [e]\n    e.count",
				wantErr: "type Expr has no message 'count'",
			},
			{
				name:    "protocol method cannot collide with built-in Vec message",
				code:    "protocol Length [a]\n    anno count [a] Int\nimpl Length (Vec a)\n    msg count [v]\n        0",
				wantErr: "protocol message 'count' collides with built-in message 'count' on Vec",
			},
			{
				name:    "protocol method cannot collide on VecLiteralType",
				code:    "protocol Length [a]\n    anno conj [a Int] a\nimpl Length [Int Int]\n    msg conj [v x]\n        v",
				wantErr: "protocol message 'conj' collides with built-in message 'conj' on Vec",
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
