# System & Parsing (`core/io`, `core/os`, `core/fs`, `core/cli`, `core/parser`)

## `core/io` — Standard Output & Error

Plain `[Str] Nil` writers that compose with `format` and `ToStr.to_str`.

```clojure
import core/io [print println eprint eprintln]

println (format "ready on port {}" 8080)
eprintln "warning: using defaults"
```

| Export | Signature | Behavior |
|---|---|---|
| `print` / `println` | `(Fn [Str] Nil)` | Write to stdout without / with trailing newline |
| `eprint` / `eprintln` | `(Fn [Str] Nil)` | Write to stderr without / with trailing newline |

---

## `core/os` — Arguments, Environment & Exit

```clojure
import core/os [args env exit]

let argv (args)
let mode ((env "APP_ENV").unwrap_or "dev")
format "mode={} argc={}" mode (argv.count)
```

| Export | Signature | Behavior |
|---|---|---|
| `args` | `(Fn [] (Vec Str))` | Script arguments passed after `<file.sr>` (empty in REPL / `sero test`) |
| `env` | `(Fn [Str] (Option Str))` | Environment variable lookup (`None` when unset) |
| `exit` | `(Fn [Int] Nil)` | Terminate process cleanly with exit status code |

---

## `core/fs` — Filesystem

```clojure
import core/fs [exists? read_file]

let has_readme (exists? "readme.md")
let first_line
    match (read_file "readme.md")
        (Ok content)
            ((content.split_lines).first).unwrap_or ""
        (Error msg)
            format "read failed: {}" msg

[has_readme first_line]
```

| Export | Signature | Behavior |
|---|---|---|
| `read_file` | `(Fn [Str] (Result Str Str))` | Read entire file at `path` into `Str`, or `Error` message |
| `exists?` | `(Fn [Str] Bool)` | `true` if `path` exists on disk |

---

## `core/cli` — CLI Argument Parsing

Unix/GNU flag parser built on `core/os`. Splits argv into positional args, bare flags (`Flags`), and key-value options (`Kwargs`). Preserves flag names verbatim (e.g. `"dry-run"`), expands `-abc` clusters into bare flags, treats `-` and negative numbers (`-5`) as values/positionals, and stops flag parsing at `--`.

```clojure
import core/cli [parse_args]

let raw ["deploy" "--env" "prod" "-vv" "--tag=web" "--tag" "api" "--" "--extra"]
let {:args pos :flags fl :kwargs kw} (parse_args raw)

[ pos
  (fl.count "v")
  (kw.get "env")
  (kw.get_all "tag") ]
; => [ [ "deploy" "--extra" ] 2 (Some "prod") [ "web" "api" ] ]
```

| Export | Signature / Methods |
|---|---|
| `parse_args` | `(Fn [(Vec Str)] ParsedArgs)` — pure parser for any raw argv |
| `args` / `flags` / `kwargs` | `(Fn [] (Vec Str))` / `(Fn [] Flags)` / `(Fn [] Kwargs)` — parsed from `(os/args)` |
| `ParsedArgs` | `struct ParsedArgs {:args (Vec Str) :flags Flags :kwargs Kwargs}` (`Eq`, `ToStr`) |
| `Flags` | `type Flags (Vec Str)` (`Eq`, `ToStr`, `Empty`) — `.has? [Flags Str] Bool`, `.count [Flags Str] Int`, `.all [Flags] (Vec Str)` |
| `Kwargs` | `type Kwargs (Vec [Str Str])` (`Eq`, `ToStr`, `Empty`) — `.get [Kwargs Str] (Option Str)` *(last wins)*, `.get_all [Kwargs Str] (Vec Str)`, `.keys [Kwargs] (Vec Str)`, `.entries [Kwargs] (Vec [Str Str])` |

---

## `core/parser` — Parsing Sero Source to AST

Parses Sero source text into its top-level `(do ...)` AST list while preserving original `line:col` tokens.

```clojure
import core/parser [parse]

match (parse "+ 1 2")
    (Ok ast)
        ast.count ; => 2 (`do` + `(+ 1 2)`)
    (Error err)
        0
```

| Export | Signature | Behavior |
|---|---|---|
| `parse` | `(Fn [Str] (Result (List Expr) Str))` | Parse Sero source into `(do ...)` AST list, or formatted parser error |
