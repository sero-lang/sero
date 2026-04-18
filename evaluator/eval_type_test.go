package evaluator

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/parser"
	"github.com/stretchr/testify/assert"
)

// setupTestEnv creates an environment with core module loaded
// Use this for tests that need Maybe, Result, or other core exports
func setupTestEnv(t *testing.T) *ast.Environment {
	ast.ConnectCircularReferences()

	module, err := LoadModule("core")
	if err != nil {
		t.Fatalf("Failed to load core module: %s", err)
	}

	env := ast.NewEnvironment()
	if _, err := LoadBuiltins(env); err != nil {
		t.Fatalf("Failed to load builtins: %s", err)
	}

	// Load core exports
	if defn, ok := module.Exports["defn"]; ok {
		env.Set("defn", defn)
	}
	if maybe, ok := module.Exports["Maybe"]; ok {
		env.Set("Maybe", maybe)
	}
	if result, ok := module.Exports["Result"]; ok {
		env.Set("Result", result)
	}

	return env
}

func TestTypeFn(t *testing.T) {
	ast.ConnectCircularReferences()

	t.Run("basic typefn definition", func(t *testing.T) {
		code := `
typefn Maybe [t]
	Union Nil t
`
		env := ast.NewEnvironment()
		if _, err := LoadBuiltins(env); err != nil {
			t.Fatal(err)
		}
		p := parser.NewParser(code)
		p.Parse()
		var emptyErrors []*parser.ParserError
		assert.Equal(t, emptyErrors, p.Errors)
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		assert.Contains(t, evaluated.String(), "typefn Maybe")
	})

	t.Run("typefn with type application", func(t *testing.T) {
		code := `
typefn Maybe [t]
	Union Nil t
type MaybeInt (Maybe Int)
`
		env := ast.NewEnvironment()
		if _, err := LoadBuiltins(env); err != nil {
			t.Fatal(err)
		}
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

	t.Run("typefn Result with two type params", func(t *testing.T) {
		code := `
typefn Result [e t]
	Union e t
type StringResult (Result Str Int)
`
		env := ast.NewEnvironment()
		if _, err := LoadBuiltins(env); err != nil {
			t.Fatal(err)
		}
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

func TestMatch(t *testing.T) {
	ast.ConnectCircularReferences()

	t.Run("match literal int", func(t *testing.T) {
		code := `
let x 1
match x
	1
		"one"
	2
		"two"
`
		env := ast.NewEnvironment()
		if _, err := LoadBuiltins(env); err != nil {
			t.Fatal(err)
		}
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
`
		env := ast.NewEnvironment()
		if _, err := LoadBuiltins(env); err != nil {
			t.Fatal(err)
		}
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
		if _, err := LoadBuiltins(env); err != nil {
			t.Fatal(err)
		}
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
		if _, err := LoadBuiltins(env); err != nil {
			t.Fatal(err)
		}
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
		if _, err := LoadBuiltins(env); err != nil {
			t.Fatal(err)
		}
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

	t.Run("match nil", func(t *testing.T) {
		code := `
let x nil
match x
	Nil
		"is nil"
	(Int n)
		"is int"
`
		env := ast.NewEnvironment()
		if _, err := LoadBuiltins(env); err != nil {
			t.Fatal(err)
		}
		p := parser.NewParser(code)
		p.Parse()
		var emptyErrors []*parser.ParserError
		assert.Equal(t, emptyErrors, p.Errors)
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		assert.Equal(t, "is nil", evaluated.String())
	})

	t.Run("match with union type", func(t *testing.T) {
		env := setupTestEnv(t)
		code1 := `
type Err Str
type do-something (Fn [Str] (Result Err Str))
defn do-something [switch]
	if (= switch "ok") "success" (Err "something went wrong")

match (do-something "ok")
	(Err e)
		concat "error: " e
	(Str val) val
`

		code2 := `
type Err Str
type do-something (Fn [Str] (Result Err Str))
defn do-something [switch]
	if (= switch "ok") "success" (Err "something went wrong")

match (do-something "not ok")
	(Err e)
		concat "error: " e
	(Str val) val
`
		tests := []struct {
			code     string
			expected string
		}{
			{code: code1, expected: "success"},
			{code: code2, expected: "error: something went wrong"},
		}

		for _, test := range tests {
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

func TestMapType(t *testing.T) {
	ast.ConnectCircularReferences()

	t.Run("map type definition", func(t *testing.T) {
		code := `
type MyMap (Map Str Int)
`
		env := ast.NewEnvironment()
		if _, err := LoadBuiltins(env); err != nil {
			t.Fatal(err)
		}
		p := parser.NewParser(code)
		p.Parse()
		var emptyErrors []*parser.ParserError
		assert.Equal(t, emptyErrors, p.Errors)
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		assert.Contains(t, evaluated.String(), "Map")
	})
}
