package evaluator

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuiltinStrIntBoolStructMessages(t *testing.T) {
	t.Run("Str messages and escapes work end-to-end", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
def lines (("line1\nline2\n".trim).split "\n")
def split_ok ("--env=FOO=bar".split_once "=")
def split_none ("--flag".split_once "=")
def parsed_neg ("-99".parse_int)
def parsed_bad ("99x".parse_int)
list
    "café".count
    "café".subs 2 4
    "café".subs 0 99
    "--dry-run".starts_with? "--"
    "app.sr".ends_with? ".sr"
    "a=b".includes? "="
    "  \t\n".blank?
    "x".blank?
    "  hi\t".trim
    "--port".trim_prefix "--"
    "app.sr".trim_suffix ".sr"
    "dry-run".replace "-" "_"
    "Hello".upper_case
    "Hello".lower_case
    "foo".concat "bar"
    "café".index_of "é"
    "abc".index_of "z"
    ",".join ["a" "b" "c"]
    "café".reverse
    "a\r\nb\n".split_lines
    lines
    split_ok
    split_none
    parsed_neg
    parsed_bad
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( 4 (Some fé) None true true true true false hi port app dry_run HELLO hello foobar (Some 3) None a,b,c éfac [ a b ] [ line1 line2 ] (Some [ --env FOO=bar ]) None (Some -99) None )", val.String())
	})

	t.Run("Int messages work direct, bound, unbound, and in -> pipelines", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
import core [->]
def sub Int.-
def lt5 5.<
def piped
    -> 20
        .- 7
        .+ 2
list (5.+ 3) (5.- 8) (sub 10 4) (lt5 6) (lt5 5) (2.< 3) (2.<= 2) (3.> 2) (2.>= 3) piped
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( 8 -3 6 true false true true true false 15 )", val.String())
	})

	t.Run("Bool.not works direct, unbound, and in -> pipelines", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
import core [-> Empty]
def inv Bool.not
def piped
    -> ("".empty?)
        .not
list (true.not) (false.not) (inv true) piped
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( false true false false )", val.String())
	})

	t.Run("Struct.entries keeps :entries field namespace separate", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
def s {:entries 42 :name "ok"}
list (:entries s) (s.entries)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( 42 ( [ :entries 42 ] [ :name ok ] ) )", val.String())
	})

	t.Run("Result.map_err maps Error and leaves Ok untouched", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
import core [->]

enum DashErr
    UserFailed Str
    OrdersFailed Int

anno fetch [Bool] (Result Int Str)
defn fetch [flag]
    if flag (Ok 42) (Error "boom")

def mapped_ok ((fetch true).map_err UserFailed)
def mapped_err ((fetch false).map_err UserFailed)
def mapped_fn ((fetch false).map_err (fn [e] ("wrapped:".concat e)))
def piped
    -> (Error 500)
        .map_err OrdersFailed
def unbound (Result.map_err (Error "x") UserFailed)

list mapped_ok mapped_err mapped_fn piped unbound
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( (Ok 42) (Error (UserFailed boom)) (Error wrapped:boom) (Error (OrdersFailed 500)) (Error (UserFailed x)) )", val.String())
	})

	t.Run("Int *, quot, rem, mod, abs, and neg match Clojure semantics", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
import core [->]
def n7 (7.neg)
def n6 (6.neg)
def n5 (5.neg)
def n3 (3.neg)
def piped
    -> n7
        .abs
        .* 3
        .neg
list
    6.* 7
    7.quot 2
    n7.quot 2
    7.quot 0
    7.rem 3
    n7.rem 3
    7.rem n3
    7.rem 0
    7.mod 3
    n7.mod 3
    7.mod n3
    n7.mod n3
    n6.mod 3
    7.mod 0
    n5.abs
    5.abs
    0.abs
    5.neg
    n5.neg
    0.neg
    piped
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( 42 (Some 3) (Some -3) None (Some 1) (Some -1) (Some 1) None (Some 1) (Some 2) (Some -2) (Some -1) (Some 0) None 5 5 0 -5 5 0 -21 )", val.String())
	})

	t.Run("Symbol.name and Keyword.name extract string names", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
def sym 'hello_world
def dyn_sym (Symbol "Foo")
def kw :dry_run
def dyn_kw (Keyword "verbose")
list (sym.name) (Symbol.name dyn_sym) (:port.name) (kw.name) (Keyword.name dyn_kw)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( hello_world Foo port dry_run verbose )", val.String())
	})

	t.Run("Struct.count and Empty.empty? work on unnamed structs and respect :count field namespace", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
import core [Empty]
def empty_s {}
def full_s {:count 99 :name "ok"}
list (empty_s.count) (full_s.count) (:count full_s) (empty_s.empty?) (full_s.empty?) (Struct.count full_s)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( 0 2 99 true false 2 )", val.String())
	})
}
