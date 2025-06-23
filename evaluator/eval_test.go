package evaluator

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/parser"
	"github.com/stretchr/testify/assert"
)

func TestEval(t *testing.T) {
	t.Run("test", func(t *testing.T) {
		code := `
let greet
	fn [name]
		let greeting (if (= name "suren") "Yo" "Hello")
		concat greeting " " name

greet "suren"
	`
		env := ast.NewEnvironment()
		LoadBuiltins(env)
		p := parser.NewParser(code)
		p.Parse()
		var emptyErros []*parser.ParserError
		assert.Equal(t, emptyErros, p.Errors)
		evaluated := Eval(p.Program, env, nil)
		assert.Equal(t, `"Yo suren"`, evaluated.String())
	})

	t.Run("quote", func(t *testing.T) {
		tests := []struct {
			code     string
			expected string
		}{
			{code: "quote 1", expected: "1"},
			{code: "quote '1", expected: "( ' 1 )"},
			// {code: "type (quote 1)", expected: "int"},
			{code: `quote "hello"`, expected: `"hello"`},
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
			evaluated := Eval(p.Program, env, nil)
			assert.Equal(t, test.expected, evaluated.String())
		}
	})

	t.Run("syntax quote", func(t *testing.T) {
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
			evaluated := Eval(p.Program, env, nil)
			assert.Equal(t, test.expected, evaluated.String())
		}
	})

	t.Run("macro", func(t *testing.T) {
		defn := `
defmacro defn [name args ..body]
	` + "`let ~name (fn ~args ~..body)" + `

defn greet [name]
	let greeting (if (= name "suren") "Yo" "Hello")
	concat greeting " " name

greet "suren"
`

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
			{code: defn, expected: `"Yo suren"`},
			{code: cond, expected: `"it is true"`},
		}

		for _, test := range tests {
			env := ast.NewEnvironment()
			LoadBuiltins(env)
			p := parser.NewParser(test.code)
			p.Parse()
			var emptyErros []*parser.ParserError
			assert.Equal(t, emptyErros, p.Errors)
			evaluated := Eval(p.Program, env, nil)
			assert.Equal(t, test.expected, evaluated.String())
		}
	})

	t.Run("match", func(t *testing.T) {
		handleNil := `
let return-option
	fn [toggle]
		if (= toggle 0)
			nil
			[:some toggle]

match (return-option 0)
	nil "Got nil."
	[:some value] (concat "Got a value: " value)
`

		handleSome := `
let return-option
	fn [toggle]
		if (= toggle 0)
			nil
			[:some "non 0"]

match (return-option 2)
	[:pass blah] "won't execute this"
	nil "Got nil."
	[:some value]
		"blah"
		concat "Got " value
`

		tests := []struct {
			code     string
			expected string
		}{
			{code: handleNil, expected: `"Got nil."`},
			{code: handleSome, expected: `"Got non 0"`},
		}

		for _, test := range tests {
			env := ast.NewEnvironment()
			LoadBuiltins(env)
			p := parser.NewParser(test.code)
			p.Parse()
			var emptyErros []*parser.ParserError
			assert.Equal(t, emptyErros, p.Errors)
			evaluated := Eval(p.Program, env, nil)
			assert.Equal(t, test.expected, evaluated.String())
		}
	})
}
