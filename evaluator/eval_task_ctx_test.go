package evaluator

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func evalWithTaskCtxCode(t *testing.T, env *ast.Environment, code string, tc *TaskCtx) (ast.Node, error) {
	t.Helper()
	p := parser.NewParser(code)
	p.Parse()
	require.Empty(t, p.Errors, "parse errors for %s", code)
	return EvalWithTaskCtx(p.Program, env, nil, tc)
}

func TestRuntimeGoroutineSafety(t *testing.T) {
	t.Run("concurrent goroutines calling shared closures and reading shared Environment", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		_, err := evalTestCode(t, env, nil, `
def base 100

anno sum_to [Int Int] Int
defn sum_to [n acc]
    if (n.= 0)
        acc.+ base
        sum_to (n.- 1) (acc.+ n)
`)
		require.NoError(t, err)

		sumFn, ok := env.Get("sum_to")
		require.True(t, ok)

		const workers = 16
		var wg sync.WaitGroup
		errCh := make(chan error, workers)
		for i := 0; i < workers; i++ {
			n := int64(200 + i*10)
			wg.Add(1)
			go func(limit int64) {
				defer wg.Done()
				childEnv := ast.ExtendEnvironment(env)
				_, _ = childEnv.Set("local_tag", &ast.Number{Value: limit, Type: ast.AIntType})
				_ = env.LocalStore()
				_ = env.AllProtocols()
				_ = env.Frames()

				tc := NewTaskCtx(context.Background())
				defer tc.Release()

				res, callErr := applyCallable(
					sumFn,
					[]ast.Node{
						&ast.Number{Value: limit, Type: ast.AIntType},
						&ast.Number{Value: 0, Type: ast.AIntType},
					},
					nil,
					childEnv,
					tc,
				)
				if callErr != nil {
					errCh <- callErr
					return
				}
				want := fmt.Sprintf("%d", limit*(limit+1)/2+100)
				if res.String() != want {
					errCh <- fmt.Errorf("got %s, want %s", res.String(), want)
				}
			}(n)
		}
		wg.Wait()
		close(errCh)
		for err := range errCh {
			require.NoError(t, err)
		}
	})

	t.Run("concurrent LoadModule calls are race-free and return canonical module", func(t *testing.T) {
		WithIsolatedModules(func() {
			const workers = 12
			var wg sync.WaitGroup
			mods := make([]*ast.Module, workers)
			errs := make([]error, workers)
			for i := 0; i < workers; i++ {
				wg.Add(1)
				go func(idx int) {
					defer wg.Done()
					name := "core/cmd"
					if idx%2 == 1 {
						name = "core/cli"
					}
					mods[idx], errs[idx] = LoadModule(name)
				}(i)
			}
			wg.Wait()
			for i := 0; i < workers; i++ {
				require.NoError(t, errs[i])
				require.NotNil(t, mods[i])
			}
			for i := 2; i < workers; i += 2 {
				assert.Same(t, mods[0], mods[i])
			}
			for i := 3; i < workers; i += 2 {
				assert.Same(t, mods[1], mods[i])
			}
		})
	})
}

func TestTaskCtxCancellationAndShielding(t *testing.T) {
	t.Run("cancels infinite pure-CPU tail-recursive loop promptly", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		_, err := evalTestCode(t, env, nil, `
anno spin [Int] Int
defn spin [n]
    spin (n.+ 1)
`)
		require.NoError(t, err)

		tc := NewTaskCtx(context.Background())
		defer tc.Release()

		done := make(chan error, 1)
		go func() {
			_, runErr := evalWithTaskCtxCode(t, env, `spin 0`, tc)
			done <- runErr
		}()

		time.Sleep(15 * time.Millisecond)
		tc.Cancel()

		select {
		case runErr := <-done:
			require.Error(t, runErr)
			assert.True(t, errors.Is(runErr, ErrTaskCancelled), "expected ErrTaskCancelled, got %v", runErr)
		case <-time.After(2 * time.Second):
			t.Fatal("spin loop did not cancel promptly")
		}
	})

	t.Run("NewTaskCtxWithTimeout and parent cancellation cascade to children", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		_, err := evalTestCode(t, env, nil, `
anno spin [Int] Int
defn spin [n]
    spin (n.+ 1)
`)
		require.NoError(t, err)

		parent := NewTaskCtxWithTimeout(context.Background(), 25*time.Millisecond)
		defer parent.Release()
		child := NewTaskCtx(parent)
		defer child.Release()

		start := time.Now()
		_, runErr := evalWithTaskCtxCode(t, env, `spin 0`, child)
		elapsed := time.Since(start)

		require.Error(t, runErr)
		assert.True(t, errors.Is(runErr, ErrTaskCancelled), "expected ErrTaskCancelled, got %v", runErr)
		assert.Less(t, elapsed, 2*time.Second)
	})

	t.Run("shielding masks cancellation until matching ExitShield", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		_, err := evalTestCode(t, env, nil, `
anno add1 [Int] Int
defn add1 [x]
    x.+ 1
`)
		require.NoError(t, err)

		tc := NewTaskCtx(context.Background())
		defer tc.Release()

		tc.EnterShield()
		tc.EnterShield()
		tc.Cancel()

		// Still shielded (depth 2)
		val, runErr := evalWithTaskCtxCode(t, env, `add1 41`, tc)
		require.NoError(t, runErr)
		assert.Equal(t, "42", val.String())

		// Exit one shield level -> still shielded (depth 1)
		tc.ExitShield()
		val, runErr = evalWithTaskCtxCode(t, env, `add1 9`, tc)
		require.NoError(t, runErr)
		assert.Equal(t, "10", val.String())

		// Exit final shield level -> cancellation triggers immediately
		tc.ExitShield()
		_, runErr = evalWithTaskCtxCode(t, env, `add1 9`, tc)
		require.Error(t, runErr)
		assert.True(t, errors.Is(runErr, ErrTaskCancelled))
	})

	t.Run("Result.map_err callback inherits TaskCtx cancellation", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		_, err := evalTestCode(t, env, nil, `
anno spin_err [Str] Str
defn spin_err [s]
    spin_err s
`)
		require.NoError(t, err)

		tc := NewTaskCtxWithTimeout(context.Background(), 25*time.Millisecond)
		defer tc.Release()

		_, runErr := evalWithTaskCtxCode(t, env, `(Error "boom").map_err spin_err`, tc)
		require.Error(t, runErr)
		assert.True(t, errors.Is(runErr, ErrTaskCancelled), "expected ErrTaskCancelled, got %v", runErr)
	})

	t.Run("core/cmd subprocess cancels on TaskCtx cancel and runs cleanly when shielded", func(t *testing.T) {
		helperBin := os.Args[0]
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := fmt.Sprintf(`
import core/cmd [command]
def base (command %q ["-test.run=TestHelperProcess" "--" "sleep" "5000" "out" "err"])
def c (base.push_env "GO_WANT_HELPER_PROCESS" "1")
c.run
`, helperBin)

		tc := NewTaskCtx(context.Background())
		defer tc.Release()

		done := make(chan error, 1)
		start := time.Now()
		go func() {
			_, runErr := evalWithTaskCtxCode(t, env, code, tc)
			done <- runErr
		}()

		time.Sleep(40 * time.Millisecond)
		tc.Cancel()

		select {
		case runErr := <-done:
			require.Error(t, runErr)
			assert.True(t, errors.Is(runErr, ErrTaskCancelled), "expected ErrTaskCancelled, got %v", runErr)
			assert.Less(t, time.Since(start), 2*time.Second)
		case <-time.After(3 * time.Second):
			t.Fatal("subprocess was not cancelled promptly by TaskCtx")
		}

		// Shielded cleanup command on an already-cancelled TaskCtx still succeeds.
		tc.EnterShield()
		defer tc.ExitShield()
		cleanupCode := fmt.Sprintf(`
import core/cmd [command]
def base (command %q ["-test.run=TestHelperProcess" "--" "echo" "cleaned"])
def c (base.push_env "GO_WANT_HELPER_PROCESS" "1")
match (c.run)
    (Ok out)
        (:stdout out).to_utf8_lossy
    (Error _)
        "failed"
`, helperBin)
		cleanupEnv := ast.NewEnvironment()
		mustLoadBuiltins(t, cleanupEnv)
		val, runErr := evalWithTaskCtxCode(t, cleanupEnv, cleanupCode, tc)
		require.NoError(t, runErr)
		assert.Equal(t, "cleaned", val.String())
	})

	t.Run("core/cmd own :timeout_ms still returns Timeout ExecError on uncancelled TaskCtx", func(t *testing.T) {
		helperBin := os.Args[0]
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		tc := NewTaskCtx(context.Background())
		defer tc.Release()

		code := fmt.Sprintf(`
import core/cmd [command Timeout]
def base (command %q ["-test.run=TestHelperProcess" "--" "sleep" "2000" "out" "err"])
def c (:timeout_ms (base.push_env "GO_WANT_HELPER_PROCESS" "1") (Some 40))
match (c.run)
    (Ok _)
        :ok
    (Error (Timeout _))
        :timeout
    (Error _)
        :other
`, helperBin)
		val, err := evalWithTaskCtxCode(t, env, code, tc)
		require.NoError(t, err)
		assert.Equal(t, ":timeout", val.String())
	})
}
