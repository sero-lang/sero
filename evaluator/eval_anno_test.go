package evaluator

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/stretchr/testify/assert"
)

func TestAnno(t *testing.T) {
	t.Run("shorthand anno with indented return type", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
anno check [Str]
    Result Str Str
defn check [status]
    if (= status "ok") (Ok "good") (Error "bad")

match (check "ok")
    (Error e) e
    (Ok s) s
`
		p := parser.NewParser(code)
		p.Parse()
		var emptyErrors []*parser.ParserError
		assert.Equal(t, emptyErrors, p.Errors)
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		assert.Equal(t, "good", evaluated.String())
	})

	t.Run("2-arg anno with indented Fn", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
anno add
    Fn [Int Int] Int
defn add [a b]
    + a b
add 3 4
`
		p := parser.NewParser(code)
		p.Parse()
		var emptyErrors []*parser.ParserError
		assert.Equal(t, emptyErrors, p.Errors)
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		assert.Equal(t, "7", evaluated.String())
	})

	t.Run("reusable named function type with anno", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
alias Transform (Fn [Int] Int)

anno add1 Transform
defn add1 [x]
    + x 1

anno add2 Transform
defn add2 [x]
    + x 2

+ (add1 10) (add2 10)
`
		p := parser.NewParser(code)
		p.Parse()
		var emptyErrors []*parser.ParserError
		assert.Equal(t, emptyErrors, p.Errors)
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		assert.Equal(t, "23", evaluated.String())
		// Transform type must remain intact in env after being used by anno/defn
		_, exists := env.Get("Transform")
		assert.True(t, exists, "named function type should remain in env")
	})

	t.Run("polymorphic dispatch via protocol and impl", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
protocol Describable [a]
    anno describe [a] Str

impl Describable Int
    defn describe [x]
        "an int"

impl Describable Str
    defn describe [x]
        "a str"

" and ".join [(42.describe) ("hi".describe)]
`
		p := parser.NewParser(code)
		p.Parse()
		var emptyErrors []*parser.ParserError
		assert.Equal(t, emptyErrors, p.Errors)
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		assert.Equal(t, "an int and a str", evaluated.String())
	})

	t.Run("duplicate top-level defn errors", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
anno describe [Int] Str
defn describe [x]
    "an int"

anno describe [Str] Str
defn describe [x]
    "a str"
`
		p := parser.NewParser(code)
		p.Parse()
		var emptyErrors []*parser.ParserError
		assert.Equal(t, emptyErrors, p.Errors)
		_, err := Eval(p.Program, env, nil)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "redefinition of 'describe'")
	})

	t.Run("zero-arg function with anno", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
anno answer [] Int
defn answer []
    42
answer
`
		p := parser.NewParser(code)
		p.Parse()
		var emptyErrors []*parser.ParserError
		assert.Equal(t, emptyErrors, p.Errors)
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		assert.Equal(t, "42", evaluated.String())
	})

	t.Run("defn without anno errors cleanly", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
defn missing [x]
    x
`
		p := parser.NewParser(code)
		p.Parse()
		var emptyErrors []*parser.ParserError
		assert.Equal(t, emptyErrors, p.Errors)
		_, err := Eval(p.Program, env, nil)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "Undeclared function missing")
		assert.Contains(t, err.Error(), "'anno'")
	})

	t.Run("anno rejects non-function type", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
anno bad Int
`
		p := parser.NewParser(code)
		p.Parse()
		var emptyErrors []*parser.ParserError
		assert.Equal(t, emptyErrors, p.Errors)
		_, err := Eval(p.Program, env, nil)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "anno requires a function type")
	})

	t.Run("type does not accidentally satisfy defn", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		p1 := parser.NewParser(`struct User {:name Str}`)
		p1.Parse()
		var emptyErrors []*parser.ParserError
		assert.Equal(t, emptyErrors, p1.Errors)
		_, err := Eval(p1.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}

		p2 := parser.NewParser("defn User [x]\n    x\n")
		p2.Parse()
		assert.Equal(t, emptyErrors, p2.Errors)
		_, err = Eval(p2.Program, env, nil)
		assert.Error(t, err)
		// User type must not have been deleted from env
		_, exists := env.Get("User")
		assert.True(t, exists, "failed defn must not erase User type from env")
	})
}
