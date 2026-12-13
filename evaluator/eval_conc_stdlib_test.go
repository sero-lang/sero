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

let cleaned ((Chan Str) 4)

let dash
    scope
        let a (spawn (do (sleep 5) (Ok 10)))
        let b (spawn (do (sleep 5) (Ok 32)))
        let opt (try_spawn (Error "non-fatal"))
        let fallback ((opt.await).unwrap_or 0)
        Ok (+ (+ (a.await) (b.await)) fallback)

let timed
    scope {:timeout_ms 25}
        let _
            spawn
                ensure (do (let _ (cleaned.send "cleaned")) Nil)
                    sleep 5000
                    Ok 1
        sleep 5000
        Ok 0

let slow_fn
    fn []
        ensure (do (let _ (cleaned.send "loser")) Nil)
            sleep 5000
            Ok "slow"

let fast_fn
    fn []
        sleep 5
        Ok "fast"

let won (first_ok [slow_fn (fn [] (Error "err")) fast_fn])

let mapped
    pmap 3 [1 2 3 4 5]
        fn [x]
            sleep 3
            if (= x 99)
                Error "never"
                Ok (+ x 10)

let settled
    settle [
        (fn [] (Ok 1))
        (fn [] (Error "bad"))
        (fn [] (Ok 3))
    ]

let ch ((Chan Int) 1)
let _ (ch.send 7)
let sel
    select
        (recv ch v)
            v.unwrap_or 0
        (after 500)
            0

cleaned.close
let c1 (cleaned.recv)
let c2 (cleaned.recv)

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

let mapped
    c/pmap 2 [2 4 6]
        fn [x]
            if (= x 0)
                Error "zero"
                Ok (+ x 1)

let timed (c/timeout 20 (fn [] (do (c/sleep 5000) (Ok 1))))
let ch ((c/Chan Int) 1)
let _ (ch.send 9)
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
