package evaluator

import (
	"io/fs"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCoreConcStdlibEndToEnd(t *testing.T) {
	t.Run("core/conc exports macros and combinators and runs cleanly under race detector", func(t *testing.T) {
		WithIsolatedModules(func() {
			env := ast.NewEnvironment()
			mustLoadBuiltins(t, env)

			code := `
import core/conc [
    Scope Task Chan SelectCase
    SendError ChannelClosed
    TimeoutError TimedOut Failed
    scope spawn try_spawn spawn_ok ensure select
    chan sleep
    settle all_or_errors first_ok race timeout retry pmap
]

def cleaned ((Chan Str) 4)

def dash
    scope
        def a (spawn (do (sleep 5) (Ok 10)))
        def b (spawn (do (sleep 5) (Ok 32)))
        def opt (try_spawn (Error "non-fatal"))
        def fallback ((opt.await).unwrap_or 0)
        Ok (((a.await).+ (b.await)).+ fallback)

def timed
    scope {:timeout_ms 25}
        def _
            spawn
                ensure (do (def _ (cleaned.send "cleaned")) Nil)
                    sleep 5000
                    Ok 1
        sleep 5000
        Ok 0

def slow_fn
    fn []
        ensure (do (def _ (cleaned.send "loser")) Nil)
            sleep 5000
            Ok "slow"

def fast_fn
    fn []
        sleep 5
        Ok "fast"

def won (first_ok [slow_fn (fn [] (Error "err")) fast_fn])

def mapped
    pmap 3 [1 2 3 4 5]
        fn [x]
            sleep 3
            if (x.= 99)
                Error "never"
                Ok (x.+ 10)

def settled
    settle [
        (fn [] (Ok 1))
        (fn [] (Error "bad"))
        (fn [] (Ok 3))
    ]

def ch ((Chan Int) 1)
def _ (ch.send 7)
def sel
    select
        (recv ch v)
            v.unwrap_or 0
        (after 500)
            0

cleaned.close
def c1 (cleaned.recv)
def c2 (cleaned.recv)

[dash timed won mapped settled sel (c1.some?) (c2.some?)]
`
			val, err := evalTestCode(t, env, nil, code)
			require.NoError(t, err)
			assert.Equal(t, "[ (Ok 42) (Error TimedOut) (Ok fast) (Ok [ 11 12 13 14 15 ]) [ (Ok 1) (Error bad) (Ok 3) ] 7 true true ]", val.String())
		})
	})

	t.Run("module-qualified core/conc import exposes primitives, types, and combinators", func(t *testing.T) {
		WithIsolatedModules(func() {
			env := ast.NewEnvironment()
			mustLoadBuiltins(t, env)

			code := `
import core/conc c

def mapped
    c/pmap 2 [2 4 6]
        fn [x]
            if (x.= 0)
                Error "zero"
                Ok (x.+ 1)

def timed (c/timeout 20 (fn [] (do (c/sleep 5000) (Ok 1))))
def ch ((c/Chan Int) 1)
def _ (ch.send 9)
[mapped timed (ch.recv)]
`
			val, err := evalTestCode(t, env, nil, code)
			require.NoError(t, err)
			assert.Equal(t, "[ (Ok [ 3 5 7 ]) (Error TimedOut) (Some 9) ]", val.String())
		})
	})

	t.Run("core/conc files are embedded in core.FS for standalone scripts", func(t *testing.T) {
		for _, path := range []string{
			"conc/conc.sr",
			"conc/macros.sr",
			"conc/ops.sr",
		} {
			data, err := fs.ReadFile(core.FS, path)
			require.NoError(t, err, "embedded core.FS should contain %s", path)
			assert.NotEmpty(t, data)
		}
	})

	t.Run("spawn outside scope reports a compile-time type error", func(t *testing.T) {
		WithIsolatedModules(func() {
			env := ast.NewEnvironment()
			mustLoadBuiltins(t, env)

			code := `
import core/conc [spawn]
spawn (Ok 1)
`
			_, err := evalTestCode(t, env, nil, code)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "Undeclared symbol")
		})
	})
}
