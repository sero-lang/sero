package evaluator

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/parser"
	"github.com/stretchr/testify/assert"
)

func TestEval(t *testing.T) {
	// t.Run("test", func(t *testing.T) {
	// 	code := `
	// let greet
	// fn (name)
	// 	let greeting (if (= name "suren") "Yo" "Hello")
	// 	concat greeting " " name

	// greet "suren"
	// `
	// 	env := NewEnvironment()
	// 	p := parser.NewParser(code)
	// 	p.Parse()
	// 	var emptyErros []*parser.ParserError
	// 	assert.Equal(t, emptyErros, p.Errors)
	// 	evaluated := Eval(p.Program, env)
	// 	assert.Equal(t, `"Yo suren"`, evaluated.String())
	// })

	// t.Run("quote", func(t *testing.T) {
	// 	tests := []struct {
	// 		code     string
	// 		expected string
	// 	}{
	// 		{code: "quote 1", expected: "1"},
	// 		{code: "quote '1", expected: "( ' 1 )"},
	// 		// {code: "type (quote 1)", expected: "int"},
	// 		{code: `quote "hello"`, expected: `"hello"`},
	// 		// {code: `type (quote "hello")`, expected: "string"},
	// 		{code: `quote x`, expected: "x"},
	// 		// {code: `type (quote x)`, expected: "symbol"},
	// 		{code: `quote (1 2 3 (a b))`, expected: `( 1 2 3 ( a b ) )`},
	// 		{code: `quote '(1 2 3 (a b))`, expected: `( ' ( 1 2 3 ( a b ) ) )`},
	// 		// {code: `type (quote (1 2 3))`, expected: "list"},
	// 	}

	// 	for _, test := range tests {
	// 		env := NewEnvironment()
	// 		p := parser.NewParser(test.code)
	// 		p.Parse()
	// 		var emptyErros []*parser.ParserError
	// 		assert.Equal(t, emptyErros, p.Errors)
	// 		evaluated := Eval(p.Program, env)
	// 		assert.Equal(t, test.expected, evaluated.String())
	// 	}
	// })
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
			evaluated := Eval(p.Program, env)
			assert.Equal(t, test.expected, evaluated.String())
		}
	})

	// backtick design options
	// 1. 2 types of backticks \t`* and \s`*
	// 2. 1 type of backtick and introduce a syntax for end of indent based list, may be . as in fullstop
	t.Run("macro", func(t *testing.T) {
		code := `
defmacro defn (name args body)
	` + "`let ~name (fn ~args ~body)" + `

defn identity (x) x

identity 1
`

		cond := `
defmacro cond (..body)
	let first (car body)
	let rest (cdr body)
	` + "`if ~(car first) (do ~..(cdr first)) ~(if (= nil (car rest)) nil (eval (cons 'cond rest)))" + `

cond
	(= 1 2) "it is false"
	(= 1 1) "it is true"
`
		tests := []struct {
			code     string
			expected string
		}{
			{code: code, expected: `1`},
			{code: cond, expected: `"it is true"`},
		}

		for _, test := range tests {
			env := ast.NewEnvironment()
			LoadBuiltins(env)
			p := parser.NewParser(test.code)
			p.Parse()
			var emptyErros []*parser.ParserError
			assert.Equal(t, emptyErros, p.Errors)
			evaluated := Eval(p.Program, env)
			assert.Equal(t, test.expected, evaluated.String())
		}
	})
}
