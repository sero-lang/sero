package repl

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/evaluator"
	"github.com/sero-lang/sero/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSessionMultilineAndRedefineWorkflow(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	eval := func(code string) string {
		var out bytes.Buffer
		session.EvalInput(code, &out)
		return strings.TrimSpace(out.String())
	}

	// Basic expression with static type
	assert.Equal(t, "3 : Int", eval("1.+ 2"))
	assert.Equal(t, `"hello" : Str`, eval(`"hello"`))

	// Keyword & struct formatting (sorted keys, clean spacing)
	assert.Equal(t, `:id : Keyword`, eval(`:id`))
	assert.Equal(t, `{:age 30 :name "alice"} : {:age Int :name Str}`, eval(`{:name "alice" :age 30}`))

	// Threading macros -> and ->> and try are auto-imported in REPL sessions
	assert.Equal(t, "10 : Int", eval(`-> 1 (.+ 2) (.+ 7)`))
	assert.Equal(t, `"a-b-c" : Str`, eval(`->> "c" ("b-".concat) ("a-".concat)`))
	assert.Equal(t, `Bytes[68 69] : Bytes`, eval(`"hi".to_bytes`))
	assert.Equal(t, `(Ok 42) : (Result Int Str)`, eval("try [n ((\"42\".parse_int).ok_or \"bad\")]\n    Ok n"))

	// Float, Ordering, and cross-line Map persistence/formatting
	assert.Equal(t, "-3.14 : Float", eval("-3.14"))
	assert.Equal(t, "Less : Ordering", eval("1.cmp 2"))
	assert.Equal(t, `Map{"a" 1} : (Map Str Int)`, eval(`def m (Map.from [["a" 1]])`))
	assert.Equal(t, `Map{"a" 1 "b" 2} : (Map Str Int)`, eval(`m.assoc "b" 2`))
	assert.Equal(t, `Map{} : (Map Str Int)`, eval(`(Map Str Int).empty`))

	// Cross-line Atom persistence in REPL
	assert.Equal(t, `<module core/conc>`, eval(`import core/conc [atom]`))
	assert.Equal(t, `<atom> : (Atom Int)`, eval(`def a (atom 1)`))
	assert.Equal(t, `2 : Int`, eval(`a.swap (fn [x] (x.+ 1))`))
	assert.Equal(t, `2 : Int`, eval(`a.deref`))

	// Define anno + buggy defn, call it, then fix defn without repeating anno
	assert.Equal(t, "(Fn [Int Int] Int)", eval("anno add [Int Int] Int"))
	assert.Equal(t, "<fn add> : (Fn [Int Int] Int)", eval("defn add [x y]\n    x.+ 1"))
	assert.Equal(t, "3 : Int", eval("add 2 3"))

	// Failing edit preserves previous working defn
	errOut := eval("defn add [x y]\n    \"oops\"")
	assert.Contains(t, errOut, "TypeError")
	assert.Equal(t, "3 : Int", eval("add 2 3"))

	// Fix defn directly
	assert.Equal(t, "<fn add> : (Fn [Int Int] Int)", eval("defn add [x y]\n    x.+ y"))
	assert.Equal(t, "5 : Int", eval("add 2 3"))

	// Define protocol and impl, then edit impl in place
	assert.Equal(t, "<protocol Printable>", eval("protocol Printable [a]\n    anno show [a] Str"))
	assert.Equal(t, "Nil : Nil", evalSession(session, "impl Printable Int\n    defn show [n]\n        \"bad:\".concat (n.to_str)"))
	assert.Equal(t, `"bad:42" : Str`, eval("42.show"))

	assert.Equal(t, "Nil : Nil", evalSession(session, "impl Printable Int\n    defn show [n]\n        \"ok:\".concat (n.to_str)"))
	assert.Equal(t, `"ok:42" : Str`, eval("42.show"))

	// Verify REPL definitions do NOT pollute core module Exports
	coreMod, err := evaluator.LoadModule("core")
	require.NoError(t, err)
	_, leakedAdd := coreMod.Exports["add"]
	_, leakedProto := coreMod.Exports["Printable"]
	assert.False(t, leakedAdd)
	assert.False(t, leakedProto)
}

func TestSessionRecoversFromLexerParserAndRuntimePanics(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	eval := func(code string) string {
		var out bytes.Buffer
		session.EvalInput(code, &out)
		return out.String()
	}

	// Lexer errors should not panic
	assert.Contains(t, eval(`def s "unclosed`), "Unterminated string")
	assert.Contains(t, eval("do\n        + 1 2"), "Invalid increase in indent")

	// Missing module import should return error instead of log.Fatal
	assert.Contains(t, eval(`import non_existent_mod_abc`), "cannot load module")

	// Runtime panics should be caught cleanly without terminating the REPL
	_, err = session.Env.Set("__test_panic", &ast.BuiltIn{
		Token: &tokens.Token{Type: "builtin", Literal: "__test_panic"},
		EvalFn: func(_ *ast.List) (ast.Node, error) {
			panic("synthetic test panic")
		},
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{ast.AIntType},
			ReturnType: ast.AIntType,
		},
	})
	require.NoError(t, err)
	out := eval("__test_panic 99")
	assert.Contains(t, out, "Runtime panic:")

	// Session remains usable after errors/panics
	assert.Equal(t, "42 : Int\n", eval("40.+ 2"))
}

func TestSessionLoadsPackageDepsAndDevDeps(t *testing.T) {
	ws := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(ws, "mocklib", "src"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(ws, "mocklib", "pkg.xdn"), []byte("name \"mocklib\"\nuri \"https://github.com/org/mocklib\"\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(ws, "mocklib", "src", "m.sr"), []byte("def magic 123\n"), 0o644))

	appDir := filepath.Join(ws, "app")
	require.NoError(t, os.MkdirAll(filepath.Join(appDir, "src", "localmod"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(appDir, "pkg.xdn"), []byte("name \"my_app\"\ndev_deps\n    mock {:path \"../mocklib\"}\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(appDir, "src", "localmod", "l.sr"), []byte("def extra 7\n"), 0o644))

	orig, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(appDir))
	defer func() { _ = os.Chdir(orig) }()

	session, err := NewSession()
	require.NoError(t, err)
	eval := func(code string) string {
		var out bytes.Buffer
		session.EvalInput(code, &out)
		return out.String()
	}

	assert.NotContains(t, eval("import mock"), "Eval:")
	assert.NotContains(t, eval(`import "./src/localmod"`), "Eval:")
	assert.Equal(t, "130 : Int\n", eval("mock/magic.+ localmod/extra"))
}

func TestEditorReadLoopHistoryArrowEditingAndBackspace(t *testing.T) {
	history := NewHistory("")
	var renderOut bytes.Buffer

	runEditor := func(keys string, startLine int) (string, int, error) {
		renderOut.Reset()
		ed := &Editor{
			out:     &renderOut,
			history: history,
			buf:     NewBuffer(),
		}
		kr := NewKeyReader(strings.NewReader(keys))
		ren := NewRenderer(&renderOut, func() int { return 80 }, startLine)
		return ed.readLoop(kr, ren)
	}

	// 1. Type a multi-line defn with a typo ("oops") using auto-indent and Enter on blank line.
	code1, drawn1, err := runEditor("defn add [x y]\r+ x \"oops\"\r\r", 1)
	require.NoError(t, err)
	assert.Equal(t, "defn add [x y]\n    + x \"oops\"", code1)
	assert.Equal(t, 2, drawn1)
	history.Add(code1)

	// 2. Press Up on empty prompt -> recalls whole multi-line defn; edit with Backspace/Rune -> submit.
	code2, drawn2, err := runEditor("\x1b[A\x7f\x7f\x7f\x7f\x7f\x7fy\r\r", 3)
	require.NoError(t, err)
	assert.Equal(t, "defn add [x y]\n    + x y", code2)
	assert.Equal(t, 2, drawn2)
	history.Add(code2)

	// 3. Test Backspace on a new line with 2 indent levels (8 spaces) dedents 4 spaces per press and walks back.
	code3, drawn3, err := runEditor("impl Printable Int\rdefn show [n]\rstr n\r\x7f\x7f\x7f\x7fm\r\r", 5)
	require.NoError(t, err)
	assert.Equal(t, "impl Printable Int\n    defn show [n]\n        str m", code3)
	assert.Equal(t, 3, drawn3)

	// 4. Ctrl+C cancels cleanly without returning EOF.
	_, drawn4, err := runEditor("def x 1\x03", 8)
	assert.ErrorIs(t, err, ErrInterrupted)
	assert.Equal(t, 1, drawn4)

	// 5. Ctrl+D on empty buffer returns io.EOF.
	_, _, err = runEditor("\x04", 9)
	assert.ErrorIs(t, err, io.EOF)
}

func TestRunNonTTYPipedMultiline(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	input := "anno add [Int Int] Int\ndefn add [x y]\n    x.+ y\n\nadd 2 3\n"
	var out bytes.Buffer
	runNonTTY(session, strings.NewReader(input), &out)

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	require.Equal(t, 3, len(lines))
	assert.Equal(t, "(Fn [Int Int] Int)", lines[0])
	assert.Equal(t, "<fn add> : (Fn [Int Int] Int)", lines[1])
	assert.Equal(t, "5 : Int", lines[2])
}
