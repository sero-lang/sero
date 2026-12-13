package evaluator

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/stretchr/testify/assert"
)

func TestMatch(t *testing.T) {
	t.Run("match literal int", func(t *testing.T) {
		code := `
let x 1
match x
    1
        "one"
    2
        "two"
    _
        "other"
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
		assert.Equal(t, "one", evaluated.String())
	})

	t.Run("match literal string", func(t *testing.T) {
		code := `
let x "hello"
match x
    "world"
        "wrong"
    "hello"
        "correct"
    _
        "other"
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
		assert.Equal(t, "correct", evaluated.String())
	})

	t.Run("match type with binding", func(t *testing.T) {
		code := `
let x 42
match x
    (Int n)
        + n 1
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
		assert.Equal(t, "43", evaluated.String())
	})

	t.Run("match custom type", func(t *testing.T) {
		code := `
type UserId Int
let id (UserId 123)
match id
    (UserId n)
        + n 1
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
		assert.Equal(t, "124", evaluated.String())
	})

	t.Run("match vector destructure", func(t *testing.T) {
		code := `
let v [1 2]
match v
    [a b]
        + a b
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
		assert.Equal(t, "3", evaluated.String())
	})

	t.Run("match Nil", func(t *testing.T) {
		code := `
let x Nil
match x
    Nil
        "is Nil"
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
		assert.Equal(t, "is Nil", evaluated.String())
	})

	t.Run("match with Result enum", func(t *testing.T) {
		code1 := `
anno do-something [Str] (Result Str Str)
defn do-something [switch]
    if (= switch "ok") (Ok "success") (Error "something went wrong")

match (do-something "ok")
    (Error e)
        "error: ".concat e
    (Ok val) val
`

		code2 := `
anno do-something [Str] (Result Str Str)
defn do-something [switch]
    if (= switch "ok") (Ok "success") (Error "something went wrong")

match (do-something "not ok")
    (Error e)
        "error: ".concat e
    (Ok val) val
`
		tests := []struct {
			code     string
			expected string
		}{
			{code: code1, expected: "success"},
			{code: code2, expected: "error: something went wrong"},
		}

		for _, test := range tests {
			env := setupTestEnv(t)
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
}
