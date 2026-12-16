package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOrdHashFloatMapTypechecking(t *testing.T) {
	t.Run("valid Float, Ord, Hash, Vec.sort, and Map static types", func(t *testing.T) {
		cases := []struct {
			name string
			code string
			want string
		}{
			{name: "negative int", code: `-42`, want: "Int"},
			{name: "float literal", code: `-3.14`, want: "Float"},
			{name: "float div", code: `1.0./ 0.0`, want: "Float"},
			{name: "float to_int", code: `3.5.to_int`, want: "(Option Int)"},
			{name: "int to_float", code: `5.to_float`, want: "Float"},
			{name: "str parse_float", code: `"3.14".parse_float`, want: "(Option Float)"},
			{name: "str from_codepoint", code: `Str.from_codepoint 65`, want: "(Option Str)"},
			{name: "Ord cmp", code: `"a".cmp "b"`, want: "Ordering"},
			{name: "Ord default <", code: `"a".< "b"`, want: "Bool"},
			{name: "Ord default min", code: `1.5.min 2.5`, want: "Float"},
			{name: "Vec.sort", code: `[3 1 2].sort`, want: "(Vec Int)"},
			{name: "Vec.sort_by", code: `[3 1 2].sort_by (fn [a b] (b.cmp a))`, want: "(Vec Int)"},
			{name: "Hash built-in", code: `"abc".hash`, want: "Int"},
			{name: "Hash struct", code: `{:a 1 :b "x"}.hash`, want: "Int"},
			{name: "Ord union", code: `def x (if true 1 "a")` + "\n" + `x.cmp x`, want: "Ordering"},
			{name: "Hash union", code: `def x (if true 1 "a")` + "\n" + `x.hash`, want: "Int"},
			{name: "Map.empty inferred via assoc", code: `(Map.empty).assoc "a" 1`, want: "(Map Str Int)"},
			{name: "Map parameterized empty", code: `((Map Str Int).empty)`, want: "(Map Str Int)"},
			{name: "Map.from", code: `Map.from [["a" 1] ["b" 2]]`, want: "(Map Str Int)"},
			{name: "Map.get", code: `(Map.from [["a" 1]]).get "a"`, want: "(Option Int)"},
			{name: "Map.entries", code: `(Map.from [["a" 1]]).entries`, want: "(Vec [Str Int])"},
			{name: "Map if branch join", code: `if true (Map.empty) (Map.from [["a" 1]])`, want: "(Map Str Int)"},
			{name: "Map Eq", code: `(Map.from [["a" 1]]).= (Map.empty)`, want: "Bool"},
			{name: "Map ToStr", code: `(Map.from [["a" 1]]).to_str`, want: "Str"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got, err := checkCode(t, tc.code)
				require.NoError(t, err)
				assert.Equal(t, tc.want, ast.TypeName(got))
			})
		}
	})

	t.Run("static rejections for Hash, Ord, Float, and Map", func(t *testing.T) {
		cases := []struct {
			name    string
			code    string
			wantErr string
		}{
			{
				name:    "Float does not implement Hash",
				code:    `1.5.hash`,
				wantErr: "Float does not implement function 'hash' (protocol Hash)",
			},
			{
				name:    "Map.from rejects Float keys",
				code:    `Map.from [[1.5 "a"]]`,
				wantErr: "Float does not satisfy constraint (Hash Float)",
			},
			{
				name:    "parameterized (Map Float Int).from rejects Float keys",
				code:    `(Map Float Int).from`,
				wantErr: "Float does not satisfy constraint (Hash Float)",
			},
			{
				name:    "Map does not implement Hash",
				code:    `(Map.from [["a" 1]]).hash`,
				wantErr: "does not implement function 'hash' (protocol Hash)",
			},
			{
				name:    "Map does not implement Ord",
				code:    `(Map.from [["a" 1]]).cmp (Map.from [["b" 2]])`,
				wantErr: "does not implement function 'cmp' (protocol Ord)",
			},
			{
				name: "Hash super-constraint requires Eq",
				code: `
type Opaque Int
impl Hash Opaque
    defn hash [x]
        0
`,
				wantErr: "impl Hash Opaque requires (Eq Opaque)",
			},
			{
				name: "Vec.sort rejects non-Ord elements",
				code: `
type NoOrd Int
[(NoOrd 1) (NoOrd 2)].sort
`,
				wantErr: "NoOrd does not satisfy constraint (Ord NoOrd)",
			},
			{
				name:    "Map associated method rejected on value receiver",
				code:    `(Map.from [["a" 1]]).empty`,
				wantErr: "Map.empty is an associated function; call Map.empty instead of on a value",
			},
			{
				name:    "Map assoc rejects wrong key type",
				code:    `((Map Str Int).empty).assoc 123 456`,
				wantErr: "expected Str, got Int",
			},
			{
				name:    "Map assoc rejects wrong value type",
				code:    `((Map Str Int).empty).assoc "a" "wrong"`,
				wantErr: "expected Int, got Str",
			},
			{
				name:    "Hash union with Float variant rejected",
				code:    "def x (if true 1 1.5)\nx.hash",
				wantErr: "(Union Int Float) does not implement function 'hash' (protocol Hash)",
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
