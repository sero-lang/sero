package evaluator

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuiltinToStrPrimitivesAndContainers(t *testing.T) {
	t.Run("primitives, empty containers, lists, vecs, structs, Option, and Result", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		cases := []struct {
			code string
			want string
		}{
			{`42.to_str`, `42`},
			{`(5.neg).to_str`, `-5`},
			{`"hello".to_str`, `hello`},
			{`true.to_str`, `true`},
			{`false.to_str`, `false`},
			{`Nil.to_str`, `Nil`},
			{`'foo.to_str`, `foo`},
			{`:ok.to_str`, `:ok`},
			{`'().to_str`, `( )`},
			{`(list 1 2 3).to_str`, `( 1 2 3 )`},
			{`[].to_str`, `[ ]`},
			{`[1 2 3].to_str`, `[ 1 2 3 ]`},
			{`{}.to_str`, `{}`},
			{`{:b "x" :a 1}.to_str`, `{:a 1 :b x}`},
			{`None.to_str`, `None`},
			{`(Some 42).to_str`, `(Some 42)`},
			{`(Ok "yes").to_str`, `(Ok yes)`},
			{`(Error 404).to_str`, `(Error 404)`},
			{`ToStr.to_str 99`, `99`},
			{`Int.to_str 7`, `7`},
		}

		for _, tc := range cases {
			val, err := evalTestCode(t, env, nil, tc.code)
			require.NoError(t, err, tc.code)
			assert.Equal(t, tc.want, val.String(), tc.code)
		}
	})

	t.Run("containers dispatch recursively through custom ToStr impls", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
struct User {:name Str :age Int}
impl ToStr User
    defn to_str [u]
        "".join [(u :name) "(" ((u :age).to_str) ")"]

def u (User {:name "alice" :age 30})
def l (list u)
def v [u]
def s {:u u :n 1}
def o (Some u)
def r (Ok u)
def mapped ([1 2 3].map ToStr.to_str)
[ (u.to_str) (l.to_str) (v.to_str) (s.to_str) (o.to_str) (r.to_str) (mapped.to_str) ]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t,
			`[ alice(30) ( alice(30) ) [ alice(30) ] {:n 1 :u alice(30)} (Some alice(30)) (Ok alice(30)) [ 1 2 3 ] ]`,
			val.String())
	})

	t.Run("existential ToStr and unions dispatch dynamically", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
type Tag Str
impl ToStr Tag
    defn to_str [(Tag s)]
        "#".concat s

anno render [ToStr] Str
defn render [x]
    x.to_str

def items (list (render 10) (render "hi") (render (Tag "v1")))
items.to_str
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, `( 10 hi #v1 )`, val.String())
	})
}

func TestDeriveToStrAndFormatMacro(t *testing.T) {
	t.Run("derive [Eq ToStr] on concrete & generic structs, types, and enums", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
import core [derive format]

derive [Eq ToStr]
    struct Blank {}

derive [Eq ToStr]
    struct User {:name Str :age Int}

derive [Eq ToStr]
    struct Box [a] {:val a}

derive [Eq ToStr]
    type UserId Int

derive [Eq ToStr]
    type Wrap [a] a

derive [Eq ToStr]
    enum Shape
        Point
        Circle Int
        Rect Int Int

derive [Eq ToStr]
    enum Pair [a b]
        EmptyPair
        MkPair a b

def u (User {:name "alice" :age 30})
def b (Box {:val u})
def id (UserId 7)
def w (Wrap "ok")
def p1 Point
def p2 (Circle 5)
def p3 (Rect 3 4)
def pr (MkPair id "hi")
[ ((Blank {}).to_str) (u.to_str) (b.to_str) (id.to_str) (w.to_str) (p1.to_str) (p2.to_str) (p3.to_str) (pr.to_str) ]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t,
			`[ (Blank {}) (User {:age 30 :name alice}) (Box {:val (User {:age 30 :name alice})}) (UserId 7) (Wrap ok) Point (Circle 5) (Rect 3 4) (MkPair (UserId 7) hi) ]`,
			val.String())
	})

	t.Run("format macro handles literals, placeholders, escapes, mixed types, and custom ToStr", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
import core [derive format]

derive [ToStr]
    struct Point {:x Int :y Int}

def pt (Point {:x 3 :y 4})
def s0 (format "")
def s1 (format "plain text")
def s2 (format "{}" 42)
def s3 (format "user {} has {} items (active={})" "alice" 3 true)
def s4 (format "{{}} = {} and {{{}}}" 10 20)
def s5 (format "pt={} list={} vec={}" pt (list 1 2) [3 4])
def s6 (format "日本語: {}" 99)
[ s0 s1 s2 s3 s4 s5 s6 ]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t,
			`[  plain text 42 user alice has 3 items (active=true) {} = 10 and {20} pt=(Point {:x 3 :y 4}) list=( 1 2 ) vec=[ 3 4 ] 日本語: 99 ]`,
			val.String())
	})

	t.Run("format macro rejects invalid templates and arity mismatches at Phase 1", func(t *testing.T) {
		cases := []struct {
			name    string
			code    string
			wantSub string
		}{
			{
				name:    "non-string literal template",
				code:    "import core [format]\ndef s \"hi {}\"\nformat s 1",
				wantSub: "format: first argument must be a string literal",
			},
			{
				name:    "too few arguments",
				code:    "import core [format]\nformat \"{} {}\" 1",
				wantSub: "format: not enough arguments for '{}' placeholders",
			},
			{
				name:    "too many arguments",
				code:    "import core [format]\nformat \"{}\" 1 2",
				wantSub: "format: too many arguments (1 unused)",
			},
			{
				name:    "unmatched opening brace at end",
				code:    "import core [format]\nformat \"hello {\"",
				wantSub: "format: unmatched '{' in format string",
			},
			{
				name:    "unmatched opening brace with identifier",
				code:    "import core [format]\nformat \"hello {name}\" \"a\"",
				wantSub: "format: unmatched '{' in format string",
			},
			{
				name:    "unmatched closing brace",
				code:    "import core [format]\nformat \"hello }\"",
				wantSub: "format: unmatched '}' in format string",
			},
			{
				name:    "non-ToStr argument rejected statically in Phase 2",
				code:    "import core [format]\nstruct Secret {:v Int}\nformat \"val={}\" (Secret {:v 1})",
				wantSub: "ToStr",
			},
			{
				name:    "derive unknown protocol dispatches to __derive_UnknownProto",
				code:    "import core [derive]\nderive [UnknownProto]\n    struct Foo {:x Int}",
				wantSub: "__derive_UnknownProto",
			},
			{
				name:    "derive non-symbol entry reports clean Phase 1 EvalError",
				code:    "import core [derive]\nderive [123]\n    struct Foo {:x Int}",
				wantSub: "derive: expected protocol symbol, got 123",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				env := setupTestEnv(t)
				_, err := evalTestCode(t, env, nil, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantSub)
			})
		}
	})
}

func TestBuiltinToStrCrossModule(t *testing.T) {
	tmpRoot := t.TempDir()
	WithIsolatedModules(func() {
		WithProcessContext(ProcessContext{ScriptDir: tmpRoot}, func() {
			modName := "tostr_mod"
			modDir := filepath.Join(tmpRoot, modName)
			require.NoError(t, os.MkdirAll(modDir, 0o755))

			modSrc := `import core [derive format]

derive [ToStr]
    struct Item {:id Int :label Str}

anno render_bracket [a] Str
    where (ToStr a)
defn render_bracket [x]
    format "[{}]" x
`
			require.NoError(t, os.WriteFile(filepath.Join(modDir, "mod.sr"), []byte(modSrc), 0o644))

			callerSrc := `import ` + modName + ` m
import core [derive format]

derive [ToStr]
    struct LocalBox {:n Int}

def item (m/Item {:id 1 :label "pen"})
def lb (LocalBox {:n 9})
format "{} | {} | {}" (item.to_str) (m/render_bracket item) (m/render_bracket lb)
`
			env := ast.NewEnvironment()
			mustLoadBuiltins(t, env)
			val, err := evalTestCode(t, env, nil, callerSrc)
			require.NoError(t, err)
			assert.Equal(t, `(Item {:id 1 :label pen}) | [(Item {:id 1 :label pen})] | [(LocalBox {:n 9})]`, val.String())
		})
	})
}
