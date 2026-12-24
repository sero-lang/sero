package evaluator

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCoreParserExportsAndPrivacy(t *testing.T) {
	WithIsolatedModules(func() {
		mod, err := LoadModule("core/parser")
		require.NoError(t, err)
		assert.Contains(t, mod.Exports, "parse")
		assert.NotContains(t, mod.Exports, "__parser_parse")
		assert.Len(t, mod.Exports, 1)
	})
}

func TestCoreParserParseAndInspect(t *testing.T) {
	code := `import core/parser [parse]
def good
    match (parse "def a 10\n+ a 5\n")
        (Error e)
            0
        (Ok prog)
            match prog
                (list 'do (list 'def 'a 10) (list '+ 'a 5))
                    prog.count
                _
                    0
def bad
    match (parse "(+ 1 2")
        (Error e)
            e.includes? "Parser error"
        (Ok _)
            false
[good bad]
`
	WithIsolatedModules(func() {
		p := parser.NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)

		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		val, err := Eval(p.Program, env, nil)
		require.NoError(t, err)
		assert.Equal(t, `[ 3 true ]`, val.String())

		// Runtime eval special form is removed from user code.
		_, evalErr := evalTestCode(t, env, nil, `eval '(+ 1 2)`)
		require.Error(t, evalErr)
		assert.Contains(t, evalErr.Error(), "Undeclared function eval")
	})
}

func TestCoreParserPreservesSyntaxNodesInExprStruct(t *testing.T) {
	code := `import core/parser [parse]
struct Holder {:ast (List Expr)}
def src "defn f [..xs]\n    let q 'foo\n    let m {:a ~xs}\n    xs\n"
match (parse src)
    (Error e)
        e
    (Ok prog)
        def h (Holder {:ast prog})
        match ((:ast h).first)
            None
                ""
            (Some head)
                head.to_str
`
	WithIsolatedModules(func() {
		p := parser.NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)

		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		val, err := Eval(p.Program, env, nil)
		require.NoError(t, err)
		assert.Equal(t, "do", val.String())
	})
}
