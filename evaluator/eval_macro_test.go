package evaluator

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefMacroValidation(t *testing.T) {
	cases := []struct {
		name      string
		code      string
		startLine int
		wantLine  int
		wantCol   int
		wantSub   string
	}{
		{
			name:      "indented name and params rejected at indented line col 5",
			code:      "defmacro\n    sum [x y]\n    + x y",
			startLine: 6,
			wantLine:  7,
			wantCol:   5,
			wantSub:   "Expected a symbol for defmacro name",
		},
		{
			name:      "bare defmacro requires name params and body",
			code:      "defmacro",
			startLine: 2,
			wantLine:  2,
			wantCol:   1,
			wantSub:   "defmacro requires a name, parameter vector, and body",
		},
		{
			name:      "missing body rejected",
			code:      "defmacro sum [x y]",
			startLine: 3,
			wantLine:  3,
			wantCol:   1,
			wantSub:   "defmacro requires a name, parameter vector, and body",
		},
		{
			name:      "non-vector parameter list rejected at params token",
			code:      "defmacro sum (x y)\n    `(+ ~x ~y)",
			startLine: 4,
			wantLine:  4,
			wantCol:   14,
			wantSub:   "expected a parameter vector",
		},
		{
			name:      "invalid parameter element rejected",
			code:      "defmacro sum [x 1]\n    `(+ ~x 1)",
			startLine: 5,
			wantLine:  5,
			wantCol:   14,
			wantSub:   "expected a symbol in parameter vector",
		},
		{
			name:      "duplicate parameter rejected",
			code:      "defmacro sum [x x]\n    `(+ ~x ~x)",
			startLine: 5,
			wantLine:  5,
			wantCol:   14,
			wantSub:   "duplicate parameter name 'x'",
		},
		{
			name:      "misplaced spread parameter rejected",
			code:      "defmacro sum [..x y]\n    `(+ ~..x ~y)",
			startLine: 5,
			wantLine:  5,
			wantCol:   14,
			wantSub:   "variadic parameter '..' must be the last parameter",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := ast.NewEnvironment()
			mustLoadBuiltins(t, env)
			p := parser.NewParserWithStartLine(tc.code, tc.startLine)
			p.Parse()
			require.Empty(t, p.Errors)

			_, err := Eval(p.Program, env, nil)
			require.Error(t, err)
			ee, ok := err.(*EvalError)
			require.True(t, ok, "expected *EvalError, got %T (%v)", err, err)
			require.NotNil(t, ee.Token)
			assert.Equal(t, tc.wantLine, ee.Token.Line, "error was: %s", err.Error())
			assert.Equal(t, tc.wantCol, ee.Token.Col, "error was: %s", err.Error())
			assert.Contains(t, err.Error(), tc.wantSub)
		})
	}
}

func TestDefMacroValidStillWorks(t *testing.T) {
	env := ast.NewEnvironment()
	mustLoadBuiltins(t, env)
	code := `defmacro sum [x y]
    ` + "`((. ~x +) ~y)" + `

sum 1 2`
	val, err := evalTestCode(t, env, nil, code)
	require.NoError(t, err)
	assert.Equal(t, "3", val.String())
}

func TestModuleMacroHygienicHelperSplicing(t *testing.T) {
	tmpRoot := t.TempDir()
	modName := "_tmp_macro_hygiene_mod"
	modDir := filepath.Join(tmpRoot, modName)
	require.NoError(t, os.MkdirAll(modDir, 0o755))

	modSrc := `
anno wrap_pair [Str (Fn [] Int)] Str
defn wrap_pair [label f]
    "=".join [label ((f).to_str)]

defmacro named_num [label first ..rest]
    ` + "`(~wrap_pair ~label (fn [] ~first ~..rest))" + `
`
	require.NoError(t, os.WriteFile(filepath.Join(modDir, "mod.sr"), []byte(modSrc), 0o644))

	WithIsolatedModules(func() {
		WithProcessContext(ProcessContext{ScriptDir: tmpRoot}, func() {
			t.Run("splices module helper without caller importing it and resists shadowing", func(t *testing.T) {
				env := ast.NewEnvironment()
				mustLoadBuiltins(t, env)
				code := `
import _tmp_macro_hygiene_mod [named_num]

def wrap_pair "shadowed"
named_num "sum"
    def a 20
    def b 22
    a.+ b
`
				val, err := evalTestCode(t, env, nil, code)
				require.NoError(t, err)
				assert.Equal(t, "sum=42", val.String())
			})

			t.Run("static type error on spliced module helper reports helper name", func(t *testing.T) {
				env := ast.NewEnvironment()
				mustLoadBuiltins(t, env)
				code := `
import _tmp_macro_hygiene_mod [named_num]

named_num "bad"
    "not-an-int"
`
				_, err := evalTestCode(t, env, nil, code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), "wrap_pair: argument 2: expected (Fn [] Int), got (Fn [] Str)")
			})
		})
	})
}

func TestMacroFormAndSourceLoc(t *testing.T) {
	t.Run("&form and source_loc capture indented, parenthesized, and argument locations", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
defmacro loc_str [x]
    def fl (source_loc &form)
    def xl (source_loc x)
    ` + "`" + `("".join [((. ~(:line fl) to_str)) ":" ((. ~(:col fl) to_str)) "|" ((. ~(:line xl) to_str)) ":" ((. ~(:col xl) to_str))])

def a
    loc_str 42
def b (loc_str (1.+ 2))
list a b
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( 8:5|8:13 9:7|9:16 )", val.String())
	})

	t.Run("source_loc &form preserves original step location through -> pipelines", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
import core [->]

defmacro step_loc [x expected]
    def fl (source_loc &form)
    ` + "`" + `("".join [((. ~x to_str)) "@" ((. ~(:line fl) to_str)) ":" ((. ~(:col fl) to_str))])

-> 10
    .+ 5
    step_loc 15
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "15@10:5", val.String())
	})

	t.Run("explicit &form parameter shadows implicit &form binding", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
defmacro custom [&form]
    ` + "`" + `((. ~&form +) 1)

custom 41
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "42", val.String())
	})

	t.Run("source_loc works directly on quoted expressions in regular code", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
def loc (source_loc '(+ 1 2))
":".join [((:line loc).to_str) ((:col loc).to_str)]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "2:22", val.String())
	})
}

func TestMacroImplicitDoc(t *testing.T) {
	t.Run("&doc captures preceding ;; doc comment and attaches to expanded decl", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
defmacro def_documented [name val]
    def doc_str (&doc.unwrap_or "")
    ` + "`" + `(do
        (def ~name ~val)
        (def ~(Symbol ("doc_of_".concat (name.to_str))) ~doc_str))

;; First binding.
;; Second line.
def_documented alpha 1

def_documented beta 2

[alpha doc_of_alpha beta doc_of_beta]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "[ 1 First binding.\nSecond line. 2  ]", val.String())

		// Verify the original `(doc ...)` still attached to `alpha` in Phase 3 too.
		mod := &ast.Module{Exports: make(map[string]ast.Node), Docs: make(map[string]string)}
		env2 := ast.NewEnvironment()
		mustLoadBuiltins(t, env2)
		_, err = evalTestCode(t, env2, mod, code)
		require.NoError(t, err)
		assert.Equal(t, "First binding.\nSecond line.", mod.Docs["alpha"])
	})

	t.Run("&doc attaches to expanded anno+defn and passes into macro", func(t *testing.T) {
		mod := &ast.Module{Exports: make(map[string]ast.Node), Docs: make(map[string]string)}
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
defmacro def_fn_with_doc [name body]
    def doc_str (&doc.unwrap_or "")
    ` + "`" + `(do
        (anno ~name [] Str)
        (defn ~name [] ~body)
        (def ~(Symbol ("meta_".concat (name.to_str))) ~doc_str))

;; Greets warmly.
def_fn_with_doc hi "hello"

[(hi) meta_hi]
`
		val, err := evalTestCode(t, env, mod, code)
		require.NoError(t, err)
		assert.Equal(t, "[ hello Greets warmly. ]", val.String())
		assert.Equal(t, "Greets warmly.", mod.Docs["hi"])
	})

	t.Run("&doc passes through wrapper macro and does not leak to inner calls or siblings", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
defmacro inner_doc []
    &doc.unwrap_or "none"

defmacro def_with_inner [name]
    def outer_doc (&doc.unwrap_or "none")
    ` + "`" + `(do
        (def ~name ~outer_doc)
        (def ~(Symbol ("inner_".concat (name.to_str))) (inner_doc)))

defmacro wrap_def [name]
    ` + "`" + `(def_with_inner ~name)

;; Wrapped doc.
wrap_def a

def_with_inner b

[a inner_a b inner_b]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "[ Wrapped doc. none none none ]", val.String())
	})

	t.Run("explicit &doc parameter shadows implicit &doc binding", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
defmacro custom_doc [&doc]
    ` + "`" + `((. ~&doc +) 1)

custom_doc 41
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "42", val.String())
	})

	t.Run("sandboxed LSP macro expander binds &doc identically", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
defmacro def_documented [name]
    def d (&doc.unwrap_or "")
    ` + "`" + `(def ~name ~d)

;; Sandboxed doc.
def_documented x

def_documented y
`
		p := parser.NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)

		expanded, errs := MacroExpandSandboxed(p.Program, env, nil, DefaultModuleContext(), SandboxOptions{})
		require.Empty(t, errs)
		assert.Contains(t, expanded.String(), "( def x Sandboxed doc. )")
		assert.Contains(t, expanded.String(), "( def y  )")
	})
}

func TestAndOrStrictBool(t *testing.T) {
	badCases := []struct {
		name string
		code string
	}{
		{"and single non-bool", "and 42"},
		{"and trailing non-bool", "and true 42"},
		{"and leading non-bool", "and 42 true"},
		{"or single non-bool", "or \"x\""},
		{"or trailing non-bool", "or false 42"},
		{"or leading non-bool", "or 42 false"},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			env := ast.NewEnvironment()
			mustLoadBuiltins(t, env)
			require.NoError(t, LoadCorePrelude(env))
			_, err := evalTestCode(t, env, nil, tc.code)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "Bool")
		})
	}
}
