# Concurrency (`core/conc`)

`core/conc` provides **colorless structured concurrency** and **safe typed channels** — every concurrent task belongs to a lexical `scope`, and values are immutable so shared-memory data races are impossible.

## Structured Concurrency (`scope`, `spawn`, `.await`)

A `scope` **never returns** until every spawned child finishes or cleans up.

- **`spawn expr`** expects a `(Result a e)` expression and returns `(Task a)`. Calling `(t.await)` yields `a`. If any child (or the body) returns `Error e`, the scope immediately cancels all siblings, waits for their cleanup, and returns `Error e`.
- **Single error type per `(Scope e)`:** wrap heterogeneous errors with `.map_err` into a domain `enum`.
- **`try_spawn expr`** returns `(Task (Result a e))` — a failure does **not** cancel sibling tasks.
- **`spawn_ok expr`** runs an infallible expression and returns `(Task a)`.
- **`scope [s]`** binds the explicit `(Scope e)` handle so you can pass it to helpers or stop background tasks via `s.cancel` without returning an `Error`.

```clojure
import core/conc [scope spawn try_spawn spawn_ok]

derive [Eq]
    enum LoadError
        UserFailed Str
        OrdersFailed Int

anno fetch_user [Int] (Result Str Str)
defn fetch_user [id]
    Ok (format "user-{}" id)

anno fetch_orders [Int] (Result Int Int)
defn fetch_orders [id]
    Ok (id.* 3)

anno load_dashboard [Int] (Result [Str Int] LoadError)
defn load_dashboard [id]
    scope
        let u (spawn ((fetch_user id).map_err UserFailed))
        let o (spawn ((fetch_orders id).map_err OrdersFailed))
        Ok [(u.await) (o.await)]

load_dashboard 7 ; => (Ok [ "user-7" 21 ])
```

Explicit `Scope` cancellation:

```clojure
import core/conc [scope spawn_ok]

let res
    scope [s]
        let ans (spawn_ok (+ 20 22))
        let v (ans.await)
        s.cancel
        Ok v

res ; => (Ok 42)
```

> **Note:** Calling `spawn` outside any `scope` is rejected at compile time.

## Timeouts (`scope {:timeout_ms ...}`)

Pass `{:timeout_ms ms}` (alone or with `[s]`) to enforce a deadline. Timed scopes return `(Result a (TimeoutError e))`, where `enum TimeoutError [e]` has `TimedOut` and `Failed e`.

```clojure
import core/conc [scope spawn TimedOut Failed]

anno fetch [] (Result Str Str)
defn fetch []
    Ok "done"

let res
    scope {:timeout_ms 500}
        let t (spawn (fetch))
        Ok (t.await)

match res
    (Ok val)
        val ; => "done"
    (Error TimedOut)
        "timed out"
    (Error (Failed err))
        err
```

Cancellation is delivered cooperatively at blocking points (`Task.await`, `Chan.send`, `Chan.recv`, `select`, `sleep`, and `core/cmd` subprocesses) **and** in pure CPU/TCO loops.

## Shielded Cleanup (`ensure`) & Panic Isolation

`ensure cleanup body...` guarantees `cleanup` runs on normal exit, `Error`, cancellation, and runtime panics. Inside `cleanup`, cancellation is temporarily shielded so closing channels or flushing completes reliably.

If a spawned child task panics unexpectedly (e.g., an unhandled runtime failure), the scope catches the panic at the task boundary, runs `ensure` cleanups, cancels and drains siblings, and surfaces an `EvalError` rather than crashing the host process (`core/os` `exit` drains siblings and preserves its exit code).

```clojure
import core/conc [scope spawn_ok ensure Chan]

let ch ((Chan Str) 1)
let _
    scope
        let t
            spawn_ok
                ensure (ch.close)
                    ch.send "item"
        let _ (t.await)
        Ok Nil

[ (ch.recv) (ch.recv) ] ; => [ (Some "item") None ]
```

## Safe Typed Channels (`(Chan a)`) & `select`

Create channels with `((Chan T) cap)` or `(chan cap)` when an expected `(Chan T)` type is in scope (`0` = unbuffered rendezvous, `> 0` = bounded buffer):

- `ch.send val` returns `(Result Nil SendError)` — **never panics** on a closed channel (returns `Error ChannelClosed`).
- `ch.recv` returns `(Option a)` — drains buffered values before returning `None`.
- `ch.close` is idempotent.
- `select` multiplexes `recv`, `send`, and `after` timers (binding on `recv`/`send` is optional).

```clojure
import core/conc [Chan ChannelClosed select]

let inbox ((Chan Str) 1)
let _ (inbox.send "ping")

select
    (recv inbox msg)
        match msg
            (Some x)
                x ; => "ping"
            None
                "closed"
    (after 200)
        "idle"
```

## Lock-Free Shared State (`(Atom a)`)

Use `(Atom a)` for read-heavy shared concurrent state (counters, caches, config snapshots) holding an immutable snapshot:

- `atom init` creates an `(Atom a)` (invariant in `a`; struct fields of `(Atom a)` have no default zero value).
- `a.deref` is a lock-free O(1) read of the current immutable snapshot.
- `a.reset val` atomically replaces the snapshot with `val`.
- `a.swap f` runs `f` outside any lock and applies a compare-and-swap (CAS) loop, retrying if another task updated the atom concurrently (keep `f` pure).

```clojure
import core/conc [atom scope spawn_ok]

let counter (atom 0)
let res
    scope
        let t1 (spawn_ok (counter.swap (fn [n] (+ n 10))))
        let t2 (spawn_ok (counter.swap (fn [n] (+ n 32))))
        let _ (t1.await)
        let _ (t2.await)
        Ok (counter.deref)

res ; => (Ok 42)
```

## Typed Actors (TCO + Channels)

Tail-call optimization and immutable values let long-running typed actors run in O(1) stack with zero data races:

```clojure
import core/conc [Chan scope spawn_ok]

enum CounterMsg
    Inc Int
    Get (Chan Int)

anno counter_actor [(Chan CounterMsg) Int] Nil
defn counter_actor [inbox state]
    match (inbox.recv)
        None
            Nil
        (Some (Inc delta))
            counter_actor inbox (+ state delta)
        (Some (Get reply))
            let _ (reply.send state)
            counter_actor inbox state

let res
    scope
        let inbox ((Chan CounterMsg) 4)
        let _ (spawn_ok (counter_actor inbox 0))
        let _ (inbox.send (Inc 10))
        let _ (inbox.send (Inc 5))
        let reply ((Chan Int) 1)
        let _ (inbox.send (Get reply))
        let total ((reply.recv).unwrap_or 0)
        inbox.close
        Ok total

res ; => (Ok 15)
```

## High-Level Combinators

| Combinator | Signature | Behavior |
|---|---|---|
| `settle` | `[(Vec (Fn [] (Result a e)))] (Vec (Result a e))` | Run all concurrently; collect every `Ok` and `Error` in input order |
| `all_or_errors` | `[(Vec (Fn [] (Result a e)))] (Result (Vec a) (Vec e))` | Succeed only if all succeed; else collect every `Error` |
| `first_ok` | `[(Vec (Fn [] (Result a e)))] (Result a (Vec e))` | First `Ok` wins and cancels siblings; returns all errors if all fail |
| `race` | `[(Vec (Fn [] (Result a e)))] (Option (Result a e))` | First completed result (`Ok` or `Error`) wins (`None` on empty input) |
| `timeout` | `[Int (Fn [] (Result a e))] (Result a (TimeoutError e))` | Run a thunk under a millisecond deadline |
| `retry` | `[Int Int (Fn [] (Result a e))] (Result a e)` | Retry up to `max_attempts` with `delay_ms` cancellation-aware `sleep` |
| `pmap` | `[Int (Vec a) (Fn [a] (Result b e))] (Result (Vec b) e)` | Bounded `workers`-parallel map preserving order, fail-fast on first `Error` |

```clojure
import core/conc [pmap]

pmap 4 [1 2 3 4] (fn [n] (Ok (n.* 10))) ; => (Ok [ 10 20 30 40 ])
```

## Primitives Reference

| Export | Signature / Definition |
|---|---|
| `Scope` | `(Scope e)` — `.spawn [(Scope e) (Fn [] (Result a e))] (Task a)`, `.cancel [(Scope e)] Nil` |
| `Task` | `(Task a)` — `.await [(Task a)] a` |
| `Chan` | `(Chan a)` — `.send [(Chan a) a] (Result Nil SendError)`, `.recv [(Chan a)] (Option a)`, `.close [(Chan a)] Nil` |
| `Atom` | `(Atom a)` — `.deref [(Atom a)] a`, `.reset [(Atom a) a] Nil`, `.swap [(Atom a) (Fn [a] a)] a` |
| `SelectCase` | `(SelectCase r)` — built by `on_recv`, `on_send`, `on_after`, run by `select_run` |
| `SendError` / `TimeoutError` | `enum SendError` (`ChannelClosed`); `enum TimeoutError [e]` (`TimedOut`, `Failed e`) |
| `chan` / `atom` / `sleep` / `with_finally` | `chan : [Int] (Chan a)`, `atom : [a] (Atom a)`, `sleep : [Int] Nil`, `with_finally : [(Fn [] Nil) (Fn [] a)] a` |
| `with_scope` / `with_scope_timeout` | Underlying functions backing the `scope` macro |
