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
type User {
	:name Str
	:age Int
}

type get-name (Fn [User] Str)
defn get-name [user]
	user :name

let user (User {:name "suren" :age 36})
user :name "sureno"
get-name user
	`
		env := ast.NewEnvironment()
		LoadBuiltins(env)
		p := parser.NewParser(code)
		p.Parse()
		if len(p.Errors) != 0 {
			t.Fatalf("Parser error: %s", p.Errors[0].Error)
		}
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		assert.Equal(t, `sureno`, evaluated.String())
	})
}
