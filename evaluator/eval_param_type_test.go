package evaluator

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/stretchr/testify/assert"
)

func TestParameterizedType(t *testing.T) {
	t.Run("basic parameterized type definition", func(t *testing.T) {
		code := `
type Opt [t]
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
		assert.Contains(t, evaluated.String(), "type Opt")
	})

	t.Run("parameterized type with type application", func(t *testing.T) {
		code := `
type Opt [t]
    Union Nil t
type OptInt (Opt Int)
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
		assert.Contains(t, evaluated.String(), "OptInt")
	})

	t.Run("parameterized Either with two type params", func(t *testing.T) {
		code := `
type Either [e t]
    Union e t
type StringEither (Either Str Int)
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
		assert.Contains(t, evaluated.String(), "StringEither")
	})
}
