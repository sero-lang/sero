package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFieldAccessTypeChecking(t *testing.T) {
	t.Run("nominal, generic, and unnamed struct get and set return exact static types", func(t *testing.T) {
		code := `
struct Address {:city Str}
struct User {:name Str :age Int :addr Address}
struct Box [t] {:val t}

def u (User {:name "alice" :age 30 :addr (Address {:city "Sydney"})})
def u2 (:age (:name u "bob") 31)
def city (:city (:addr u2))
def b (Box {:val 42})
def b2 (:val b 99)
def raw {:k "ok" :n 1}
def raw2 (:n raw 2)
def bare_kw
    :still_keyword

[city (:val b2) (:k raw2) (:n raw2) bare_kw]
`
		got, err := checkSelectorCode(t, newTestTypeEnv(), nil, code)
		require.NoError(t, err)
		assert.Equal(t, "[Str Int Str Int Keyword]", ast.TypeName(got))
	})

	t.Run("bidirectional inference works for setter values including None, empty Vec, and fn", func(t *testing.T) {
		code := `
struct Cfg {
    :tags (Vec Str)
    :env (Option Str)
    :cb (Fn [Int] Int)
}

def c (Cfg {:tags ["a"] :env (Some "prod") :cb (fn [x] (x.+ 1))})
def c1 (:tags c [])
def c2 (:env c1 None)
def c3 (:cb c2 (fn [x] (x.+ 10)))
(:cb c3) 5
`
		got, err := checkSelectorCode(t, newTestTypeEnv(), nil, code)
		require.NoError(t, err)
		assert.Equal(t, ast.AIntType, got)
	})

	t.Run("rejects invalid keyword-first field access and old receiver-first syntax", func(t *testing.T) {
		cases := []struct {
			name    string
			code    string
			wantErr string
		}{
			{
				name:    "zero arguments in parens",
				code:    `(:name)`,
				wantErr: ":name takes 1 or 2 arguments (struct [value])",
			},
			{
				name: "too many arguments",
				code: `
struct User {:name Str}
def u (User {:name "a"})
:name u "b" "c"
`,
				wantErr: ":name takes 1 or 2 arguments (struct [value])",
			},
			{
				name:    "non-struct receiver",
				code:    `:name 42`,
				wantErr: ":name: expected a struct, got Int",
			},
			{
				name: "Map receiver rejected",
				code: `
def m (Map.from [[:name "alice"]])
:name m
`,
				wantErr: ":name: expected a struct, got (Map Keyword Str)",
			},
			{
				name: "missing field on nominal struct",
				code: `
struct User {:name Str}
def u (User {:name "a"})
:age u
`,
				wantErr: "field :age does not exist on User",
			},
			{
				name: "missing field on unnamed struct",
				code: `
def s {:name "a"}
:age s
`,
				wantErr: "field :age does not exist on {:name Str}",
			},
			{
				name: "setter type mismatch",
				code: `
struct User {:age Int}
def u (User {:age 1})
:age u "nope"
`,
				wantErr: "field :age: expected Int, got Str",
			},
			{
				name: "untyped Struct rejected",
				code: `
anno read_id [Struct] Expr
defn read_id [s]
    :id s
`,
				wantErr: "cannot access fields on untyped Struct; use a concrete struct type",
			},
			{
				name: "dynamic keyword variable rejected",
				code: `
struct User {:age Int}
def u (User {:age 1})
def k :age
k u
`,
				wantErr: "struct field access requires a keyword literal (e.g. (:field s))",
			},
			{
				name: "old receiver-first nominal struct syntax rejected with migration hint",
				code: `
struct User {:age Int}
def u (User {:age 1})
u :age
`,
				wantErr: "u is not callable; use (:field s) for field access",
			},
			{
				name: "old receiver-first unnamed struct syntax rejected with migration hint",
				code: `
def s {:age 1}
s :age
`,
				wantErr: "s is not callable; use (:field s) for field access",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := checkSelectorCode(t, newTestTypeEnv(), nil, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
			})
		}
	})
}
