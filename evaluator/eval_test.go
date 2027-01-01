package evaluator

import (
	"log"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/stretchr/testify/assert"
)

func TestEval(t *testing.T) {
	t.Run("test", func(t *testing.T) {
		code := `
anno greet [Str] Str
defn greet [name]
    def greeting
        if (name.= "alice") "Yo" "Hello"
    " ".join [greeting name]

greet "alice"
    `
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		p := parser.NewParser(code)
		p.Parse()
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		assert.Equal(t, `Yo alice`, evaluated.String())
	})

	t.Run("custom type", func(t *testing.T) {
		code1 := `
type MyInt Int
type YourInt Int
anno +1 [MyInt] MyInt
defn +1 [num]
    MyInt ((unwrap num).+ 1)
+1 (MyInt 1)
`
		code2 := `
type MyInt Int
type YourInt Int
anno +1 [MyInt] MyInt
defn +1 [num]
    MyInt ((unwrap num).+ 1)
+1 (YourInt 1)
`
		tests := []struct {
			code     string
			expected string
		}{
			{code: code1, expected: "(MyInt 2)"},
			{code: code2, expected: "TypeError: 7:4: +1: argument 1: expected MyInt, got YourInt\n"},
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
    (1.= 2) "it is false"
    (1.= 3) "it is false"
    (1.= 1) "it is true"
    true "fallback"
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
}
