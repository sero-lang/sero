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
			{name: "Vec.len", code: `Vec.len`, want: "(Fn [(Vec a)] Int)"},
			{name: "Vec.get", code: `Vec.get`, want: "(Fn [(Vec a) Int] (Option a))"},
			{name: "Vec.set", code: `Vec.set`, want: "(Fn [(Vec a) Int a] (Option (Vec a)))"},
			{name: "Vec.push", code: `Vec.push`, want: "(Fn [(Vec a) a] (Vec a))"},
			{name: "Vec.empty?", code: `Vec.empty?`, want: "(Fn [(Vec a)] Bool)"},
			{name: "Empty.empty?", code: `Empty.empty?`, want: "(ProtocolMethod Empty.empty?)"},
			{name: "alias Ints.push", code: "alias Ints (Vec Int)\nInts.push", want: "(Fn [(Vec Int) Int] (Vec Int))"},
			{name: "alias Ints.len", code: "alias Ints (Vec Int)\nInts.len", want: "(Fn [(Vec Int)] Int)"},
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
			{name: "concrete len", code: `let f [1 2].len`, want: "(Fn [] Int)"},
			{name: "bare concrete len auto-calls", code: `[1 2].len`, want: "Int"},
			{name: "empty len", code: `let f [].len`, want: "(Fn [] Int)"},
			{name: "bare empty len auto-calls", code: `[].len`, want: "Int"},
			{name: "concrete empty?", code: `let f [1 2].empty?`, want: "(Fn [] Bool)"},
			{name: "bare concrete empty? auto-calls", code: `[1 2].empty?`, want: "Bool"},
			{name: "empty empty?", code: `let f [].empty?`, want: "(Fn [] Bool)"},
			{name: "bare empty empty? auto-calls", code: `[].empty?`, want: "Bool"},
			{name: "concrete get", code: `[1 2].get`, want: "(Fn [Int] (Option Int))"},
			{name: "empty get", code: `[].get`, want: "(Fn [Int] (Option _))"},
			{name: "concrete set", code: `[1 2].set`, want: "(Fn [Int Int] (Option (Vec Int)))"},
			{name: "empty set", code: `[].set`, want: "(Fn [Int a] (Option (Vec a)))"},
			{name: "concrete push", code: `[1 2].push`, want: "(Fn [Int] (Vec Int))"},
			{name: "empty push", code: `[].push`, want: "(Fn [a] (Vec a))"},
			{name: "heterogeneous push", code: `[1 "a"].push`, want: "(Fn [(Union Int Str)] (Vec (Union Int Str)))"},
			{name: "heterogeneous get", code: `[1 "a"].get`, want: "(Fn [Int] (Option (Union Int Str)))"},
			{
				name: "rigid generic (Vec a) bound push",
				code: "anno f [(Vec a)] (Fn [a] (Vec a))\ndefn f [v]\n    v.push\nf",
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

anno push_all [(Vec a) a] (Vec a)
defn push_all [v x]
    v.push x

anno get_or [a (Vec a) Int] a
defn get_or [fallback v idx]
    match (v.get idx)
        None
            fallback
        (Some val)
            val

anno update_or_keep [(Vec a) Int a] (Vec a)
defn update_or_keep [v idx val]
    match (v.set idx val)
        None
            v
        (Some updated)
            updated

anno bare_len [(Vec Int)] Int
defn bare_len [v]
    v.len

anno bare_empty [(Vec Int)] Bool
defn bare_empty [v]
    v.empty?

let u (if true [1 2] [1 2 3])
let u_len (u.len)
let u_push (u.push 4)
let u_empty (u.empty?)

let e_len ([].len)
let e_empty ([].empty?)
let e_get ([].get 0)
let e_push ([].push "hi")
let e_set ([].set 0 42)

alias FnVec (Vec (Fn [Int] Int))
let fs (FnVec [])
let fs2 (fs.push (fn [x] (+ x 1)))
let fs3 (fs2.set 0 (fn [x] (+ x 2)))

let m1 (map_list Vec.len (list [1] [2 3]))
let m2 (map_list Empty.empty? (list [1] [2 3]))
let m3 (is_empty_generic [1 2])
let m4 (is_empty_vec (push_all [1 2] 3))
let g1 (get_or 0 [10 20] 1)
let up1 (update_or_keep [10 20] 0 99)
let b1 (bare_len up1)
let b2 (bare_empty u_push)
let b3 (Vec.empty? e_push)
let f0 [1 2].len
let f0_copy f0
let f0_res
    f0
let f0_paren (f0)
let g0 [].get
let g0_res (g0 0)
[u_len u_empty e_len e_empty g1 b1 b2 b3 f0_copy f0_res f0_paren e_get g0_res]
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
				name:    "push wrong element type",
				code:    `[1 2].push "bad"`,
				wantErr: "expected Int, got Str",
			},
			{
				name:    "get non-Int index",
				code:    `[1 2].get "0"`,
				wantErr: "expected Int, got Str",
			},
			{
				name:    "set wrong element type",
				code:    `[1 2].set 0 "bad"`,
				wantErr: "expected Int, got Str",
			},
			{
				name:    "set wrong index type",
				code:    `[1 2].set "0" 1`,
				wantErr: "expected Int, got Str",
			},
			{
				name:    "bound push wrong element type",
				code:    "let p [1 2].push\np \"bad\"",
				wantErr: "expected Int, got Str",
			},
			{
				name:    "alias push wrong element type",
				code:    "alias Ints (Vec Int)\nInts.push [1 2] \"bad\"",
				wantErr: "expected Int, got Str",
			},
			{
				name:    "heterogeneous push incompatible type",
				code:    `[1 "a"].push true`,
				wantErr: "expected (Union Int Str), got Bool",
			},
			{
				name:    "too many arguments to len",
				code:    `[1 2].len 1`,
				wantErr: "Vec.len: expected 1 arguments, got 2",
			},
			{
				name:    "strict nominal wrapper does not inherit Vec.len",
				code:    "type Scores (Vec Int)\n(Scores [1 2]).len",
				wantErr: "type Scores has no message 'len'",
			},
			{
				name:    "strict nominal wrapper does not inherit Empty",
				code:    "type Scores (Vec Int)\n(Scores [1 2]).empty?",
				wantErr: "Scores does not implement message 'empty?' (protocol Empty)",
			},
			{
				name:    "bare Expr cannot call Vec.len without narrowing",
				code:    "anno f [Expr] Int\ndefn f [e]\n    e.len",
				wantErr: "type Expr has no message 'len'",
			},
			{
				name:    "protocol method cannot collide with built-in Vec message",
				code:    "protocol Length [a]\n    anno len [a] Int\nimpl Length (Vec a)\n    msg len [v]\n        0",
				wantErr: "protocol message 'len' collides with built-in message 'len' on Vec",
			},
			{
				name:    "protocol method cannot collide on VecLiteralType",
				code:    "protocol Length [a]\n    anno push [a Int] a\nimpl Length [Int Int]\n    msg push [v x]\n        v",
				wantErr: "protocol message 'push' collides with built-in message 'push' on Vec",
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
