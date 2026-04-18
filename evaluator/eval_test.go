package evaluator

import (
	"log"
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/parser"
	"github.com/stretchr/testify/assert"
)

// mustLoadBuiltins is a test helper that loads builtins or fails the test.
func mustLoadBuiltins(t *testing.T, env *ast.Environment) {
	t.Helper()
	if _, err := LoadBuiltins(env); err != nil {
		t.Fatalf("failed to load builtins: %v", err)
	}
}

func TestEval(t *testing.T) {
	ast.ConnectCircularReferences()
	t.Run("test", func(t *testing.T) {
		code := `
type greet
	Fn [Str] Str
defn greet [name]
	let greeting
		if (= name "suren") "Yo" "Hello"
	concat greeting " " name

greet "suren"
	`
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		p := parser.NewParser(code)
		p.Parse()
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		assert.Equal(t, `Yo suren`, evaluated.String())
	})

	t.Run("custom type", func(t *testing.T) {
		code1 := `
type MyInt Int
type YourInt Int
type +1 (Fn [MyInt] MyInt)
defn +1 [num]
	MyInt (+ num 1)
+1 (MyInt 1)
`
		code2 := `
type MyInt Int
type YourInt Int
type +1 (Fn [MyInt] MyInt)
defn +1 [num]
	MyInt (+ num 1)
+1 (YourInt 1)
`
		tests := []struct {
			code     string
			expected string
		}{
			{code: code1, expected: "2"},
			{code: code2, expected: "Eval: 7:1: Undeclared function +1\n"},
		}

		for _, test := range tests {
			env := ast.NewEnvironment()
			mustLoadBuiltins(t, env)
			p := parser.NewParser(test.code)
			p.Parse()
			var emptyErros []*parser.ParserError
			assert.Equal(t, emptyErros, p.Errors)
			evaluated, err := Eval(p.Program, env, nil)
			if err != nil {
				assert.Equal(t, test.expected, err.Error())
				return
			}
			assert.Equal(t, test.expected, evaluated.String())
		}
	})

	t.Run("quote", func(t *testing.T) {
		tests := []struct {
			code     string
			expected string
		}{
			{code: "quote 1", expected: "1"},
			{code: "quote '1", expected: "( ' 1 )"},
			// {code: "type (quote 1)", expected: "int"},
			{code: `quote "hello"`, expected: `hello`},
			// {code: `type (quote "hello")`, expected: "string"},
			{code: `quote x`, expected: "x"},
			// {code: `type (quote x)`, expected: "symbol"},
			{code: `quote (1 2 3 (a b))`, expected: `( 1 2 3 ( a b ) )`},
			{code: `quote '(1 2 3 (a b))`, expected: `( ' ( 1 2 3 ( a b ) ) )`},
			// {code: `type (quote (1 2 3))`, expected: "list"},
		}

		for _, test := range tests {
			env := ast.NewEnvironment()
			p := parser.NewParser(test.code)
			p.Parse()
			var emptyErros []*parser.ParserError
			assert.Equal(t, emptyErros, p.Errors)
			evaluated, err := Eval(p.Program, env, nil)
			if err != nil {
				t.Fatalf("Eval error: %s", err)
			}
			assert.Equal(t, test.expected, evaluated.String())
		}
	})

	t.Run("syntax quote", func(t *testing.T) {
		// TODO: time to work on union type
		code := "`a ~..(list 1 2) c"
		tests := []struct {
			code     string
			expected string
		}{
			{code: code, expected: "( a 1 2 c )"},
		}

		for _, test := range tests {
			env := ast.NewEnvironment()
			mustLoadBuiltins(t, env)
			p := parser.NewParser(test.code)
			p.Parse()
			var emptyErros []*parser.ParserError
			assert.Equal(t, emptyErros, p.Errors)
			evaluated, err := Eval(p.Program, env, nil)
			if err != nil {
				t.Fatalf("Eval error: %s", err)
			}
			assert.Equal(t, test.expected, evaluated.String())
		}
	})

	// in macro use classic lists
	// i.e. after ` use () for lists
	t.Run("cond", func(t *testing.T) {
		cond := `
cond
	(= 1 2) "it is false"
	(= 1 3) "it is false"
	(= 1 1) "it is true"
`
		tests := []struct {
			code     string
			expected string
		}{
			{code: cond, expected: `it is true`},
		}

		module, err := LoadModule("core")
		if err != nil {
			log.Fatal("enable to load core module %w", err)
		}

		for _, test := range tests {
			env := ast.NewEnvironment()
			mustLoadBuiltins(t, env)
			env.Set("cond", module.Exports["cond"])
			p := parser.NewParser(test.code)
			p.Parse()
			var emptyErros []*parser.ParserError
			assert.Equal(t, emptyErros, p.Errors)
			evaluated, err := Eval(p.Program, env, nil)
			if err != nil {
				t.Fatalf("Eval error: %s", err)
			}
			assert.Equal(t, test.expected, evaluated.String())
		}
	})

	t.Run("exec - simple command", func(t *testing.T) {
		tests := []struct {
			code     string
			expected string
		}{
			{code: `exec "echo hello" {}`, expected: "hello\n"},
			{code: `exec "printf 'hello'" {}`, expected: "hello"},
			{code: `exec "printf 'test'" {}`, expected: "test"},
		}

		for _, test := range tests {
			env := ast.NewEnvironment()
			mustLoadBuiltins(t, env)
			p := parser.NewParser(test.code)
			p.Parse()
			var emptyErrors []*parser.ParserError
			assert.Equal(t, emptyErrors, p.Errors)
			evaluated, err := Eval(p.Program, env, nil)
			if err != nil {
				t.Fatalf("Eval error: %s", err)
			}
			assert.Equal(t, test.expected, evaluated.String())
		}
	})

	t.Run("exec - command with pipes", func(t *testing.T) {
		code := `exec "echo hello | tr 'h' 'H'" {}`
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		p := parser.NewParser(code)
		p.Parse()
		var emptyErrors []*parser.ParserError
		assert.Equal(t, emptyErrors, p.Errors)
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		assert.Equal(t, "Hello\n", evaluated.String())
	})

	t.Run("exec - failing command returns vector", func(t *testing.T) {
		code := `exec "exit 42" {}`
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		p := parser.NewParser(code)
		p.Parse()
		var emptyErrors []*parser.ParserError
		assert.Equal(t, emptyErrors, p.Errors)
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		// Should return a vector with [exit_code stderr]
		vec, ok := evaluated.(*ast.Vector)
		assert.True(t, ok, "expected a vector on command failure")
		assert.Equal(t, 2, len(vec.Value), "expected vector with 2 elements")
		// Check exit code
		exitCode, ok := vec.Value[0].(*ast.Number)
		assert.True(t, ok, "expected first element to be a number")
		assert.Equal(t, int64(42), exitCode.Value)
	})

	t.Run("exec - with string interpolation", func(t *testing.T) {
		code := `
let name "world"
exec (concat "echo hello " name) {}
`
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		p := parser.NewParser(code)
		p.Parse()
		var emptyErrors []*parser.ParserError
		assert.Equal(t, emptyErrors, p.Errors)
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		assert.Equal(t, "hello world\n", evaluated.String())
	})

	t.Run("$ macro - simple command", func(t *testing.T) {
		code := `$ "echo hello"`

		module, err := LoadModule("core")
		if err != nil {
			log.Fatal("unable to load core module %w", err)
		}

		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		env.Set("$", module.Exports["$"])
		p := parser.NewParser(code)
		p.Parse()
		var emptyErrors []*parser.ParserError
		assert.Equal(t, emptyErrors, p.Errors)
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		assert.Equal(t, "hello\n", evaluated.String())
	})

	t.Run("exec - with working directory", func(t *testing.T) {
		code := `exec "pwd" {:dir "/tmp"}`
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		p := parser.NewParser(code)
		p.Parse()
		var emptyErrors []*parser.ParserError
		assert.Equal(t, emptyErrors, p.Errors)
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		// On macOS, /tmp is a symlink to /private/tmp
		result := evaluated.String()
		assert.True(t, result == "/tmp\n" || result == "/private/tmp\n",
			"expected /tmp or /private/tmp, got %s", result)
	})

	t.Run("exec - with environment variables", func(t *testing.T) {
		code := `exec "echo $MY_TEST_VAR" {:env ["MY_TEST_VAR" "hello_from_env"]}`
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		p := parser.NewParser(code)
		p.Parse()
		var emptyErrors []*parser.ParserError
		assert.Equal(t, emptyErrors, p.Errors)
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		assert.Equal(t, "hello_from_env\n", evaluated.String())
	})

	t.Run("exec - with dir and env", func(t *testing.T) {
		code := `exec "pwd && echo $MY_VAR" {:dir "/tmp" :env ["MY_VAR" "test_value"]}`
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		p := parser.NewParser(code)
		p.Parse()
		var emptyErrors []*parser.ParserError
		assert.Equal(t, emptyErrors, p.Errors)
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		result := evaluated.String()
		// Should contain both the directory and the env var
		assert.Contains(t, result, "tmp")
		assert.Contains(t, result, "test_value")
	})
}
