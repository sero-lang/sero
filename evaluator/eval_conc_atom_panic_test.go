package evaluator

import (
	"testing"
	"time"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConcAtomRuntime(t *testing.T) {
	t.Run("deref, reset, swap, and re-entrant deref inside swap", func(t *testing.T) {
		env := setupConcTestEnv(t)
		code := `
def a (atom 1)
def v0 (a.deref)
a.reset 10
def v1 (a.deref)
def v2 (a.swap (fn [n] (+ n (a.deref))))
def v3 (a.deref)
[v0 v1 v2 v3]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "[ 1 10 20 20 ]", val.String())
	})

	t.Run("high-contention concurrent CAS swaps lose zero updates", func(t *testing.T) {
		env := setupConcTestEnv(t)
		code := `
def counter (atom 0)

anno inc_n [(Atom Int) Int] (Result Nil Str)
defn inc_n [a n]
    if (n.<= 0)
        Ok Nil
        do
            def _ (a.swap (fn [x] (+ x 1)))
            inc_n a (n.- 1)

def res
    with_scope
        fn [s]
            def t1 (s.spawn (fn [] (inc_n counter 200)))
            def t2 (s.spawn (fn [] (inc_n counter 200)))
            def t3 (s.spawn (fn [] (inc_n counter 200)))
            def t4 (s.spawn (fn [] (inc_n counter 200)))
            def _ (t1.await)
            def _ (t2.await)
            def _ (t3.await)
            def _ (t4.await)
            Ok (counter.deref)
res
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "(Ok 800)", val.String())
	})

	t.Run("swap with EvalError leaves atom value intact", func(t *testing.T) {
		env := setupConcTestEnv(t)
		_, err := env.Set("boom", &ast.BuiltIn{
			Token: &tokens.Token{Type: "builtin", Literal: "boom"},
			EvalFn: func(_ *ast.List) (ast.Node, error) {
				return nil, &EvalError{ErrorMsg: "kaboom"}
			},
			Type: &ast.FnType{
				Args:       []ast.TypeAsserter{ast.AIntType},
				ReturnType: ast.AIntType,
			},
		})
		require.NoError(t, err)

		code := `
def a (atom 42)
a.swap boom
`
		_, err = evalTestCode(t, env, nil, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "kaboom")

		val, err := evalTestCode(t, env, nil, `a.deref`)
		require.NoError(t, err)
		assert.Equal(t, "42", val.String())
	})
}

func TestConcPanicIsolationAndCleanup(t *testing.T) {
	registerPanicBuiltin := func(t *testing.T, env *ast.Environment) {
		t.Helper()
		_, err := env.Set("trigger_panic", &ast.BuiltIn{
			Token: &tokens.Token{Type: "builtin", Literal: "trigger_panic"},
			EvalFn: func(l *ast.List) (ast.Node, error) {
				msg := ast.Car(l).(*ast.String).Value
				panic(msg)
			},
			Type: &ast.FnType{
				Args:       []ast.TypeAsserter{ast.AStrType},
				ReturnType: ast.ANilType,
			},
		})
		require.NoError(t, err)
	}

	t.Run("child task panic converts to EvalError, runs own & sibling ensure cleanups, cancels siblings", func(t *testing.T) {
		env := setupConcTestEnv(t)
		registerPanicBuiltin(t, env)

		code := `
def cleaned (atom [])
with_scope
    fn [s]
        def _
            s.spawn
                fn []
                    with_finally
                        fn []
                            def _ (cleaned.swap (fn [xs] (xs.conj "sibling")))
                            Nil
                        fn []
                            sleep 5000
                            Ok Nil
        def _
            s.spawn
                fn []
                    with_finally
                        fn []
                            def _ (cleaned.swap (fn [xs] (xs.conj "panicker")))
                            Nil
                        fn []
                            sleep 10
                            trigger_panic "boom-in-child"
                            Ok Nil
        sleep 5000
        Ok Nil
`
		start := time.Now()
		_, err := evalTestCode(t, env, nil, code)
		elapsed := time.Since(start)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "task panicked: boom-in-child")
		assert.Less(t, elapsed, 2*time.Second)

		val, err := evalTestCode(t, env, nil, `(cleaned.deref).sort`)
		require.NoError(t, err)
		assert.Equal(t, "[ panicker sibling ]", val.String())
	})

	t.Run("scope body panic cancels and drains spawned children before propagating", func(t *testing.T) {
		env := setupConcTestEnv(t)
		registerPanicBuiltin(t, env)

		code := `
def drained (atom false)
with_scope
    fn [s]
        def _
            s.spawn
                fn []
                    with_finally
                        fn []
                            drained.reset true
                        fn []
                            sleep 5000
                            Ok Nil
        sleep 10
        trigger_panic "body-boom"
        Ok Nil
`
		var recovered any
		start := time.Now()
		func() {
			defer func() {
				recovered = recover()
			}()
			_, _ = evalTestCode(t, env, nil, code)
		}()
		elapsed := time.Since(start)
		assert.Equal(t, "body-boom", recovered)
		assert.Less(t, elapsed, 2*time.Second)

		val, err := evalTestCode(t, env, nil, `drained.deref`)
		require.NoError(t, err)
		assert.Equal(t, "true", val.String())
	})

	t.Run("os/exit inside child task drains siblings and propagates ExitSignal", func(t *testing.T) {
		WithIsolatedModules(func() {
			env := setupConcTestEnv(t)
			code := `
import core/os [exit]
def drained (atom false)
with_scope
    fn [s]
        def _
            s.spawn
                fn []
                    with_finally
                        fn []
                            drained.reset true
                        fn []
                            sleep 5000
                            Ok Nil
        def _
            s.spawn
                fn []
                    sleep 10
                    exit 7
                    Ok Nil
        sleep 5000
        Ok Nil
`
			var recovered any
			func() {
				defer func() {
					recovered = recover()
				}()
				_, _ = evalTestCode(t, env, nil, code)
			}()
			es, ok := recovered.(ExitSignal)
			require.True(t, ok, "expected ExitSignal, got %#v", recovered)
			assert.Equal(t, 7, es.Code)

			val, err := evalTestCode(t, env, nil, `drained.deref`)
			require.NoError(t, err)
			assert.Equal(t, "true", val.String())
		})
	})
}
