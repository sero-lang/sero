package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuiltinStrIntBoolStructMethods(t *testing.T) {
	cases := []struct {
		name string
		code string
		want string
	}{
		{name: "Str.count call", code: `"hello".count`, want: "Int"},
		{name: "Str.starts_with? call", code: `"--port".starts_with? "--"`, want: "Bool"},
		{name: "Str.ends_with? call", code: `"foo.sr".ends_with? ".sr"`, want: "Bool"},
		{name: "Str.includes? call", code: `"a=b".includes? "="`, want: "Bool"},
		{name: "Str.blank? call", code: `" ".blank?`, want: "Bool"},
		{name: "Str.trim call", code: `" hi ".trim`, want: "Str"},
		{name: "Str.trim_prefix call", code: `"--port".trim_prefix "--"`, want: "Str"},
		{name: "Str.trim_suffix call", code: `"a.sr".trim_suffix ".sr"`, want: "Str"},
		{name: "Str.replace call", code: `"dry-run".replace "-" "_"`, want: "Str"},
		{name: "Str.split call", code: `"a,b".split ","`, want: "(Vec Str)"},
		{name: "Str.split_once call", code: `"a=b".split_once "="`, want: "(Option [Str Str])"},
		{name: "Str.split_lines call", code: `"a\nb".split_lines`, want: "(Vec Str)"},
		{name: "Str.subs call", code: `"hello".subs 0 2`, want: "(Option Str)"},
		{name: "Str.upper_case call", code: `"abc".upper_case`, want: "Str"},
		{name: "Str.lower_case call", code: `"ABC".lower_case`, want: "Str"},
		{name: "Str.parse_int call", code: `"42".parse_int`, want: "(Option Int)"},
		{name: "Str.concat call", code: `"a".concat "b"`, want: "Str"},
		{name: "Str.index_of call", code: `"abc".index_of "b"`, want: "(Option Int)"},
		{name: "Str.join call", code: `",".join ["a" "b"]`, want: "Str"},
		{name: "Str.reverse call", code: `"abc".reverse`, want: "Str"},
		{name: "Option.some? call", code: `(Some 1).some?`, want: "Bool"},
		{name: "Option.none? call", code: `None.none?`, want: "Bool"},
		{name: "Option.unwrap_or Some", code: `(Some 1).unwrap_or 0`, want: "Int"},
		{name: "Option.unwrap_or None", code: `None.unwrap_or 42`, want: "Int"},
		{name: "unbound Option.some?", code: `Option.some?`, want: "(Fn [(Option a)] Bool)"},
		{name: "unbound Option.none?", code: `Option.none?`, want: "(Fn [(Option a)] Bool)"},
		{name: "unbound Option.unwrap_or", code: `Option.unwrap_or`, want: "(Fn [(Option a) a] a)"},
		{name: "bound None.unwrap_or", code: `let f None.unwrap_or`, want: "(Fn [a] a)"},
		{name: "bound (Some 1).unwrap_or", code: `let f (Some 1).unwrap_or`, want: "(Fn [Int] Int)"},
		{name: "Result.ok? call", code: `(Ok 1).ok?`, want: "Bool"},
		{name: "Result.error? call", code: `(Error "x").error?`, want: "Bool"},
		{name: "Result.unwrap_or Ok", code: `(Ok 1).unwrap_or 0`, want: "Int"},
		{name: "Result.unwrap_or Error", code: `(Error "x").unwrap_or 42`, want: "Int"},
		{name: "unbound Result.ok?", code: `Result.ok?`, want: "(Fn [(Result t e)] Bool)"},
		{name: "unbound Result.error?", code: `Result.error?`, want: "(Fn [(Result t e)] Bool)"},
		{name: "unbound Result.unwrap_or", code: `Result.unwrap_or`, want: "(Fn [(Result t e) t] t)"},
		{name: "bound (Error \"x\").unwrap_or", code: `let f (Error "x").unwrap_or`, want: "(Fn [t] t)"},
		{name: "bound (Ok 1).unwrap_or", code: `let f (Ok 1).unwrap_or`, want: "(Fn [Int] Int)"},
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
		{name: "Struct.entries call", code: `{:a 1 :b "x"}.entries`, want: "(List [Keyword Expr])"},
		{name: "Struct.entries unbound", code: `let f Struct.entries`, want: "(Fn [Struct] (List [Keyword Expr]))"},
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
			name:    "Str.subs wrong arg type",
			code:    `"hello".subs "0" 2`,
			wantSub: "Str.subs: argument 2: expected Int, got Str",
		},
		{
			name:    "Str.join wrong arg type",
			code:    `",".join [1 2]`,
			wantSub: "Str.join: argument 2: expected (Vec Str), got [Int Int]",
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
			name:    "Option.unwrap_or wrong fallback type",
			code:    `(Some 1).unwrap_or "nope"`,
			wantSub: "Option.unwrap_or: argument 2: expected Int, got Str",
		},
		{
			name:    "Result.unwrap_or wrong fallback type",
			code:    `(Ok 1).unwrap_or "nope"`,
			wantSub: "Result.unwrap_or: argument 2: expected Int, got Str",
		},
		{
			name:    "Option.some? extra arg rejected",
			code:    `(Some 1).some? 2`,
			wantSub: "Option.some?: expected 1 arguments, got 2",
		},
		{
			name:    "Result.ok? extra arg rejected",
			code:    `(Ok 1).ok? 2`,
			wantSub: "Result.ok?: expected 1 arguments, got 2",
		},
		{
			name:    "nominal Int wrapper does not inherit Int.-",
			code:    "type Port Int\n(Port 80).- (Port 1)",
			wantSub: "type Port has no function '-'",
		},
		{
			name:    "nominal Str wrapper does not inherit Str.count",
			code:    "type Label Str\n(Label \"a\").count",
			wantSub: "type Label has no function 'count'",
		},
		{
			name:    "nominal Bool wrapper does not inherit Bool.not",
			code:    "type Flag Bool\n(Flag true).not",
			wantSub: "type Flag has no function 'not'",
		},
		{
			name:    "nominal struct does not inherit Struct.entries",
			code:    "struct User {:name Str}\n(User {:name \"a\"}).entries",
			wantSub: "type User has no function 'entries'",
		},
		{
			name:    "protocol impl colliding with built-in Int.- rejected",
			code:    "protocol Sub [a]\n    anno - [a a] a\nimpl Sub Int\n    defn - [a b]\n        a.- b",
			wantSub: "protocol function '-' collides with built-in function '-' on Int",
		},
		{
			name:    "protocol impl colliding with built-in Bool.not rejected",
			code:    "protocol Invert [a]\n    anno not [a] a\nimpl Invert Bool\n    defn not [b]\n        b.not",
			wantSub: "protocol function 'not' collides with built-in function 'not' on Bool",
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
			wantSub: "Struct: cannot construct Struct from (List [Str Int]) (expected Struct or (List [Keyword Expr]))",
		},
		{
			name:    "unnamed struct with nominal field cannot call Struct.entries or widen to Expr",
			code:    "struct User {:name Str}\n{:u (User {:name \"a\"})}.entries",
			wantSub: "expected Struct, got {:u User}",
		},
		{
			name:    "Struct constructor rejects nominal value in pairs",
			code:    "struct User {:name Str}\nStruct (list [:u (User {:name \"a\"})])",
			wantSub: "expected Struct or (List [Keyword Expr])",
		},
		{
			name:    "source_loc rejects non-Expr nominal value",
			code:    "struct User {:name Str}\nsource_loc (User {:name \"a\"})",
			wantSub: "expected Expr, got User",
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

func TestResultMapErrTypechecking(t *testing.T) {
	t.Run("accepts enum constructors, anonymous fns, wildcards, and unbound Result.map_err", func(t *testing.T) {
		cases := []struct {
			name     string
			code     string
			wantType string
		}{
			{
				name: "enum variant constructor wraps Result error",
				code: `
enum AppErr
    HttpFailed Str
    DbFailed Int

anno fetch [Bool] (Result Int Str)
defn fetch [ok_flag]
    if ok_flag (Ok 1) (Error "timeout")

(fetch false).map_err HttpFailed
`,
				wantType: "(Result Int AppErr)",
			},
			{
				name: "anonymous fn infers error parameter type",
				code: `
anno fetch [Bool] (Result Int Str)
defn fetch [ok_flag]
    if ok_flag (Ok 1) (Error "bad")

(fetch false).map_err (fn [e] ("err: ".concat e))
`,
				wantType: "(Result Int Str)",
			},
			{
				name: "wildcard Ok with concrete mapper adopts mapper output error type",
				code: `
enum AppErr
    Wrap Str

(Ok 42).map_err Wrap
`,
				wantType: "(Result Int AppErr)",
			},
			{
				name: "wildcard Error preserves Ok wildcard while mapping error type",
				code: `
enum AppErr
    Wrap Str

(Error "boom").map_err Wrap
`,
				wantType: "(Result _ AppErr)",
			},
			{
				name: "unbound Result.map_err",
				code: `
anno fetch [Bool] (Result Int Str)
defn fetch [ok_flag]
    if ok_flag (Ok 1) (Error "bad")

Result.map_err (fetch false) (fn [s] (s.count))
`,
				wantType: "(Result Int Int)",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got, err := checkCode(t, tc.code)
				require.NoError(t, err)
				assert.Equal(t, tc.wantType, ast.TypeName(got))
			})
		}
	})

	t.Run("rejects mismatched mapper parameter type", func(t *testing.T) {
		code := `
anno fetch [Bool] (Result Int Str)
defn fetch [ok_flag]
    if ok_flag (Ok 1) (Error "bad")

anno int_to_str [Int] Str
defn int_to_str [n]
    n.to_str

(fetch false).map_err int_to_str
`
		_, err := checkCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected Str, got Int")
	})
}

func TestPhase1IntSymbolKeywordStructMessagesTypechecking(t *testing.T) {
	t.Run("Int arithmetic, division, remainder, abs, and neg signatures", func(t *testing.T) {
		cases := []struct {
			code     string
			wantType string
		}{
			{`6.* 7`, "Int"},
			{`7.quot 2`, "(Option Int)"},
			{`7.rem 2`, "(Option Int)"},
			{`(7.neg).mod 3`, "(Option Int)"},
			{`(5.neg).abs`, "Int"},
			{`5.neg`, "Int"},
			{`Int.*`, "(Fn [Int Int] Int)"},
			{`Int.quot`, "(Fn [Int Int] (Option Int))"},
			{`Int.rem`, "(Fn [Int Int] (Option Int))"},
			{`Int.mod`, "(Fn [Int Int] (Option Int))"},
			{`Int.abs`, "(Fn [Int] Int)"},
			{`Int.neg`, "(Fn [Int] Int)"},
			{`let s 'hello
s.name`, "Str"},
			{`Symbol.name 'hello`, "Str"},
			{`Symbol.name`, "(Fn [Symbol] Str)"},
			{`:dry_run.name`, "Str"},
			{`Keyword.name :dry_run`, "Str"},
			{`Keyword.name`, "(Fn [Keyword] Str)"},
			{`{:a 1 :b "x"}.count`, "Int"},
			{`{}.count`, "Int"},
			{`Struct.count {:a 1}`, "Int"},
			{`Struct.count`, "(Fn [Struct] Int)"},
		}
		for _, tc := range cases {
			got, err := checkCode(t, tc.code)
			require.NoError(t, err, "code: %s", tc.code)
			assert.Equal(t, tc.wantType, ast.TypeName(got), "code: %s", tc.code)
		}
	})

	t.Run("rejects invalid arg types and nominal inheritance", func(t *testing.T) {
		cases := []struct {
			code    string
			wantErr string
		}{
			{`6.* "x"`, "expected Int, got Str"},
			{`7.quot "x"`, "expected Int, got Str"},
			{`7.abs 1`, "expected 1 arguments, got 2"},
			{`:foo.name 1`, "expected 1 arguments, got 2"},
			{`struct User {:name Str}
let u (User {:name "a"})
u.count`, "no function 'count'"},
			{`type UserId Int
let id (UserId 1)
id.abs`, "no function 'abs'"},
			{`type Tag Symbol
let tg (Tag 'x)
tg.name`, "no function 'name'"},
			{`type Key Keyword
let k (Key :x)
k.name`, "no function 'name'"},
		}
		for _, tc := range cases {
			_, err := checkCode(t, tc.code)
			require.Error(t, err, "code: %s", tc.code)
			assert.Contains(t, err.Error(), tc.wantErr, "code: %s", tc.code)
		}
	})
}
