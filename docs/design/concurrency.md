# `sero` Concurrency Design

**Status:** Implemented (Phases 1–5 complete in `ast/`, `typechecker/`, `evaluator/`, and `core/conc/`). See [11. Concurrency](../lang/11-concurrency.md) for the user-facing language reference.

This document records the concurrency model chosen for `sero`, its rationale, alternatives considered, and the implementation prerequisites in the Go interpreter and typechecker.

---

## Goals & Target Workloads

`sero`'s concurrency model is designed to cover all three common workloads cleanly under one mental model:

1. **I/O-bound scripting & tooling:** running external commands (`$` / `core/cmd`), filesystem work, and HTTP calls in parallel with fail-fast errors, timeouts, and cancellation.
2. **Long-running services:** concurrent web/network servers, per-request orchestration DAGs, streaming pipelines with back-pressure, and graceful shutdown.
3. **CPU-bound data parallelism:** bounded parallel map/reduce (`pmap`) across all cores, taking advantage of `sero`'s immutable-by-default values (automatically race-free).

---

## Core Design Decisions

### 1. Colorless / direct style (no `async`/`await` split)
- Every function can block; concurrency comes from spawning tasks on Go goroutines (like Go, Java Loom, OCaml 5).
- Avoids function coloring in the type system, macros, and existing builtins (`$`, `core/fs`, future HTTP), since blocking a goroutine on the Go host costs ~2 KB of stack.

### 2. Structured concurrency core + safe typed channels (no raw `go`)
- **Lifetimes:** `scope` / `spawn` / `.await` own task lifetimes, cancellation, timeouts, and error propagation.
- **Communication:** Typed bounded/unbuffered channels `(Chan a)` plus `select` handle streaming pipelines, back-pressure, and multiplexing.
- **No raw `go`:** Unowned fire-and-forget goroutines are omitted so functions remain leak-free black boxes. When controlled background work is needed (e.g. a server accepting requests or spawning a server-lifetime background job), pass a longer-lived `(Scope e)` handle explicitly or send jobs over a bounded `(Chan Job)`.
- **Higher-level paradigms stay self-hosted in `sero`:**
  - **Actors** (`defactor` = spawned task looping over a `(Chan Msg)`, like Gleam's `Subject`) and **supervisors** can be written as pure `sero` libraries on top of `scope` + `Chan` (once TCO lands).
  - **Reactive streams** (`map`, `filter`, `debounce`, `switch_map`) can live as an optional `sero` `Stream` library over `scope` + `Chan` + `select` (like Kotlin `Flow`), rather than coloring the whole language with `Mono`/`Flux`.

### 3. Zero new special forms
All concurrency constructs plug into `sero`'s existing built-in parameterized types, inherent methods, generic builtins, and Phase 1 macros — adding **zero entries** to `ast.SpecialForms`:

- **Go-backed primitives (`ast/` + `evaluator/`, exposed via `core/conc`):**
  - Built-in parameterized types: `(Scope e)`, `(Task a)`, `(Chan a)`, `(SelectCase r)`
  - Built-in concrete error enums: `SendError` (`ChannelClosed`), `TimeoutError [e]` (`TimedOut`, `Failed e`)
  - Scope & tasks:
    - `with_scope : (Fn [(Fn [(Scope e)] (Result a e))] (Result a e))`
    - `with_scope_timeout : (Fn [Int (Fn [(Scope e)] (Result a e))] (Result a (TimeoutError e)))`
    - `Scope.spawn : (Fn [(Scope e) (Fn [] (Result a e))] (Task a))`
    - `Scope.cancel : (Fn [(Scope e)] Nil)`
    - `Task.await : (Fn [(Task a)] a)`
  - Channels & timing:
    - `((Chan T) cap)` explicit constructor anywhere, plus `chan : (Fn [Int] (Chan a))` bidirectional inference (`0` = unbuffered, `> 0` = bounded buffer)
    - `Chan.send : (Fn [(Chan a) a] (Result Nil SendError))` *(returns `Error ChannelClosed` — never panics on closed channel)*
    - `Chan.recv : (Fn [(Chan a)] (Option a))` (`None` = channel closed and drained)
    - `Chan.close : (Fn [(Chan a)] Nil)` *(idempotent no-op if already closed)*
    - `on_recv`, `on_send`, `on_after`, `select_run`
    - `sleep : (Fn [Int] Nil)` *(cancellation-aware)*
  - Cleanup:
    - `with_finally : (Fn [(Fn [] Nil) (Fn [] a)] a)` *(runs cleanup thunk on normal exit, `Error`, or cancellation, with cancellation shielded inside the cleanup thunk)*
- **Self-hosted `sero` macros & combinators (`core/conc/*.sr`):**
  - Macros: `scope`, `spawn`, `try_spawn`, `spawn_ok`, `ensure`, `select`
  - Combinators: `first_ok`, `race`, `settle`, `all_or_errors`, `timeout`, `retry`, `pmap`

### 4. First-class `(Scope e)` handle + inline `spawn` sugar
- `scope [s]` binds an explicit handle `s : (Scope e)` that can be passed to helper functions (e.g. `start_workers : [(Scope AppError) Int (Chan Job) (Chan Out)] Nil`) and supports `s.spawn` / `s.cancel`.
- Bare `scope` / `spawn` works as thin macro sugar over a lexically bound `__scope`:
  ```lisp
  defmacro scope [..body]
      match body
          (list (Vec [s]) ..exprs)
              `(with_scope (fn [~s] (let __scope ~s) ~..exprs))
          _
              `(with_scope (fn [__scope] ~..body))

  defmacro spawn [..body]
      `(__scope.spawn (fn [] ~..body))
  ```
- Using bare `spawn` outside any `scope` fails statically in Phase 2 (`__scope` undefined).
- Calling `s.spawn` on an already-closed `Scope` handle is guarded at runtime (never leaks an orphan goroutine).

### 5. Elm-style no-panics & Haskell-style fail-fast `scope`
- **Errors are values (`Result` only):** Close the remaining open-type `match` exhaustiveness hole in `typechecker/match.go` (require a catch-all `_` or binding when matching open types like `Int`, `Str`, `Expr`) so user code cannot raise runtime panics as task failures. True runtime crashes (stack overflow, interpreter bugs) remain fatal process aborts.
- **Single error type `e` per `(Scope e)`:** Every `spawn` in a scope shares one error type `e`. When children produce different error types (or when two children share `HttpError` and the caller needs to know which failed), wrap them explicitly at the `spawn` site using `Result.map_err` into a domain `enum`.
- **Fail-fast by default (`.await : a`):**
  - Default `spawn expr` expects `expr : (Result a e)`. If any child (or the scope body) returns `Error e`, the scope immediately cancels all siblings, waits for them to clean up, and returns `Error e`.
  - `t.await` returns plain `a` directly (if the scope fails while awaiting, the body unwinds at the blocking point to the enclosing `scope`, whose type is `(Result a e)`).
  - **Per-task opt-out:** `try_spawn expr` (expands to `spawn (Ok expr)`) produces `(Task (Result a e))` so a non-fatal child never cancels siblings and can be `match`ed conditionally at `.await`. `spawn_ok expr` handles pure/infallible CPU tasks in the same way.

### 6. Wait-on-exit & automatic cancellation
- **Normal body exit (`Ok val`):** `scope` **waits for all spawned children to finish** before returning `Ok val` (matching Go `errgroup.Wait()`, Trio, Kotlin, Swift, Python `TaskGroup`). If any child fails while waiting, `scope` returns its `Error e`. Looping helpers (progress spinners, heartbeats, `first_ok` losers) are stopped explicitly via `s.cancel` without turning `Ok val` into an `Error`.
- **Cancellation delivery:**
  1. **Blocking points:** `await`, `Chan.send`, `Chan.recv`, `select`, `sleep`, and I/O (`evaluator/cmd.go` already uses `exec.CommandContext`, so passing the task context cancels `$` subprocesses immediately).
  2. **Pure CPU code:** `Apply` (and future TCO / loop back-edges) checks a cheap per-task `atomic.Bool` cancelled flag so pure CPU tasks (`pmap`, parsing, search) also stop promptly on timeout or sibling failure. Because `sero` values are immutable, aborting pure evaluation mid-way cannot leave corrupted shared state.
- **Shielded cleanup (`ensure`):** `ensure cleanup body...` (expanding to `with_finally`) guarantees cleanup such as `rows.close` or future file/socket/transaction handles runs on normal exit, `Error`, and cancellation, with cancellation masked during the cleanup thunk.

### 7. Safe & idempotent `(Chan a)`
- `ch.recv : (Option a)` blocks until a value arrives (`Some v`) or the channel closes (`None`); if cancelled while blocked, the task aborts via normal cancellation rather than conflating cancellation with `None`.
- `ch.send x` blocks on back-pressure when full, returns `false` / `Error ChannelClosed` if the channel is already closed (never panics like Go), and aborts on cancellation.
- `ch.close` is idempotent (safe to call multiple times, pairing cleanly with `ensure (ch.close)`).

---

## Surface Examples

### All-or-nothing fan-out (default) with tagged errors
```lisp
enum DashboardError
    UserFailed HttpError
    OrdersFailed HttpError

anno load_dashboard [UserId] (Result Dashboard DashboardError)
defn load_dashboard [id]
    scope {:timeout_ms 2000}
        let user   (spawn ((fetch_user id).map_err UserFailed))
        let orders (spawn ((fetch_orders id).map_err OrdersFailed))
        Ok (Dashboard {:user user.await :orders orders.await})
```

### Parallel side-effecting tasks (waits for all 3, fails fast if any errors)
```lisp
scope
    spawn ($ go vet "./...")
    spawn ($ go test "./...")
    spawn ($ go run main.go test)
    Ok Nil
```

### Multi-stage pipeline with back-pressure & `ensure`
```lisp
let rows (chan 100)
let out  (chan 100)

scope
    spawn
        ensure (rows.close)
            read_csv file rows
    spawn
        ensure (out.close)
            scope
                each (range 4) (fn [_] (spawn (transform rows out)))
                Ok Nil
    spawn (write_db out)
    Ok Nil
```

### Combinator summary (all written in `sero` on top of `scope` + `Chan`)
| Combinator | Behavior | Return type |
|---|---|---|
| `scope` + `spawn` *(default)* | All must succeed; fail-fast cancels siblings | `(Result T E)` |
| `all_or_errors` | Waits for all; collects every error if any failed | `(Result (Vec a) (Vec e))` |
| `settle` | Never fails; collects every `Ok` and `Error` | `(Vec (Result a e))` |
| `first_ok` | First `Ok` wins & cancels losers; errors only if all fail | `(Result a (Vec e))` |
| `race` | First to finish (`Ok` or `Error`) wins & cancels losers | `(Option (Result a e))` |
| `timeout` | Timed scope wrapper around a thunk | `(Result a (TimeoutError e))` |
| `retry` | Backoff retry loop over `sleep` | `(Result a e)` |
| `pmap` | Bounded N-worker fail-fast parallel map | `(Result (Vec b) e)` |

---

## Codebase Prerequisites & Staged Implementation

Before spawning concurrent goroutines inside `evaluator/`, the following groundwork is required:

1. **Runtime goroutine safety:**
   - Synchronize shared [`ast.Environment`](../../ast/env.go) frames (e.g. `sync.RWMutex` or frozen parent snapshots; each spawned task gets its own child frame).
   - Guard `moduleRegistery` in `evaluator/module.go` with a mutex (`processCtx` in `evaluator/os.go` already uses `sync.RWMutex`).
   - Thread a per-task `*TaskCtx` (Go `context.Context` + `cancelled atomic.Bool` + shield counter) through `evalRuntime`, `Apply`, and `evaluator/cmd.go`.
2. **Typechecker & prelude prep:**
   - Require a catch-all arm for open-type `match` in `typechecker/match.go` (closing the runtime `No match found` panic).
   - Add `Result.map_err` (built-in or `core/result`).
   - Support inferring `e` on unannotated inline `with_scope (fn [s] ...)` calls in `typechecker/`.
3. **Companion features (already tracked in [decisions.md](decisions.md)):**
   - **TCO on `defn`** (and collection combinators `map`/`filter`/`reduce`/`each`): required so long-running channel/actor loops run in O(1) stack. Clojure-style `loop`/`recur` is intentionally **deferred** to keep core syntax minimal ("do we need it right now?").
   - **`Atom`:** explicit atomic container for the rare cases that genuinely need shared mutable state (counters, caches).
