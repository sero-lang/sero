package evaluator

import (
	"bytes"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCoreOSModule(t *testing.T) {
	t.Run("args, env, print/println, and eprint/eprintln use ProcessContext", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		fakeEnv := map[string]string{
			"PORT":  "8080",
			"EMPTY": "",
		}
		ctx := ProcessContext{
			Args:   []string{"staging", "--port", "9000"},
			Stdout: &stdout,
			Stderr: &stderr,
			LookupEnv: func(k string) (string, bool) {
				v, ok := fakeEnv[k]
				return v, ok
			},
		}

		WithIsolatedModules(func() {
			WithProcessContext(ctx, func() {
				env := ast.NewEnvironment()
				mustLoadBuiltins(t, env)
				code := `
import core/os [args env]
import core/io [print println eprint eprintln]
print "out:"
println "ok"
eprint "err:"
eprintln "warn"
list (args) (env "PORT") (env "EMPTY") (env "MISSING")
`
				val, err := evalTestCode(t, env, nil, code)
				require.NoError(t, err)
				assert.Equal(t, "( [ staging --port 9000 ] (Some 8080) (Some ) None )", val.String())
			})
		})

		assert.Equal(t, "out:ok\n", stdout.String())
		assert.Equal(t, "err:warn\n", stderr.String())
	})

	t.Run("exit panics with ExitSignal carrying status code", func(t *testing.T) {
		WithIsolatedModules(func() {
			env := ast.NewEnvironment()
			mustLoadBuiltins(t, env)
			code := `
import core/os [exit]
exit 2
`
			var recovered any
			func() {
				defer func() { recovered = recover() }()
				_, _ = evalTestCode(t, env, nil, code)
			}()
			sig, ok := recovered.(ExitSignal)
			require.True(t, ok, "expected ExitSignal, got %T (%v)", recovered, recovered)
			assert.Equal(t, 2, sig.Code)
		})
	})

	t.Run("private __os_* bindings and moved eprint/eprintln are not exported from core/os", func(t *testing.T) {
		WithIsolatedModules(func() {
			env := ast.NewEnvironment()
			mustLoadBuiltins(t, env)
			_, err := evalTestCode(t, env, nil, `import core/os [__os_args]`)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "does not export '__os_args'")

			_, err = evalTestCode(t, env, nil, `import core/os [eprintln]`)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "does not export 'eprintln'")
		})
	})
}
