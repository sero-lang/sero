# 11. Concurrency (`core/conc`)

`sero` provides **colorless structured concurrency** and **safe typed channels** in [`core/conc`](../../core/conc/conc.sr) with **zero new special forms** — everything is built from built-in parameterized types (`Scope`, `Task`, `Chan`, `SelectCase`), concrete error enums (`SendError`, `TimeoutError`), Go-backed primitives, and Phase 1 macros.

```lisp
import core/conc [
    Scope Task Chan SelectCase
    SendError ChannelClosed
    TimeoutError TimedOut Failed
    scope spawn try_spawn spawn_ok ensure select
    chan sleep
    settle all_or_errors first_ok race timeout retry pmap
]
```

## Structured Concurrency (`scope`, `spawn`, `.await`)

Every concurrent task is owned by a lexical `scope`. A scope **never returns** until every spawned child has finished or cleaned up:

- **Default fail-fast (`spawn`):** expects a `(Result a e)` expression and returns `(Task a)`. On `t.await` (or `(t.await)` inline), you get plain `a`. If any child (or the scope body) returns `Error e`, the scope immediately cancels all siblings, waits for their cleanup, and returns `Error e`.
- **Single error type per `(Scope e)`:** wrap heterogeneous errors at the `spawn` site with `Result.map_err` into a domain `enum` so callers know exactly which task failed:

```lisp
import core [derive]
import core/conc [scope spawn]

derive [Eq]
    enum DashboardError
        UserFailed Str
        OrdersFailed Int

anno load_dashboard [Int] (Result [Str Int] DashboardError)
defn load_dashboard [id]
    scope
        let u (spawn ((fetch_user id).map_err UserFailed))
        let o (spawn ((fetch_orders id).map_err OrdersFailed))
        Ok [(u.await) (o.await)]
```

- **Wait-on-exit:** returning `Ok val` from the scope body waits for all spawned children to finish before returning `Ok val` (and surfaces any child's `Error e`).
- **Per-task opt-out:**
  - `try_spawn expr` produces `(Task (Result a e))` so a non-fatal failure does **not** cancel sibling tasks and can be handled with `match` / `.unwrap_or` at `(t.await)`.
  - `spawn_ok expr` runs a pure/infallible expression and produces `(Task a)`.
- **Explicit `Scope` handle & cooperative cancellation:** bind `s : (Scope e)` with `scope [s]` to pass the handle to helper functions (`s.spawn (fn [] ...)`) or stop background helpers via `s.cancel` without turning `Ok val` into an `Error`:

```lisp
scope [s]
    let _ (start_helper s log)
    let ans (spawn_ok (+ 20 22))
    s.cancel
    Ok (ans.await)
```

Using bare `spawn` outside any `scope` is rejected statically at compile time.

## Timeouts (`scope {:timeout_ms ...}`)

Pass `{:timeout_ms ms}` (alone or alongside `[s]` in either order) to wrap the scope in a deadline. Timed scopes return `(Result a (TimeoutError e))`, where `enum TimeoutError [e]` has variants `TimedOut` and `Failed e`:

```lisp
let res
    scope {:timeout_ms 2000}
        let u (spawn ((fetch_user id).map_err UserFailed))
        let o (spawn ((fetch_orders id).map_err OrdersFailed))
        Ok [(u.await) (o.await)]

match res
    (Ok dash)
        use_dashboard dash
    (Error TimedOut)
        "timed out"
    (Error (Failed err))
        handle_error err
```

Cancellation is delivered cooperatively at:
1. **Blocking points:** `Task.await`, `Chan.send`, `Chan.recv`, `select`, `sleep`, and external subprocesses (`core/cmd` `$` / `$!` / `.run` / `.exec` cancel their `exec.CommandContext` immediately).
2. **Pure CPU code:** function calls and TCO loops check a cheap per-task atomic cancelled flag, so infinite recursion or heavy CPU work stops promptly.

## Shielded Cleanup (`ensure`)

`ensure cleanup body...` guarantees `cleanup` runs on normal exit, `Error`, and task cancellation. Inside `cleanup`, cancellation is temporarily shielded so cleanup work (closing channels, sending notifications) completes reliably:

```lisp
spawn
    ensure (out.close)
        produce_items out
```

## Safe Typed Channels (`(Chan a)`) & `select`

Construct channels explicitly anywhere with `((Chan T) cap)`, or omit the type with `(chan cap)` when an expected `(Chan T)` type is in scope (`0` = unbuffered rendezvous, `> 0` = bounded buffer with back-pressure):

```lisp
let ch ((Chan Str) 8)
let _ (ch.send "hello")   ; (Result Nil SendError) — Error ChannelClosed if closed
let msg (ch.recv)         ; (Option Str) — Some v, or None once closed & drained
ch.close                  ; Nil — idempotent, safe to call multiple times
```

- `ch.send` **never panics** on a closed channel — it returns `(Error ChannelClosed)`.
- `ch.recv` drains all buffered items before returning `None`. Cancellation while blocked aborts the task rather than returning `None`.
- `select` multiplexes `recv`, `send`, and `after` timers (and returns promptly on task cancellation):

```lisp
select
    (recv inbox msg)
        match msg
            (Some x)
                handle x
            None
                "closed"
    (send out val res)
        match res
            (Ok _)
                "sent"
            (Error ChannelClosed)
                "closed"
    (after 500)
        "idle"
```

The result binding on `recv`/`send` may be omitted (`(recv ch)` / `(send ch val)`) when ignored.

## Self-Hosted Pipelines, Actors & Combinators

Because `defn` supports proper tail-call optimization (TCO) and `sero` values are immutable, long-running pipelines and Gleam-style typed actors run in O(1) stack with zero shared-memory data races:

```lisp
enum CounterMsg
    Inc Int
    Get (Chan Int)

anno counter_actor [(Chan CounterMsg) Int] (Result Nil Str)
defn counter_actor [inbox state]
    match (inbox.recv)
        None
            Ok Nil
        (Some (Inc delta))
            counter_actor inbox (+ state delta)
        (Some (Get reply))
            let _ (reply.send state)
            counter_actor inbox state
```

`core/conc` also ships self-hosted combinators written in pure `sero` ([`core/conc/ops.sr`](../../core/conc/ops.sr)):

| Combinator | Signature | Behavior |
|---|---|---|
| `settle` | `(Fn [(Vec (Fn [] (Result a e)))] (Vec (Result a e)))` | Runs all thunks concurrently; collects every `Ok` and `Error` in input order |
| `all_or_errors` | `(Fn [(Vec (Fn [] (Result a e)))] (Result (Vec a) (Vec e)))` | Succeeds only if all succeed; otherwise collects every `Error` |
| `first_ok` | `(Fn [(Vec (Fn [] (Result a e)))] (Result a (Vec e)))` | Returns the first `Ok` and cancels remaining tasks; errors with all errors only if all fail |
| `race` | `(Fn [(Vec (Fn [] (Result a e)))] (Option (Result a e)))` | Returns the first completed result (`Ok` or `Error`) and cancels losers (`None` for empty input) |
| `timeout` | `(Fn [Int (Fn [] (Result a e))] (Result a (TimeoutError e)))` | Runs a thunk under a deadline in milliseconds |
| `retry` | `(Fn [Int Int (Fn [] (Result a e))] (Result a e))` | Retries up to `max_attempts` with `delay_ms` cancellation-aware `sleep` between attempts |
| `pmap` | `(Fn [Int (Vec a) (Fn [a] (Result b e))] (Result (Vec b) e))` | Bounded `workers`-parallel map preserving input order and failing fast on the first `Error` |
