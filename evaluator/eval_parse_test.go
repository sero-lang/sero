package evaluator

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/parser"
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

func TestCoreParserParseAndEval(t *testing.T) {
	code := `import core [Err]
import core/parser [parse]
let good
    match (parse "let a 10\n+ a 5\n")
        (Err e)
            0
        (Ok prog)
            eval prog
let bad
    match (parse "(+ 1 2")
        (Err e)
            e.contains? "Parser error"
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
		assert.Equal(t, `[ 15 true ]`, val.String())
	})
}

func TestCoreParserPreservesSyntaxNodesInExprStruct(t *testing.T) {
	code := `import core [Err]
import core/parser [parse]
struct Holder {:ast (List Expr)}
let src "defn f [..xs]\n    let q 'foo\n    let m {:a ~xs}\n    xs\n"
match (parse src)
    (Err e)
        e
    (Ok prog)
        let h (Holder {:ast prog})
        match (car (h :ast))
            None
                ""
            (Some head)
                str head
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
