package evaluator

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQuasiquoteVectorsAndStructsEval(t *testing.T) {
	t.Run("vector quasiquote with unquote and list/vec splicing", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
def x 2
def xs (list 3 4)
def ys [5 6]
def v1 ` + "`[1 ~x ~..xs]" + `
def v2 ` + "`[0 ~..ys 7]" + `
def empty ` + "`[]" + `
list v1 v2 empty
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( [ 1 2 3 4 ] [ 0 5 6 7 ] [ ] )", val.String())
	})

	t.Run("struct quasiquote with direct unquote and nested exprs", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
def name "alice"
def port 8080
def s ` + "`{:name ~name :port (+ ~port 1) :tags [~name \"prod\"]}" + `
s
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "{:name alice :port ( + 8080 1 ) :tags [ alice prod ]}", val.String())
	})

	t.Run("vector splice rejects non-sequence", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := "def x 42\n`[1 ~..x]"
		_, err := evalTestCode(t, env, nil, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unquote-splicing in vector requires a List or Vec")
	})
}

func TestSymbolKeywordStructConstructorsAndGensym(t *testing.T) {
	t.Run("Symbol and Keyword construct from Str and thread cleanly", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
import core [->]
def s1 (Symbol "DeployArgs")
def s2 (Symbol 'already)
def k1 (Keyword "port")
def k2 (Keyword ":dry_run")
def k3
    -> "--max-retries"
        .trim_prefix "--"
        .replace "-" "_"
        Keyword
list (s1.= 'DeployArgs) (s2.= 'already) (k1.= :port) (k2.= :dry_run) (k3.= :max_retries)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( true true true true true )", val.String())
	})

	t.Run("Symbol and Keyword reject invalid strings at runtime", func(t *testing.T) {
		cases := []struct {
			code    string
			wantSub string
		}{
			{code: `Symbol ""`, wantSub: `Symbol: invalid symbol name ""`},
			{code: `Symbol "bad name"`, wantSub: `Symbol: invalid symbol name "bad name"`},
			{code: `Symbol "123"`, wantSub: `Symbol: invalid symbol name "123"`},
			{code: `Symbol "true"`, wantSub: `Symbol: invalid symbol name "true"`},
			{code: `Keyword ""`, wantSub: `Keyword: invalid keyword name ""`},
			{code: `Keyword ":"`, wantSub: `Keyword: invalid keyword name ":"`},
			{code: `Keyword "a b"`, wantSub: `Keyword: invalid keyword name "a b"`},
		}
		for _, tc := range cases {
			env := ast.NewEnvironment()
			mustLoadBuiltins(t, env)
			_, err := evalTestCode(t, env, nil, tc.code)
			require.Error(t, err, tc.code)
			assert.Contains(t, err.Error(), tc.wantSub)
		}
	})

	t.Run("Struct constructor and Struct.entries round-trip deterministically", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
def s (Struct (list [:z 3] [:a 1] [:m "two"]))
def entries (s.entries)
def s2 (Struct entries)
list (s.= s2) entries
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( true ( [ :a 1 ] [ :m two ] [ :z 3 ] ) )", val.String())
	})

	t.Run("Struct constructor rejects duplicate fields", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		_, err := evalTestCode(t, env, nil, `Struct (list [:a 1] [:a 2])`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "Struct: duplicate field :a")
	})

	t.Run("gensym produces distinct lowercase symbols", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
def g1 (gensym "opts")
def g2 (gensym "opts")
def g3 (gensym "Upper")
def g4 (gensym "")
list (g1.= g2) ((g1.to_str).starts_with? "opts__") ((g3.to_str).starts_with? "g_Upper__") ((g4.to_str).starts_with? "g__")
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( false true true true )", val.String())
	})

	t.Run("macro generates nominal struct, typed fn, and uses gensym cleanly across repeated expansions", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
defmacro defrecord_with_adder [type_name ..field_specs]
    anno parse_specs [(List Expr)] (List [Keyword Expr])
    defn parse_specs [specs]
        match specs
            (list)
                '()
            (list [(Keyword k) t] ..rest)
                (parse_specs rest).conj [k t]
            _
                '()
    def tmp (gensym "val")
    def struct_body (Struct (parse_specs field_specs))
    ` + "`" + `(do
        (struct ~type_name ~struct_body)
        (def ~tmp 10)
        ~tmp)

defrecord_with_adder Point [:x Int] [:y Int]
defrecord_with_adder Size [:w Int] [:h Int]

def p (Point {:x 3 :y 4})
def s (Size {:w 10 :h 20})
((:x p).+ (:y p)).+ ((:w s).+ (:h s))
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "37", val.String())
	})
}
