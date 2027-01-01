package evaluator

import (
	"bytes"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCorePrintAndIOModule(t *testing.T) {
	t.Run("prelude print, println, eprint, eprintln accept any ToStr value and work as first-class callbacks", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		ctx := ProcessContext{
			Stdout: &stdout,
			Stderr: &stderr,
		}

		WithIsolatedModules(func() {
			WithProcessContext(ctx, func() {
				env := ast.NewEnvironment()
				mustLoadBuiltins(t, env)
				require.NoError(t, LoadCorePrelude(env))
				code := `
derive [ToStr]
    struct Point {:x Int :y Int}

print "out:"
println (format "count={}" 3)
println 42
println true
println [1 2 3]
println (Point {:x 3 :y 4})
["a" "b"].each println
[7 8].each println
eprint "err:"
eprintln (format "code={}" 404)
[10 20].each eprintln
`
				val, err := evalTestCode(t, env, nil, code)
				require.NoError(t, err)
				assert.Equal(t, "Nil", val.String())
			})
		})

		assert.Equal(t, "out:count=3\n42\ntrue\n[ 1 2 3 ]\n(Point {:x 3 :y 4})\na\nb\n7\n8\n", stdout.String())
		assert.Equal(t, "err:code=404\n10\n20\n", stderr.String())
	})

	t.Run("core/io continues to re-export print, println, eprint, eprintln for selective and qualified imports", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		ctx := ProcessContext{
			Stdout: &stdout,
			Stderr: &stderr,
		}

		WithIsolatedModules(func() {
			WithProcessContext(ctx, func() {
				env := ast.NewEnvironment()
				mustLoadBuiltins(t, env)
				require.NoError(t, LoadCorePrelude(env))
				code := `
import core/io
import core/io [print println eprint eprintln]

print "a"
println 1
io/println "b"
eprint "c"
eprintln 2
io/eprintln "d"
`
				val, err := evalTestCode(t, env, nil, code)
				require.NoError(t, err)
				assert.Equal(t, "Nil", val.String())
			})
		})

		assert.Equal(t, "a1\nb\n", stdout.String())
		assert.Equal(t, "c2\nd\n", stderr.String())
	})

	t.Run("prelude dbg prints [line:col] expr/label = val to stderr, evaluates once, and works in -> pipelines", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		ctx := ProcessContext{
			Stdout: &stdout,
			Stderr: &stderr,
		}

		WithIsolatedModules(func() {
			WithProcessContext(ctx, func() {
				env := ast.NewEnvironment()
				mustLoadBuiltins(t, env)
				require.NoError(t, LoadCorePrelude(env))
				code := `anno traced [Int] Int
defn traced [n]
    print (format "eval:{};" n)
    n.* 10

def a (dbg (traced 3))
def b (dbg (a.+ 5) "plus_five")
def dyn_lbl (format "step_{}" 2)
def c (dbg b dyn_lbl)
def piped
    -> [1 2 3 4]
        .filter (fn [n] (n.> 1))
        dbg "filtered"
        .map (fn [n] (n.* 10))
        dbg "mapped"
        .count

format "{}|{}|{}|{}" a b c piped
`
				val, err := evalTestCode(t, env, nil, code)
				require.NoError(t, err)
				assert.Equal(t, "30|35|35|3", val.String())
			})
		})

		// `traced` ran exactly once, proving `dbg` evaluates its argument only once.
		assert.Equal(t, "eval:3;", stdout.String())
		assert.Equal(t,
			"[6:7] ( traced 3 ) = 30\n"+
				"[7:7] plus_five = 35\n"+
				"[9:7] step_2 = 35\n"+
				"[13:9] filtered = [ 2 3 4 ]\n"+
				"[15:9] mapped = [ 20 30 40 ]\n",
			stderr.String(),
		)
	})

	t.Run("statically rejects non-ToStr arguments, invalid arity, and private __io_* imports", func(t *testing.T) {
		cases := []struct {
			name    string
			code    string
			wantSub string
		}{
			{
				name:    "println rejects nominal struct without ToStr",
				code:    "struct Opaque {:x Int}\nprintln (Opaque {:x 1})",
				wantSub: "does not satisfy constraint (ToStr Opaque)",
			},
			{
				name:    "eprintln rejects multi-arg",
				code:    `eprintln "a" "b"`,
				wantSub: "expected 1 arguments, got 2",
			},
			{
				name:    "dbg rejects nominal struct without ToStr",
				code:    "struct Opaque {:x Int}\ndbg (Opaque {:x 1})",
				wantSub: "no implementation of protocol ToStr for Opaque",
			},
			{
				name:    "dbg rejects non-Str label",
				code:    `dbg 42 99`,
				wantSub: "expected (Vec Str)",
			},
			{
				name:    "dbg rejects 0 arguments",
				code:    `(dbg)`,
				wantSub: "dbg: expected 1 or 2 arguments (dbg expr) or (dbg expr label)",
			},
			{
				name:    "dbg rejects 3 arguments",
				code:    `(dbg 1 "a" "extra")`,
				wantSub: "dbg: expected 1 or 2 arguments (dbg expr) or (dbg expr label)",
			},
			{
				name:    "private __io_println is not exported from core",
				code:    `import core [__io_println]`,
				wantSub: "does not export '__io_println'",
			},
			{
				name:    "private __io_println is not exported from core/io",
				code:    `import core/io [__io_println]`,
				wantSub: "does not export '__io_println'",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				WithIsolatedModules(func() {
					env := ast.NewEnvironment()
					mustLoadBuiltins(t, env)
					require.NoError(t, LoadCorePrelude(env))
					_, err := evalTestCode(t, env, nil, tc.code)
					require.Error(t, err)
					assert.Contains(t, err.Error(), tc.wantSub)
				})
			})
		}
	})
}
