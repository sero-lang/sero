package evaluator

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClosuresAndAnonymousFnRuntime(t *testing.T) {
	t.Run("lexical scoping: closure ignores caller shadowing and isolates instances", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
def n 100

anno make_adder [Int] (Fn [Int] Int)
defn make_adder [n]
    fn [x] (x.+ n)

anno call_with_shadow [(Fn [Int] Int) Int] Int
defn call_with_shadow [f v]
    def n 9999
    f v

def add5 (make_adder 5)
def add10 (make_adder 10)
((call_with_shadow add5 1).+ (call_with_shadow add10 1)).+ n
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		// (5+1) + (10+1) + 100 = 117 (never sees caller's n=9999)
		assert.Equal(t, "117", val.String())
	})

	t.Run("nested defn closure captures enclosing parameter lexically", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
anno make_tagger [Str] (Fn [Str] Str)
defn make_tagger [tag]
    anno inner [Str] Str
    defn inner [msg]
        "".join ["[" tag "] " msg]
    inner

def info (make_tagger "INFO")
def warn (make_tagger "WARN")
" | ".join [(info "started") (warn "low mem")]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "[INFO] started | [WARN] low mem", val.String())
	})

	t.Run("generic map, filter, reduce, and compose with contextual fn and cond macro inside fn", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match (xs.first)
        None
            '()
        (Some head)
            (map f (xs.rest)).conj (f head)

anno filter [(Fn [a] Bool) (List a)] (List a)
defn filter [pred xs]
    match (xs.first)
        None
            '()
        (Some head)
            if (pred head) ((filter pred (xs.rest)).conj head) (filter pred (xs.rest))

anno reduce [(Fn [b a] b) b (List a)] b
defn reduce [f acc xs]
    match (xs.first)
        None
            acc
        (Some head)
            reduce f (f acc head) (xs.rest)

anno compose [(Fn [b] c) (Fn [a] b)] (Fn [a] c)
defn compose [f g]
    fn [x] (f (g x))

anno inc [Int] Int
defn inc [x] (x.+ 1)

anno labeler [Int] (Option Str)
defn labeler [n]
    cond
        (n.= 22) (Some "ok")
        else (Some "nope")

def nums (list 1 2 3 4)
def kept (filter (fn [x] (if (x.= 2) false true)) nums)
def inc_and_double (compose (fn [y] (y.+ y)) inc)
def mapped (map inc_and_double kept)
def total (reduce (fn [acc x] (acc.+ x)) 0 mapped)
def label (labeler total)
def label_str
    match label
        (Some s)
            s
        None
            "none"
":".join [(total.to_str) label_str]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		// kept = (1 3 4) -> +1 = (2 4 5) -> *2 = (4 8 10) -> sum = 22
		assert.Equal(t, "22:ok", val.String())
	})

	t.Run("contextual variadic fn, IIFE fn, and closure persistence across Eval calls", func(t *testing.T) {
		env := setupTestEnv(t)
		_, err := evalTestCode(t, env, nil, `
anno make_const [a] (Fn [Int] a)
defn make_const [v]
    fn [_] v

anno make_adder_pair [] (Fn [Int Int] Int)
defn make_adder_pair []
    fn [x y] (x.+ y)

anno make_head_var [] (Fn [..Int] Int)
defn make_head_var []
    fn [..xs]
        match (xs.first)
            None
                0
            (Some head)
                head

def add (make_adder_pair)
def always_hi (make_const "hi")
def sum_all (make_head_var)
`)
		require.NoError(t, err)

		val, err := evalTestCode(t, env, nil, `":".join [(always_hi 0) (((add 20 15).+ (sum_all 7 99)).to_str)]`)
		require.NoError(t, err)
		assert.Equal(t, "hi:42", val.String())
	})

	t.Run("curried closures returning nested fn", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
anno make_sum3 [Int] (Fn [Int] (Fn [Int] Int))
defn make_sum3 [a]
    fn [b]
        fn [c] ((a.+ b).+ c)

(((make_sum3 10) 20) 12)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "42", val.String())
	})

	t.Run("imported module function lexically captures sibling-file helper without importing it", func(t *testing.T) {
		tmpRoot := t.TempDir()
		modName := "lex_mod"
		modDir := filepath.Join(tmpRoot, modName)
		require.NoError(t, os.MkdirAll(modDir, 0o755))

		helperFile := filepath.Join(modDir, "a_helper.sr")
		apiFile := filepath.Join(modDir, "b_api.sr")
		require.NoError(t, os.WriteFile(helperFile, []byte("def secret_base 40\n\nanno helper_inc [Int] Int\ndefn helper_inc [x]\n    x.+ secret_base\n"), 0o644))
		require.NoError(t, os.WriteFile(apiFile, []byte("anno public_calc [Int] Int\ndefn public_calc [n]\n    helper_inc n\n"), 0o644))

		WithIsolatedModules(func() {
			WithProcessContext(ProcessContext{ScriptDir: tmpRoot}, func() {
				env := setupTestEnv(t)
				code := "import " + modName + " [public_calc]\ndef secret_base 9999\npublic_calc 2\n"
				val, err := evalTestCode(t, env, nil, code)
				require.NoError(t, err)
				assert.Equal(t, "42", val.String())
			})
		})
	})
}
