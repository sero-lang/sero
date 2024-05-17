package evaluator

import (
	"testing"

	"github.com/sero-lang/lm/object"
	"github.com/sero-lang/lm/parser"
	"github.com/stretchr/testify/assert"
)

func TestEval(t *testing.T) {
	//t.Run("test", func(t *testing.T) {
	// 		code := `
	// let greet
	// 	fn (name)
	// 		let greeting (if (= name "suren") "Yo" "Hello")
	// 		concat greeting " " name

	// greet "suren"
	// `
	// 		env := object.NewEnvironment()
	// 		p := parser.NewParser(code)
	// 		p.Parse()
	// 		var emptyErros []*parser.ParserError
	// 		assert.Equal(t, emptyErros, p.Errors)
	// 		evaluated := Eval(&p.Program, env)
	// 		assert.Equal(t, `"Yo suren"`, evaluated.Inspect())
	// 	})

	// 	t.Run("quote", func(t *testing.T) {
	// 		tests := []struct {
	// 			code     string
	// 			expected string
	// 		}{
	// 			{code: "quote 1", expected: "1"},
	// 			// {code: "type (quote 1)", expected: "int"},
	// 			{code: `quote "hello"`, expected: `"hello"`},
	// 			// {code: `type (quote "hello")`, expected: "string"},
	// 			{code: `quote x`, expected: "x"},
	// 			// {code: `type (quote x)`, expected: "symbol"},
	// 			{code: `quote (1 2 3 (a b))`, expected: `( 1 2 3 ( a b ) )`},
	// 			// {code: `type (quote (1 2 3))`, expected: "list"},
	// 		}

	// 		for _, test := range tests {
	// 			env := object.NewEnvironment()
	// 			p := parser.NewParser(test.code)
	// 			p.Parse()
	// 			var emptyErros []*parser.ParserError
	// 			assert.Equal(t, emptyErros, p.Errors)
	// 			evaluated := Eval(&p.Program, env)
	// 			assert.Equal(t, test.expected, evaluated.Inspect())
	// 		}
	// 	})

	t.Run("unquote", func(t *testing.T) {
		tests := []struct {
			code     string
			expected string
		}{
			{code: `quote (1 (unquote (+ 2 3)))`, expected: `( 1 5 )`},
		}

		for _, test := range tests {
			env := object.NewEnvironment()
			p := parser.NewParser(test.code)
			p.Parse()
			var emptyErros []*parser.ParserError
			assert.Equal(t, emptyErros, p.Errors)
			evaluated := Eval(&p.Program, env)
			assert.Equal(t, test.expected, evaluated.Inspect())
		}
	})
}
