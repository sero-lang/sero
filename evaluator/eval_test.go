package evaluator

import (
	"testing"

	"github.com/sero-lang/lm/object"
	"github.com/sero-lang/lm/parser"
	"github.com/stretchr/testify/assert"
)

func TestEval(t *testing.T) {
	code := `
let greet
	fn (name)
		let greeting (if (= name "suren") "Yo" "Hello")
		concat greeting " " name

greet "suren"
`
	env := object.NewEnvironment()
	p := parser.NewParser(code)
	p.Parse()
	var emptyErros []*parser.ParserError
	assert.Equal(t, emptyErros, p.Errors)
	evaluated := Eval(&p.Program, env)
	assert.Equal(t, `"Yo suren"`, evaluated.Inspect())
}
