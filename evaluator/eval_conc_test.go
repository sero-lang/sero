package evaluator

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupConcTestEnv(t *testing.T) *ast.Environment {
	t.Helper()
	env := ast.NewEnvironment()
	mustLoadBuiltins(t, env)
	require.NoError(t, loadConcPrimitivesIntoEnv(env))
	return env
}

func TestConcScopeAndTasks(t *testing.T) {
	t.Run("fan-out, multi-await, and Result.map_err tagged errors", func(t *testing.T) {
		env := setupConcTestEnv(t)
		code := `
enum DashErr
    UserFailed Str
    OrdersFailed Int

anno fetch_user [Int] (Result Str Str)
defn fetch_user [id]
    sleep 10
    Ok ("user-".concat (id.to_str))

anno fetch_orders [Int] (Result Int Int)
defn fetch_orders [id]
    sleep 10
    Ok (id.+ 100)

anno load_dashboard [Int] (Result [Str Int Int] DashErr)
defn load_dashboard [id]
    with_scope
        fn [s]
            def u (s.spawn (fn [] ((fetch_user id).map_err UserFailed)))
            def o (s.spawn (fn [] ((fetch_orders id).map_err OrdersFailed)))
            ; awaiting same task twice returns cached result safely
            Ok [(u.await) (o.await) (o.await)]

load_dashboard 7
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "(Ok [ user-7 107 107 ])", val.String())
	})

	t.Run("normal scope exit waits for unawaited background children", func(t *testing.T) {
		env := setupConcTestEnv(t)
		code := `
def log ((Chan Str) 4)
def res
    with_scope
        fn [s]
            def _
                s.spawn
                    fn []
                        sleep 20
                        def _ (log.send "child-1")
                        Ok Nil
            def _
                s.spawn
                    fn []
                        sleep 10
                        def _ (log.send "child-2")
                        Ok Nil
            Ok "done"
log.close
def a (log.recv)
def b (log.recv)
def c (log.recv)
[res (a.some?) (b.some?) (c.none?)]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "[ (Ok done) true true true ]", val.String())
	})

	t.Run("fail-fast cancels blocking and pure-CPU siblings and runs shielded with_finally", func(t *testing.T) {
		env := setupConcTestEnv(t)
		code := `
anno spin [Int] (Result Int Str)
defn spin [n]
    spin (n.+ 1)

def cleanups ((Chan Str) 4)

def res
    with_scope
        fn [s]
            def _
                s.spawn
                    fn []
                        with_finally (fn [] (do (def _ (cleanups.send "sleep-cleaned")) Nil))
                            fn []
                                sleep 5000
                                Ok 1
            def _
                s.spawn
                    fn []
                        with_finally (fn [] (do (def _ (cleanups.send "cpu-cleaned")) Nil))
                            fn []
                                spin 0
            def _
                s.spawn
                    fn []
                        sleep 15
                        Error "boom"
            sleep 5000
            Ok 99

cleanups.close
def c1 (cleanups.recv)
def c2 (cleanups.recv)
def c3 (cleanups.recv)
[res (c1.some?) (c2.some?) (c3.none?)]
`
		start := time.Now()
		val, err := evalTestCode(t, env, nil, code)
		elapsed := time.Since(start)
		require.NoError(t, err)
		assert.Equal(t, "[ (Error boom) true true true ]", val.String())
		assert.Less(t, elapsed, 2*time.Second)
	})

	t.Run("body returning Error directly cancels running children and runs their cleanup", func(t *testing.T) {
		env := setupConcTestEnv(t)
		code := `
def cleanups ((Chan Str) 2)
def res
    with_scope
        fn [s]
            def _
                s.spawn
                    fn []
                        with_finally (fn [] (do (def _ (cleanups.send "cleaned")) Nil))
                            fn []
                                sleep 5000
                                Ok 1
            sleep 15
            Error "body-failed"
cleanups.close
[res (cleanups.recv)]
`
		start := time.Now()
		val, err := evalTestCode(t, env, nil, code)
		elapsed := time.Since(start)
		require.NoError(t, err)
		assert.Equal(t, "[ (Error body-failed) (Some cleaned) ]", val.String())
		assert.Less(t, elapsed, 2*time.Second)
	})

	t.Run("Scope.cancel stops background children without failing body Ok return", func(t *testing.T) {
		env := setupConcTestEnv(t)
		code := `
anno spinner [Int] (Result Nil Str)
defn spinner [n]
    sleep 5
    spinner (n.+ 1)

def cleanups ((Chan Str) 2)
def res
    with_scope
        fn [s]
            def _
                s.spawn
                    fn []
                        with_finally (fn [] (do (def _ (cleanups.send "spinner-stopped")) Nil))
                            fn []
                                spinner 0
            sleep 20
            s.cancel
            Ok "finished"

cleanups.close
[res (cleanups.recv)]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "[ (Ok finished) (Some spinner-stopped) ]", val.String())
	})

	t.Run("try_spawn pattern isolates non-fatal child errors without cancelling siblings", func(t *testing.T) {
		env := setupConcTestEnv(t)
		code := `
anno risky [] (Result Int Str)
defn risky []
    sleep 5
    Error "optional-miss"

with_scope
    fn [s]
        def opt_task (s.spawn (fn [] (Ok (risky))))
        def main_task
            s.spawn
                fn []
                    sleep 20
                    Ok 42
        def fallback ((opt_task.await).unwrap_or 10)
        Ok (fallback.+ (main_task.await))
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "(Ok 52)", val.String())
	})

	t.Run("spawning onto an escaped closed scope fails cleanly at runtime", func(t *testing.T) {
		env := setupConcTestEnv(t)
		code := `
def leaked ((Chan (Scope Str)) 1)
def _
    with_scope
        fn [s]
            def _ (leaked.send s)
            Ok Nil
match (leaked.recv)
    None
        "unexpected"
    (Some dead_scope)
        def _ (dead_scope.spawn (fn [] (Ok 1)))
        "should-not-reach"
`
		_, err := evalTestCode(t, env, nil, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot spawn onto a closed scope")
	})

	t.Run("outer scope cancellation drains nested inner scope and runs inner cleanup", func(t *testing.T) {
		env := setupConcTestEnv(t)
		code := `
def log ((Chan Str) 4)
def res
    with_scope
        fn [outer]
            def _
                outer.spawn
                    fn []
                        def _
                            with_scope
                                fn [inner]
                                    def _
                                        inner.spawn
                                            fn []
                                                with_finally (fn [] (do (def _ (log.send "inner-child-cleaned")) Nil))
                                                    fn []
                                                        sleep 5000
                                                        Ok Nil
                                    sleep 5000
                                    Ok Nil
                        Ok Nil
            def _
                outer.spawn
                    fn []
                        sleep 20
                        Error "outer-boom"
            sleep 5000
            Ok Nil
log.close
[res (log.recv)]
`
		start := time.Now()
		val, err := evalTestCode(t, env, nil, code)
		elapsed := time.Since(start)
		require.NoError(t, err)
		assert.Equal(t, "[ (Error outer-boom) (Some inner-child-cleaned) ]", val.String())
		assert.Less(t, elapsed, 2*time.Second)
	})
}

func TestConcScopeTimeout(t *testing.T) {
	t.Run("succeeds with Ok before deadline, TimedOut on expiry, Failed e on child error", func(t *testing.T) {
		env := setupConcTestEnv(t)
		code := `
def ok_res
    with_scope_timeout 500
        fn [s]
            def t
                s.spawn
                    fn []
                        sleep 10
                        Ok 42
            Ok (t.await)

def cleanups ((Chan Str) 2)
def timed_res
    with_scope_timeout 30
        fn [s]
            def _
                s.spawn
                    fn []
                        with_finally (fn [] (do (def _ (cleanups.send "timeout-cleaned")) Nil))
                            fn []
                                sleep 5000
                                Ok 1
            sleep 5000
            Ok 1
cleanups.close

def err_res
    with_scope_timeout 500
        fn [s]
            def _
                s.spawn
                    fn []
                        sleep 10
                        Error "db-down"
            sleep 5000
            Ok 1

[ok_res timed_res (cleanups.recv) err_res]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "[ (Ok 42) (Error TimedOut) (Some timeout-cleaned) (Error (Failed db-down)) ]", val.String())
	})

	t.Run("times out even if body returned Ok early while background child hangs", func(t *testing.T) {
		env := setupConcTestEnv(t)
		code := `
with_scope_timeout 30
    fn [s]
        def _
            s.spawn
                fn []
                    sleep 5000
                    Ok Nil
        Ok "early"
`
		start := time.Now()
		val, err := evalTestCode(t, env, nil, code)
		elapsed := time.Since(start)
		require.NoError(t, err)
		assert.Equal(t, "(Error TimedOut)", val.String())
		assert.Less(t, elapsed, 2*time.Second)
	})
}

func TestConcChannelsAndPipelines(t *testing.T) {
	t.Run("buffered drain after close, idempotent close, and safe send on closed chan", func(t *testing.T) {
		env := setupConcTestEnv(t)
		code := `
def ch ((Chan Str) 2)
def s1 (ch.send "a")
def s2 (ch.send "b")
ch.close
ch.close
def s3 (ch.send "c")
def r1 (ch.recv)
def r2 (ch.recv)
def r3 (ch.recv)
[s1 s2 s3 r1 r2 r3]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "[ (Ok Nil) (Ok Nil) (Error ChannelClosed) (Some a) (Some b) None ]", val.String())
	})

	t.Run("unbuffered rendezvous and blocked sender waking with ChannelClosed on close", func(t *testing.T) {
		env := setupConcTestEnv(t)
		code := `
def ch ((Chan Int) 0)
def blocked ((Chan Int) 0)
with_scope
    fn [s]
        def prod
            s.spawn
                fn []
                    def _ (ch.send 10)
                    def _ (ch.send 20)
                    ch.close
                    Ok Nil
        def cons
            s.spawn
                fn []
                    def a ((ch.recv).unwrap_or 0)
                    def b ((ch.recv).unwrap_or 0)
                    def c (ch.recv)
                    Ok [a b (c.none?)]
        def sender_on_closed
            s.spawn
                fn []
                    def res (blocked.send 99)
                    Ok res
        def _
            s.spawn
                fn []
                    sleep 15
                    blocked.close
                    Ok Nil
        def _ (prod.await)
        Ok [(cons.await) (sender_on_closed.await)]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "(Ok [ [ 10 20 true ] (Error ChannelClosed) ])", val.String())
	})

	t.Run("multi-stage TCO pipeline with back-pressure and bidirectional chan inference", func(t *testing.T) {
		env := setupConcTestEnv(t)
		code := `
anno make_pipe [] (Chan Int)
defn make_pipe []
    chan 4

anno produce [(Chan Int) Int Int] (Result Nil Str)
defn produce [out cur limit]
    if (cur.> limit)
        Ok Nil
        do
            def _ (out.send cur)
            produce out (cur.+ 1) limit

anno double_stage [(Chan Int) (Chan Int)] (Result Nil Str)
defn double_stage [in out]
    match (in.recv)
        None
            Ok Nil
        (Some x)
            def _ (out.send (x.+ x))
            double_stage in out

anno sum_stage [(Chan Int) Int] (Result Int Str)
defn sum_stage [in acc]
    match (in.recv)
        None
            Ok acc
        (Some x)
            sum_stage in (acc.+ x)

def c1 (make_pipe)
def c2 (make_pipe)

with_scope
    fn [s]
        def _
            s.spawn
                fn []
                    with_finally (fn [] (c1.close)) (fn [] (produce c1 1 100))
        def _
            s.spawn
                fn []
                    with_finally (fn [] (c2.close)) (fn [] (double_stage c1 c2))
        def total (s.spawn (fn [] (sum_stage c2 0)))
        Ok (total.await)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "(Ok 10100)", val.String())
	})

	t.Run("concurrent senders, receivers, and closer never panic or race", func(t *testing.T) {
		env := setupConcTestEnv(t)
		code := `
anno spam [(Chan Int) Int] (Result Nil Str)
defn spam [ch n]
    if (n.= 0)
        Ok Nil
        match (ch.send n)
            (Ok _)
                spam ch (n.- 1)
            (Error ChannelClosed)
                Ok Nil

anno drain [(Chan Int) Int] (Result Int Str)
defn drain [ch count]
    match (ch.recv)
        None
            Ok count
        (Some _)
            drain ch (count.+ 1)

def ch ((Chan Int) 8)
with_scope
    fn [s]
        def _ (s.spawn (fn [] (spam ch 200)))
        def _ (s.spawn (fn [] (spam ch 200)))
        def _ (s.spawn (fn [] (spam ch 200)))
        def r1 (s.spawn (fn [] (drain ch 0)))
        def r2 (s.spawn (fn [] (drain ch 0)))
        def _
            s.spawn
                fn []
                    sleep 5
                    ch.close
                    ch.close
                    Ok Nil
        Ok (((r1.await).+ (r2.await)).>= 0)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "(Ok true)", val.String())
	})
}

func TestConcSelectAndSubprocessCancellation(t *testing.T) {
	t.Run("select_run handles on_recv, on_send, closed drain, and on_after", func(t *testing.T) {
		env := setupConcTestEnv(t)
		code := `
def rx ((Chan Str) 2)
def _ (rx.send "queued")
rx.close

def r_drained
    select_run
        on_recv rx (fn [opt] (opt.unwrap_or "empty"))
        on_after 500 (fn [] "timeout")

def r_closed
    select_run
        on_recv rx (fn [opt] (opt.unwrap_or "closed"))
        on_after 500 (fn [] "timeout")

def idle ((Chan Str) 0)
def r_after
    select_run
        on_recv idle (fn [_] "recv")
        on_after 15 (fn [] "timer-fired")

def closed_tx ((Chan Int) 0)
closed_tx.close
def r_send_closed
    select_run
        on_send closed_tx 1
            fn [res]
                match res
                    (Ok _)
                        "sent"
                    (Error ChannelClosed)
                        "send-closed"
        on_after 500 (fn [] "timeout")

def open_tx ((Chan Int) 1)
def r_send_ok
    select_run
        on_send open_tx 77
            fn [res]
                match res
                    (Ok _)
                        "sent-ok"
                    (Error ChannelClosed)
                        "send-closed"
        on_after 500 (fn [] "timeout")

[r_drained r_closed r_after r_send_closed r_send_ok (open_tx.recv)]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "[ queued closed timer-fired send-closed sent-ok (Some 77) ]", val.String())
	})

	t.Run("select_run aborts promptly when scope cancels", func(t *testing.T) {
		env := setupConcTestEnv(t)
		code := `
def never ((Chan Int) 0)
def cleanups ((Chan Str) 1)
def res
    with_scope_timeout 25
        fn [s]
            def _
                s.spawn
                    fn []
                        with_finally (fn [] (do (def _ (cleanups.send "select-cancelled")) Nil))
                            fn []
                                def _
                                    select_run
                                        on_recv never (fn [_] 1)
                                        on_after 5000 (fn [] 2)
                                Ok Nil
            Ok Nil
cleanups.close
[res (cleanups.recv)]
`
		start := time.Now()
		val, err := evalTestCode(t, env, nil, code)
		elapsed := time.Since(start)
		require.NoError(t, err)
		assert.Equal(t, "[ (Error TimedOut) (Some select-cancelled) ]", val.String())
		assert.Less(t, elapsed, 2*time.Second)
	})

	t.Run("with_scope_timeout cancels slow core/cmd subprocess promptly", func(t *testing.T) {
		helperBin := os.Args[0]
		env := setupConcTestEnv(t)
		code := fmt.Sprintf(`
import core/cmd [command]
def base (command %q ["-test.run=TestHelperProcess" "--" "sleep" "5000" "out" "err"])
def slow (base.push_env "GO_WANT_HELPER_PROCESS" "1")

with_scope_timeout 40
    fn [s]
        def t (s.spawn (fn [] (slow.run)))
        Ok (t.await)
`, helperBin)
		start := time.Now()
		val, err := evalTestCode(t, env, nil, code)
		elapsed := time.Since(start)
		require.NoError(t, err)
		assert.Equal(t, "(Error TimedOut)", val.String())
		assert.Less(t, elapsed, 2*time.Second)
	})
}
