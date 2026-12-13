package evaluator

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/stretchr/testify/assert"
)

func TestEvalStruct(t *testing.T) {
	t.Run("struct get and immutable copy-on-update set", func(t *testing.T) {
		code := `
struct User {
    :id Int
    :username Str
}

anno get-username [User] Str
defn get-username [user]
    user :username

let auser (User {:id 1 :username "blah"})
let updated ((auser :id 2) :username "alicia")
"".join [((auser :id).to_str) ":" (get-username auser) "|" ((updated :id).to_str) ":" (get-username updated)]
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
		assert.Equal(t, `1:blah|2:alicia`, evaluated.String())
	})

	t.Run("unnamed struct copy-on-update does not mutate original or siblings", func(t *testing.T) {
		code := `
let base {:x 1 :y "orig"}
let b1 (base :x 10)
let b2 (base :y "changed")
"".join [((base :x).to_str) ":" (base :y) "|" ((b1 :x).to_str) ":" (b1 :y) "|" ((b2 :x).to_str) ":" (b2 :y)]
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
		assert.Equal(t, `1:orig|10:orig|1:changed`, evaluated.String())
	})

	t.Run("parameterized nominal struct copy-on-update preserves nominal wrapper and original", func(t *testing.T) {
		code := `
struct Box [t] {
    :value t
    :label Str
}

impl (Box t)
    anno show [(Box t)] Str
        where (ToStr t)
    defn show [b]
        "=".join [(b :label) ((b :value).to_str)]

let b1 (Box {:value 1 :label "a"})
let b2 ((b1 :value 42) :label "b")
"|".join [(b1.show) (b2.show)]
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
		assert.Equal(t, `a=1|b=42`, evaluated.String())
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
		// count should be 0 (default value for Int)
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
		// items should be [] (empty vector)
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
		// active should be false (default value for Bool)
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
