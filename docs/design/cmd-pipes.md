# `core/cmd` OS Pipelines, `Bytes`, & Error Flow

**Status:** Implemented (Stages 1 & 2 complete).

This document specifies how external command execution (`core/cmd`), OS-level piping, binary stdio (`Bytes`), exit-code errors (`ExecError`), and general `sero` data/error flow (`->`, `Result`/`Option` combinators, and `try`) fit together without hacks or redundant abstractions.

---

## Motivation & Current Gaps

Today's `core/cmd` ([core/cmd/cmd.sr](../../core/cmd/cmd.sr), [core/cmd/macros.sr](../../core/cmd/macros.sr), [evaluator/cmd.go](../../evaluator/cmd.go)) and `Result` flow have five concrete friction points:

1. **String-only stdio (`Str`, not `Bytes`):** `Command :stdin`, `Output :stdout`/`:stderr`, and `ExecError` all use UTF-8 `Str`. Unix processes exchange raw bytes on `fd 0/1/2` (`cat img.png | gzip`, non-UTF-8 files/filenames), which cannot safely live in rune-indexed `Str`.
2. **No OS-level piping:** Commands execute strictly sequentially and buffer everything in RAM on `.run`. There is no way to wire two processes concurrently via kernel `os.Pipe` (O(1) RAM, kernel back-pressure, early termination like `cat 10GB.log | head -n 5`).
3. **Non-zero exits return `Ok`:** `evaluator/cmd.go` converts Go's `*exec.ExitError` back into `ok = true` (contradicting `ExecError`'s doc comment), so failing commands flow silently down the `Ok` branch unless every call site manually checks `out.ok?` / `= code 0`.
4. **Untyped `:kind Keyword` on `ExecError`:** Callers cannot exhaustively distinguish application non-zero exit codes from OS failures (`NotFound`, `PermissionDenied`, `Timeout`, `Invalid`, `OsError`), and OS failures carry dummy `:code -1` / empty output fields.
5. **No `Result` combinators or `try` macro yet:** `Result` only provides `.ok?`, `.error?`, `.unwrap_or`, and `.map_err`, forcing nested `match` pyramids when sequencing commands and fallible `sero` calls (see [tasks.x](../../tasks.x)).

---

## Design Decisions

### 1. Immutable `Bytes` Foundation (No Sized/Unsigned Int Proliferation)

Aligned with Stage 1 of [web-core.md](web-core.md):

- Add a built-in immutable `Bytes` core primitive backed directly by Go's `[]byte` (compact 1 byte/element storage, O(1) zero-copy slicing, race-free across `core/conc` tasks).
- **Keep `sero`'s single `Int` type** (no `u8`/`i8`/`u32`/`u64` proliferation): single-byte access uses `Int` validated to `0..255` (following Elm, Gleam, Elixir, and Python).
- Core interop & helpers:
  - `bytes : (Fn [(Vec Int)] (Result Bytes Str))` (constructs `Bytes` from ints; rejects values outside `0..255`)
  - `Bytes.count : (Fn [Bytes] Int)`
  - `Bytes.nth : (Fn [Bytes Int] (Option Int))` (O(1), `0..255`)
  - `Bytes.slice : (Fn [Bytes Int Int] (Option Bytes))` (O(1), half-open `[start, end)`)
  - `Bytes.concat : (Fn [Bytes Bytes] Bytes)`
  - `Bytes.index_of : (Fn [Bytes Bytes] (Option Int))`
  - `Bytes.to_utf8 : (Fn [Bytes] (Result Str Utf8Error))` (strict UTF-8 validation)
  - `Bytes.to_utf8_lossy : (Fn [Bytes] Str)` (replaces invalid UTF-8 sequences with U+FFFD for ergonomic scripting)
  - `Str.to_bytes : (Fn [Str] Bytes)`
  - Built-in protocol impls: `Eq`, `ToStr`, `Empty` (plus `Hash`/`Ord` when introduced in [web-core.md](web-core.md)).

### 2. Single `Command` Abstraction with Lazy OS Piping

Keep **one** core type (`Command`) — no separate `Pipeline` type and no extra `cmd` macro:

```lisp
derive [Eq ToStr]
    enum Stdin [c]
        Default
        Inherit
        Null
        FromBytes Bytes
        FromPipe c

derive [Eq ToStr]
    struct Command {
        :program Str
        :args (Vec Str)
        :dir (Option Str)
        :env (Vec [Str Str])
        :clear_env Bool
        :stdin (Stdin Command)
        :timeout_ms (Option Int)
        :allow_nonzero Bool
    }

derive [Eq ToStr]
    struct Output {
        :code Int
        :stdout Bytes
        :stderr Bytes
    }
```

- **Impossible states made unrepresentable:** Using `enum Stdin` ensures a `Command` can never carry both raw stdin bytes and an upstream pipe at the same time.
- **Constructor & builders:**
  - `command : (Fn [Str (Vec Str)] Command)` — constructs a `Command` with defaults (`:dir None`, `:stdin Default`, `:timeout_ms None`, `:allow_nonzero false`).
  - `Command.pipe : (Fn [Command Command] Command)` — returns a new `Command` chaining `upstream | downstream` by attaching `upstream` as `FromPipe upstream` on the head (leftmost) stage of `downstream`.
  - `Command.stdin_bytes : (Fn [Command Bytes] Command)` and `Command.stdin_str : (Fn [Command Str] Command)` — convenience setters over `:stdin (FromBytes ...)`.
  - Existing builders remain unchanged: `:dir`, `:clear_env`, `:timeout_ms`, `:allow_nonzero`, `.push_arg`, `.push_args`, `.push_env`.
- **`Default` `Stdin` semantics:**
  - `Default` inherits `os.Stdin` when executed via `.exec` (`$`) and uses empty/null stdin when executed via `.run` (`$!`), preserving interactive streaming without causing `.run` to hang waiting on terminal stdin unless `:stdin Inherit` is explicitly requested.

Example programmatic pipeline using `command` + `->` + `.pipe`:

```lisp
let logs
    -> (command "git" ["log" "--oneline"])
        :dir (Some "my-repo")
        .push_env "GIT_PAGER" "cat"

-> logs
    .pipe (command "grep" ["fix"])
    .pipe (command "head" ["-n" "5"])
    :timeout_ms (Some 5000)
    .run
```

### 3. Eager `$` & `$!` Macros with Inline `|` OS Piping

Keep eager **`$`** (live `.exec`) and **`$!`** (captured `.run`) for zero-boilerplate scripting, and teach both to split on bare unquoted `|` into real OS pipelines:

```lisp
;; Live streaming (concurrent OS pipes -> Result Nil ExecError)
$ go test "./..."
$ cat app.log | grep ~pattern | wc -l

;; Silent capture (concurrent OS pipes -> Result Output ExecError)
$! gofmt -l "."
$! cat app.log | grep "foo|bar" | wc -l
```

- **Lexical boundary:** Only bare unquoted symbol `|` splits pipeline stages; quoted strings (`"foo|bar"`, `"%s|%s"`) remain literal argv tokens.
- **Zero duplicate runtime logic:** `$` and `$!` expand purely in Phase 1 to `command` + `.pipe` + `.exec` / `.run`.
- **Clear division of roles:**
  - `$` / `$!` → concise shell-style execution and inline `|` pipelines.
  - `command` + `->` + `.pipe` → per-stage `:dir`, `:env`, `:stdin`, `:timeout_ms`, `:allow_nonzero`, and reusable `Command` values.

### 4. Concurrent OS-Pipe Runtime Execution (`evaluator/cmd.go`)

When `.run` or `.exec` executes a `Command`:

1. **Flatten stages:** Walk `FromPipe` links into `[stage_0, stage_1, ..., stage_{n-1}]` (validating all stages before starting any process, and rejecting conflicting non-default `:stdin` on downstream stages with `Invalid`).
2. **Create kernel pipes:** Allocate $n - 1$ OS pipes (`os.Pipe()`), connecting `stage[i].Stdout = pipe_w[i]` and `stage[i+1].Stdin = pipe_r[i]`.
3. **Start concurrently & close parent pipe FDs:** Call `cmd.Start()` on every stage, immediately closing the parent process's copies of `pipe_w[i]` and `pipe_r[i]` after wiring so EOF and `SIGPIPE` propagate reliably between child processes.
4. **Stdio wiring:**
   - **Live mode (`.exec` / `$`):** final stage's `Stdout` streams to `currentStdout()`; **all stages' `Stderr`** stream to `currentStderr()`; stage 0's `Stdin` inherits `os.Stdin` by default (or `Null` / `FromBytes`).
   - **Capture mode (`.run` / `$!`):** final stage's `Stdout` is captured into a `bytes.Buffer` → `Bytes`; **every stage's `Stderr` is captured into its own `bytes.Buffer` and concatenated in stage order** into `Output :stderr` (zero mid-line interleaving, never loses upstream error messages like `cat: missing.txt: No such file or directory`); stage 0's `Stdin` defaults to empty/null unless `Inherit` or `FromBytes`.
5. **Cancellation, timeouts, & cleanup:** Every stage shares the active `TaskCtx` context (plus per-stage or outer `:timeout_ms`). If any stage fails to start or the context cancels/times out, cancel the pipeline context and **`Wait()` on every started stage** so no zombie processes leak.

### 5. Fail-Fast Exit Codes, `SIGPIPE`, and Exhaustive `enum ExecError`

Replace the flat `:kind Keyword` struct with a typed `enum ExecError` that cleanly separates application non-zero exits from OS failures:

```lisp
derive [Eq ToStr]
    enum ExecError
        ;; Process ran and exited with a non-zero status code (carries stage program name + captured Output).
        Exit Str Output
        ;; Executable or working directory was not found.
        NotFound Str
        ;; Permission denied executing binary or accessing working directory.
        PermissionDenied Str
        ;; Command or pipeline exceeded :timeout_ms (carries partial captured Output).
        Timeout Output
        ;; Invalid command configuration (empty program, NUL byte, non-positive timeout, bad env/dir).
        Invalid Str
        ;; Other OS-level failure (pipe creation, fork, wait).
        OsError Str
```

- **Return types:**
  - `Command.run : (Fn [Command] (Result Output ExecError))` (used by `$!`)
  - `Command.exec : (Fn [Command] (Result Nil ExecError))` (used by `$`)
  - `ExecError.message : (Fn [ExecError] Str)` for uniform human-readable error strings (e.g. `res.map_err ExecError.message`).
- **Fail-fast (`pipefail`) with `SIGPIPE` awareness:**
  - By default, a non-zero exit in **any** stage fails the command/pipeline with `(Error (Exit program output))` (carrying the failing stage's program name, exit code, final captured stdout, and stage-ordered concatenated stderr).
  - **Downstream-closed `SIGPIPE` exemption:** If an upstream stage `i` terminated specifically from `SIGPIPE` (`WaitStatus.Signal() == syscall.SIGPIPE`) and its downstream stage exited `0`, treat stage `i` as normal early termination so pipelines like `$! cat 10GB.log | head -n 5` succeed deterministically instead of flaking.
  - **3-stage precedence (flat root-cause error, no nested wrapping):** All stages run to completion/wait; if any stage hit an OS error (`NotFound`, `PermissionDenied`, `Timeout`, `Invalid`, `OsError`), return the first such OS error; otherwise return the **first** (leftmost, root-cause) non-zero stage's `Exit` error.
  - **Opt-out:** Setting `:allow_nonzero true` on a `Command` stage allows that stage to exit non-zero without turning into `Error` (for commands like `grep` or `diff`), returning `(Ok Output)` with `:code` intact. Alternatively, callers can match `(Error (Exit _ {:code 1}))` directly on `$!`.

### 6. General `sero` Data & Error Flow (`->`, `Result`/`Option`, & `try`)

- **Keep `->` and `->>` 100% pure syntactic Phase 1 macros** (no hidden `Result` unwrapping, no redundant `->?` macro).
- **Add standard `Option` & `Result` combinators** (in `ast/option_result_methods.go`, `evaluator/option_result.go`, per [web-core.md](web-core.md)):
  - `Option.map : (Fn [(Option a) (Fn [a] b)] (Option b))`
  - `Option.and_then : (Fn [(Option a) (Fn [a] (Option b))] (Option b))`
  - `Option.ok_or : (Fn [(Option a) e] (Result a e))`
  - `Result.map : (Fn [(Result t e) (Fn [t] u)] (Result u e))`
  - `Result.and_then : (Fn [(Result t e) (Fn [t] (Result u e))] (Result u e))`
- **Add pure Phase 1 `try` macro in [core/macros.sr](../../core/macros.sr):**
  Mirrors `local [pat expr ...] body...`, expanding to nested `match` forms that short-circuit on the first `(Error e)` while remaining fully type-checked in Phase 2.

Together, `->` handles linear transforms (mixing fallible `.and_then` and infallible `.map`), while `try` flattens multi-step sequences with named bindings:

```lisp
;; Linear transform with `->` + Result combinators
-> ($! git rev-parse --short HEAD)
    .map (fn [out] ((out :stdout).to_utf8_lossy))
    .map Str.trim

;; Multi-step script with `try` (replaces the 4-level match pyramid in tasks.x)
try [out (($! gofmt -l ".").map_err ExecError.message)
    ,s   ((out :stdout).to_utf8.map_err Utf8Error.message)
    ,_   (if (s.trim.empty?) (Ok Nil) (Error "gofmt check failed"))
    ,_   (($ go vet "./...").map_err ExecError.message)
    ,_   (($ go test "./...").map_err ExecError.message)]
    ($ go run main.go test).map_err ExecError.message
```

---

## Staged Implementation Plan

Each stage keeps `lake check` (`gofmt` + `go vet` + `go test ./...` + `sero test`) green:

1. **Stage 1 — `Bytes` Core Primitive & `Option`/`Result` Flow:**
   - Implement immutable `Bytes` (`ast/`, `typechecker/`, `evaluator/`), `bytes`, `Utf8Error`, `Str.to_bytes`, `Bytes.to_utf8`, `Bytes.to_utf8_lossy`, and `Eq`/`ToStr`/`Empty` impls.
   - Add `Option.map`, `Option.and_then`, `Option.ok_or`, `Result.map`, `Result.and_then`.
   - Add pure Phase 1 `try` macro in `core/macros.sr` with full typechecker and evaluator test coverage.

2. **Stage 2 — `core/cmd` Redesign (`Bytes`, OS Pipes, `enum ExecError`, `|` in `$`/`$!`):**
   - Update `core/cmd/cmd.sr`: `enum Stdin`, `Command` (`:stdin Stdin`, `:allow_nonzero Bool`, `.pipe`, `.stdin_bytes`, `.stdin_str`), `Output` (`Bytes`), `enum ExecError` + `.message`, `.exec : [Command] (Result Nil ExecError)`.
   - Implement concurrent multi-stage `os.Pipe` execution, `pipefail` + downstream-closed `SIGPIPE` exemption, stage-ordered `stderr` capture, and `TaskCtx`/timeout cleanup in `evaluator/cmd.go`.
   - Update `$` and `$!` in `core/cmd/macros.sr` to split bare `|` tokens into `.pipe` chains.
   - Update `core/cmd/cmd_test.sr`, `evaluator/eval_cmd_test.go`, `tasks.x`, and `docs/lang/10-builtins.md`.
