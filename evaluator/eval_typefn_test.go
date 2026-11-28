package evaluator

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/parser"
	"github.com/stretchr/testify/assert"
)

func TestParameterizedType(t *testing.T) {
	t.Run("basic parameterized type definition", func(t *testing.T) {
		code := `
type Maybe [t]
    Union Nil t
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
		assert.Contains(t, evaluated.String(), "type Maybe")
	})

	t.Run("parameterized type with type application", func(t *testing.T) {
		code := `
type Maybe [t]
    Union Nil t
type MaybeInt (Maybe Int)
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
		// MaybeInt should be a CustomType wrapping Union of Nil and Int
		assert.Contains(t, evaluated.String(), "MaybeInt")
	})

	t.Run("parameterized Result with two type params", func(t *testing.T) {
		code := `
type Result [e t]
    Union e t
type StringResult (Result Str Int)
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
		// StringResult should be a CustomType wrapping Union of Str and Int
		assert.Contains(t, evaluated.String(), "StringResult")
	})
}
