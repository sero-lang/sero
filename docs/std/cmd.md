# External Commands (`core/cmd`)

`core/cmd` executes external processes and concurrent OS pipelines directly via `argv` and kernel OS pipes — **never through a shell** (zero shell-injection risk). Stdio uses immutable `Bytes`, and non-zero exits fail fast as typed `ExecError` values.

## `$` and `$!` Macros (Ergonomic Commands & Pipelines)

- **`$`** streams stdout/stderr live to the terminal and returns `(Result Nil ExecError)`.
- **`$!`** captures stdout/stderr silently into `Output` and returns `(Result Output ExecError)`.
- Bare words (including flags, numbers, strings, and dot paths like `main.go` or `./script.sh`) become literal `argv` tokens.
- Bare unquoted `|` creates a concurrent OS pipeline (quoted `"a|b"` stays literal).
- `~expr` interpolates any `ToStr` value; `~..expr` splices a `(Vec Str)`.

```clojure
import core/cmd [$! ExecError]

let word "sero"
let extra ["-n"]
let res ($! echo ~..extra ~word)

match res
    (Ok {:stdout out})
        out.to_utf8_lossy ; => "sero"
    (Error err)
        err.message
```

Concurrent OS pipelines with bare `|`:

<!-- doc:check -->
```clojure
import core/cmd [$ $!]

let _ ($ ls -la)
let filtered ($! ls -1 | grep ".go")
filtered
```

## `Command` Builder & Pipelines

Use `command` + `->` when you need working directory, environment variables, custom stdin, timeouts, or `:allow_nonzero true`:

```clojure
import core/cmd [command]

let res
    -> (command "cat" [])
        .stdin_str "hello pipe\n"
        :timeout_ms (Some 2000)
        .run

match res
    (Ok {:stdout out})
        (out.to_utf8_lossy).trim ; => "hello pipe"
    (Error err)
        err.message
```

Chain stages programmatically with `.pipe`:

<!-- doc:check -->
```clojure
import core/cmd [command]

let pipeline
    -> (command "printf" ["b\na\nc\n"])
        .pipe (command "sort" [])
        .run

pipeline
```

## API Reference

| Export | Definition / Methods |
|---|---|
| `$` / `$!` | Macros building `command` + `.pipe` + `.exec` (`Result Nil ExecError`) or `.run` (`Result Output ExecError`) |
| `command` | `(Fn [Str (Vec Str)] Command)` — build a `Command` with default options |
| `run` / `exec` | `(Fn [Str (Vec Str)] (Result Output ExecError))` / `(Fn [Str (Vec Str)] (Result Nil ExecError))` |
| `Command` | `struct Command {:program Str :args (Vec Str) :dir (Option Str) :env (Vec [Str Str]) :clear_env Bool :stdin (Stdin Command) :timeout_ms (Option Int) :allow_nonzero Bool}` (`Eq`, `ToStr`) |
| `Command` methods | `.push_arg [Command Str] Command`, `.push_args [Command (Vec Str)] Command`, `.push_env [Command Str Str] Command`, `.stdin_bytes [Command Bytes] Command`, `.stdin_str [Command Str] Command`, `.pipe [Command Command] Command`, `.run [Command] (Result Output ExecError)`, `.exec [Command] (Result Nil ExecError)` |
| `Stdin` | `enum Stdin [c]` (`Default`, `Inherit`, `Null`, `FromBytes Bytes`, `FromPipe c`; `Eq`, `ToStr`). `Default` inherits stdin in `.exec` and uses `/dev/null` in `.run`. |
| `Output` | `struct Output {:code Int :stdout Bytes :stderr Bytes}` (`Eq`, `ToStr`); `.ok? [Output] Bool`. Multi-stage `.run` concatenates each stage's stderr in order. |
| `ExecError` | `enum ExecError` (`Exit Str Output`, `NotFound Str`, `PermissionDenied Str`, `Timeout Output`, `Invalid Str`, `OsError Str`; `Eq`, `ToStr`); `.message [ExecError] Str`. Pipelines enforce `pipefail` with downstream-closed `SIGPIPE` exemption. |
