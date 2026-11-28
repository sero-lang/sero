package evaluator

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/parser"
	"github.com/stretchr/testify/assert"
)

func TestEvalStruct(t *testing.T) {
	t.Run("struct", func(t *testing.T) {
		code := `
struct User {
    :name Str
    :age Int
}

anno get-name [User] Str
defn get-name [user]
    user :name

let user (User {:name "alice" :age 30})
user :name "alicia"
get-name user
    `
		env := ast.NewEnvironment()
		if _, err := LoadBuiltins(env); err != nil {
			t.Fatal(err)
		}
		p := parser.NewParser(code)
		p.Parse()
		if len(p.Errors) != 0 {
			t.Fatalf("Parser error: %s", p.Errors[0].Error)
		}
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		assert.Equal(t, `alicia`, evaluated.String())
	})

	t.Run("struct with default values", func(t *testing.T) {
		// Test that missing fields get zero values (Go-like behavior)
		code := `
struct Config {
    :name Str
    :count Int
    :items (Vec Str)
    :active Bool
}

let config (Config {:name "test"})
config :count
    `
		env := ast.NewEnvironment()
		if _, err := LoadBuiltins(env); err != nil {
			t.Fatal(err)
		}
		p := parser.NewParser(code)
		p.Parse()
		if len(p.Errors) != 0 {
			t.Fatalf("Parser error: %s", p.Errors[0].Error)
		}
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		// :count should be 0 (default value for Int)
		count := evaluated.(*ast.Number)
		assert.Equal(t, int64(0), count.Value)
	})

	t.Run("struct default value for vector", func(t *testing.T) {
		code := `
struct Config {
    :name Str
    :items (Vec Str)
}

let config (Config {:name "test"})
config :items
    `
		env := ast.NewEnvironment()
		if _, err := LoadBuiltins(env); err != nil {
			t.Fatal(err)
		}
		p := parser.NewParser(code)
		p.Parse()
		if len(p.Errors) != 0 {
			t.Fatalf("Parser error: %s", p.Errors[0].Error)
		}
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		// :items should be [] (empty vector)
		items := evaluated.(*ast.Vector)
		assert.Equal(t, 0, len(items.Value))
	})

	t.Run("struct default value for bool", func(t *testing.T) {
		code := `
struct Config {
    :name Str
    :active Bool
}

let config (Config {:name "test"})
config :active
    `
		env := ast.NewEnvironment()
		if _, err := LoadBuiltins(env); err != nil {
			t.Fatal(err)
		}
		p := parser.NewParser(code)
		p.Parse()
		if len(p.Errors) != 0 {
			t.Fatalf("Parser error: %s", p.Errors[0].Error)
		}
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		// :active should be false (default value for Bool)
		active := evaluated.(*ast.Boolean)
		assert.Equal(t, false, active.Value)
	})

	t.Run("struct with all fields provided", func(t *testing.T) {
		// Verify that providing all fields still works
		code := `
struct Point {
    :x Int
    :y Int
}

let p (Point {:x 10 :y 20})
+ (p :x) (p :y)
    `
		env := ast.NewEnvironment()
		if _, err := LoadBuiltins(env); err != nil {
			t.Fatal(err)
		}
		p := parser.NewParser(code)
		p.Parse()
		if len(p.Errors) != 0 {
			t.Fatalf("Parser error: %s", p.Errors[0].Error)
		}
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		num := evaluated.(*ast.Number)
		assert.Equal(t, int64(30), num.Value)
	})
}
