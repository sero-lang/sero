package evaluator

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/parser"
	"github.com/stretchr/testify/assert"
)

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
		LoadBuiltins(env)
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
			LoadBuiltins(env)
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
			LoadBuiltins(env)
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
	t.Run("macro", func(t *testing.T) {
		cond := `
defmacro cond [..body]
	let first (car body)
	let rest (cdr body)
	` + "`if ~(car first) (do ~..(cdr first)) ~(if (= nil (car rest)) nil (eval (cons 'cond rest)))" + `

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

		for _, test := range tests {
			env := ast.NewEnvironment()
			LoadBuiltins(env)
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

	t.Run("struct", func(t *testing.T) {
		code := `
type User {
	name Str
	age Int
}

type get-name (Fn [User] Str)
defn get-name [user]
	user 'name

let user (User {name "suren" age 36})
user 'name "sureno"
get-name user
	`
		env := ast.NewEnvironment()
		LoadBuiltins(env)
		p := parser.NewParser(code)
		p.Parse()
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		assert.Equal(t, `sureno`, evaluated.String())
	})
}
