package evaluator

import (
	"bytes"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCoreIOModule(t *testing.T) {
	t.Run("print, println, eprint, eprintln write Str to stdout/stderr via ProcessContext", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		ctx := ProcessContext{
			Stdout: &stdout,
			Stderr: &stderr,
		}

		WithIsolatedModules(func() {
			WithProcessContext(ctx, func() {
				env := ast.NewEnvironment()
				mustLoadBuiltins(t, env)
				code := `
import core [format]
import core/io [print println eprint eprintln]

print "out:"
println (format "count={}" 3)
eprint "err:"
eprintln (format "code={}" 404)
["a" "b"].each println
`
				val, err := evalTestCode(t, env, nil, code)
				require.NoError(t, err)
				assert.Equal(t, "Nil", val.String())
			})
		})

		assert.Equal(t, "out:count=3\na\nb\n", stdout.String())
		assert.Equal(t, "err:code=404\n", stderr.String())
	})

	t.Run("statically rejects non-Str arguments and extra arguments", func(t *testing.T) {
		cases := []struct {
			name    string
			code    string
			wantSub string
		}{
			{
				name:    "println rejects Int",
				code:    "import core/io [println]\nprintln 42",
				wantSub: "expected Str, got Int",
			},
			{
				name:    "eprintln rejects multi-arg",
				code:    "import core/io [eprintln]\neprintln \"a\" \"b\"",
				wantSub: "expected 1 arguments, got 2",
			},
			{
				name:    "global print is no longer built-in",
				code:    `print "hi"`,
				wantSub: "Undeclared function print",
			},
			{
				name:    "global println is no longer built-in",
				code:    `println "hi"`,
				wantSub: "Undeclared function println",
			},
			{
				name:    "private __io_* bindings are not exported",
				code:    `import core/io [__io_println]`,
				wantSub: "does not export '__io_println'",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				WithIsolatedModules(func() {
					env := ast.NewEnvironment()
					mustLoadBuiltins(t, env)
					_, err := evalTestCode(t, env, nil, tc.code)
					require.Error(t, err)
					assert.Contains(t, err.Error(), tc.wantSub)
				})
			})
		}
	})
}
