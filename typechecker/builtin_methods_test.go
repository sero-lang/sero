package typechecker

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuiltinStrIntBoolStructMethods(t *testing.T) {
	cases := []struct {
		name string
		code string
		want string
	}{
		{name: "Str.len call", code: `"hello".len`, want: "Int"},
		{name: "Str.starts_with? call", code: `"--port".starts_with? "--"`, want: "Bool"},
		{name: "Str.ends_with? call", code: `"foo.x".ends_with? ".x"`, want: "Bool"},
		{name: "Str.contains? call", code: `"a=b".contains? "="`, want: "Bool"},
		{name: "Str.trim call", code: `" hi ".trim`, want: "Str"},
		{name: "Str.trim_prefix call", code: `"--port".trim_prefix "--"`, want: "Str"},
		{name: "Str.trim_suffix call", code: `"a.x".trim_suffix ".x"`, want: "Str"},
		{name: "Str.replace call", code: `"dry-run".replace "-" "_"`, want: "Str"},
		{name: "Str.split call", code: `"a,b".split ","`, want: "(Vec Str)"},
		{name: "Str.split_once call", code: `"a=b".split_once "="`, want: "(Union Nil [Str Str])"},
		{name: "Str.slice call", code: `"hello".slice 0 2`, want: "(Union Nil Str)"},
		{name: "Str.upper call", code: `"abc".upper`, want: "Str"},
		{name: "Str.lower call", code: `"ABC".lower`, want: "Str"},
		{name: "Str.parse_int call", code: `"42".parse_int`, want: "(Union Nil Int)"},
		{name: "unbound Str.trim", code: `let f Str.trim`, want: "(Fn [Str] Str)"},
		{name: "bound Str.starts_with?", code: `let f "--port".starts_with?`, want: "(Fn [Str] Bool)"},
		{name: "Int.+ call", code: `5.+ 2`, want: "Int"},
		{name: "Int.- call", code: `5.- 2`, want: "Int"},
		{name: "Int.< call", code: `1.< 2`, want: "Bool"},
		{name: "Int.<= call", code: `2.<= 2`, want: "Bool"},
		{name: "Int.> call", code: `3.> 2`, want: "Bool"},
		{name: "Int.>= call", code: `2.>= 2`, want: "Bool"},
		{name: "unbound Int.-", code: `let f Int.-`, want: "(Fn [Int Int] Int)"},
		{name: "bound 1.<", code: `let f 1.<`, want: "(Fn [Int] Bool)"},
		{name: "Bool.not call", code: `true.not`, want: "Bool"},
		{name: "Bool.not unbound", code: `let f Bool.not`, want: "(Fn [Bool] Bool)"},
		{name: "Struct.entries call", code: `{:a 1 :b "x"}.entries`, want: "(List [Keyword Any])"},
		{name: "Struct.entries unbound", code: `let f Struct.entries`, want: "(Fn [Struct] (List [Keyword Any]))"},
		{name: "Symbol from Str", code: `Symbol "DeployArgs"`, want: "Symbol"},
		{name: "Symbol from Symbol", code: `Symbol 'foo`, want: "Symbol"},
		{name: "Keyword from Str", code: `Keyword "dry_run"`, want: "Keyword"},
		{name: "Keyword from Keyword", code: `Keyword :dry_run`, want: "Keyword"},
		{name: "Struct from list of pairs", code: `Struct (list [:a 1] [:b "hi"])`, want: "Struct"},
		{name: "Struct from empty list", code: `Struct '()`, want: "Struct"},
		{name: "Struct round-trip entries", code: `Struct ({:a 1 :b "x"}.entries)`, want: "Struct"},
		{name: "quasiquote vector type", code: "let x 1\n`[1 ~x]", want: "Vec"},
		{name: "quasiquote struct type", code: "let x 1\n`{:a ~x}", want: "Struct"},
		{name: "gensym type", code: `gensym "opts"`, want: "Symbol"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := checkCode(t, tc.code)
			require.NoError(t, err)
			assert.Equal(t, tc.want, ast.TypeName(got))
		})
	}
}

func TestBuiltinMethodsErrorsAndNominalIsolation(t *testing.T) {
	cases := []struct {
		name    string
		code    string
		wantSub string
	}{
		{
			name:    "Str.slice wrong arg type",
			code:    `"hello".slice "0" 2`,
			wantSub: "Str.slice: argument 2: expected Int, got Str",
		},
		{
			name:    "Int.- wrong arg type",
			code:    `5.- "2"`,
			wantSub: "Int.-: argument 2: expected Int, got Str",
		},
		{
			name:    "Int.< wrong arg type",
			code:    `1.< "2"`,
			wantSub: "Int.<: argument 2: expected Int, got Str",
		},
		{
			name:    "Bool.not extra arg rejected",
			code:    `true.not false`,
			wantSub: "Bool.not: expected 1 arguments, got 2",
		},
		{
			name:    "nominal Int wrapper does not inherit Int.-",
			code:    "type Port Int\n(Port 80).- (Port 1)",
			wantSub: "type Port has no message '-'",
		},
		{
			name:    "nominal Str wrapper does not inherit Str.len",
			code:    "type Label Str\n(Label \"a\").len",
			wantSub: "type Label has no message 'len'",
		},
		{
			name:    "nominal Bool wrapper does not inherit Bool.not",
			code:    "type Flag Bool\n(Flag true).not",
			wantSub: "type Flag has no message 'not'",
		},
		{
			name:    "nominal struct does not inherit Struct.entries",
			code:    "struct User {:name Str}\n(User {:name \"a\"}).entries",
			wantSub: "type User has no message 'entries'",
		},
		{
			name:    "protocol impl colliding with built-in Int.- rejected",
			code:    "protocol Sub [a]\n    anno - [a a] a\nimpl Sub Int\n    msg - [a b]\n        a.- b",
			wantSub: "protocol message '-' collides with built-in message '-' on Int",
		},
		{
			name:    "protocol impl colliding with built-in Bool.not rejected",
			code:    "protocol Invert [a]\n    anno not [a] a\nimpl Invert Bool\n    msg not [b]\n        b.not",
			wantSub: "protocol message 'not' collides with built-in message 'not' on Bool",
		},
		{
			name:    "Symbol rejects Int",
			code:    `Symbol 42`,
			wantSub: "Symbol: cannot construct Symbol from Int (expected Symbol or Str)",
		},
		{
			name:    "Keyword rejects Int",
			code:    `Keyword 42`,
			wantSub: "Keyword: cannot construct Keyword from Int (expected Keyword or Str)",
		},
		{
			name:    "Struct rejects non-keyword pair list",
			code:    `Struct (list ["a" 1])`,
			wantSub: "Struct: cannot construct Struct from (List [Str Int]) (expected Struct or (List [Keyword Any]))",
		},
		{
			name:    "unquote outside quasiquote in struct literal rejected",
			code:    "let x 1\n{:a ~x}",
			wantSub: "unquote '~' can only be used inside quasiquote",
		},
		{
			name:    "undeclared variable inside vector quasiquote unquote rejected",
			code:    "`[1 ~missing_var]",
			wantSub: "Undeclared symbol missing_var",
		},
		{
			name:    "undeclared variable inside struct quasiquote unquote rejected",
			code:    "`{:a ~missing_var}",
			wantSub: "Undeclared symbol missing_var",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := checkCode(t, tc.code)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantSub)
		})
	}
}
