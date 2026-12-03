# 10. Built-in Reference

## Built-in Functions & Types (`LoadBuiltins`)

| Name | Signature / Purpose |
|---|---|
| `+` | `(Fn [..Int] Int)` — integer addition |
| `Eq` | Built-in `protocol Eq [a]` declaring `anno = [a a] Bool`, pre-implemented for `Int`, `Str`, `Bool`, `Nil`, `Symbol`, `Keyword`, `(List a) where (Eq a)`, `(Vec a) where (Eq a)`, unnamed `Struct`, `Expr`, and unions whose variants satisfy `Eq` (`Err` impl in [core/types.x](../../core/types.x)); extensible via `impl Eq MyType` |
| `=` | `(Fn [a a ..a] Bool where (Eq a))` — variadic (2+-arg) constrained polymorphic equality delegating pairwise to `Eq.=` (`= 1 1 1`, message `x.= y`, bound `1.=`, unbound `Int.=` / `Eq.=`, and passing `=` to 2+-arg or variadic higher-order functions) |
| `concat` | `(Fn [..Str] Str)` — string concatenation |
| `str` | `(Fn [..Any] Str)` — stringify and concatenate values |
| `car` | `(Fn [(List a)] (Maybe a))` — first element of a list (or `nil` if empty) |
| `cdr` | `(Fn [(List a)] (List a))` — rest of a list |
| `cons` | `(Fn [a (List a)] (List a))` — prepend element to a list |
| `append` | `(Fn [..(List a)] (List a))` — concatenate lists |
| `Vec.len` | `(Fn [(Vec a)] Int)` — number of elements in a vector (`v.len`) |
| `Vec.get` | `(Fn [(Vec a) Int] (Maybe a))` — indexed lookup (`v.get i`; `nil` if out of bounds) |
| `Vec.set` | `(Fn [(Vec a) Int a] (Maybe (Vec a)))` — immutable copy with index `i` updated (`v.set i x`; `nil` if out of bounds) |
| `Vec.push` | `(Fn [(Vec a) a] (Vec a))` — immutable copy with element appended (`v.push x`) |
| `Str.len` | `(Fn [Str] Int)` — Unicode rune length (`s.len`) |
| `Str.starts_with?` / `ends_with?` / `contains?` | `(Fn [Str Str] Bool)` — prefix, suffix, and substring predicates |
| `Str.trim` / `trim_prefix` / `trim_suffix` | `(Fn [Str] Str)` / `(Fn [Str Str] Str)` — whitespace and affix trimming |
| `Str.replace` | `(Fn [Str Str Str] Str)` — replace all occurrences (`s.replace old new`) |
| `Str.split` / `split_once` | `(Fn [Str Str] (Vec Str))` / `(Fn [Str Str] (Maybe [Str Str]))` — full split or first split on delimiter |
| `Str.slice` | `(Fn [Str Int Int] (Maybe Str))` — rune-indexed half-open slice `[start, end)` (`nil` if out of bounds) |
| `Str.upper` / `lower` | `(Fn [Str] Str)` — uppercase / lowercase conversion |
| `Str.parse_int` | `(Fn [Str] (Maybe Int))` — strict base-10 integer parse (`nil` on invalid input or overflow) |
| `Int.+` / `Int.-` | `(Fn [Int Int] Int)` — binary integer addition and subtraction messages (`a.+ b`, `a.- b`) |
| `Int.<` / `<=` / `>` / `>=` | `(Fn [Int Int] Bool)` — integer ordering comparison messages (`a.< b`, etc.) |
| `Bool.not` | `(Fn [Bool] Bool)` — boolean negation message (`flag.not`, `(v.empty?).not`) |
| `Struct.entries` | `(Fn [Struct] (List [Keyword Any]))` — sorted `[key value]` pairs of an unnamed `Struct` (separate from `:entries` field access; not inherited by nominal `struct`s) |
| `Symbol` / `Keyword` / `Struct` | Type constructors also accept `Str` (`(Symbol "Foo")`, `(Keyword "dry_run")`) and `(List [Keyword Any])` (`(Struct pairs)`) for dynamic AST construction in macros |
| `print` | `(Fn [..Any] Nil)` — print values to stdout without a trailing newline |
| `println` | `(Fn [..Any] Nil)` — print values to stdout with a trailing newline |
| `source_loc` | `(Fn [Any] {:line Int :col Int})` — source `{:line :col}` of an AST node's token (unwrapping `INDENT` and synthetic lists to their head element; commonly used with `&form` inside `defmacro`) |
| `gensym` | `(Fn [Str] Symbol)` — generate a unique lowercase-initial symbol for macro hygiene (`(gensym "opts")`) |
| `Any` | Universal top type accepting all runtime values |
| `Expr` | Union of `Nil`, `Int`, `Str`, `Bool`, `Symbol`, `Keyword`, `List`, `Vec`, `Struct` |

## Auto-Imported from `core/` in the REPL

- **Macros** ([core/macros.x](../../core/macros.x)): `cond`, `->`, `->>`, `and`, `or`
- **Types & Aliases** ([core/types.x](../../core/types.x)): `Maybe`, `Result`, `Err`
- **Protocols** ([core/empty.x](../../core/empty.x), [core/str.x](../../core/str.x), [core/vec.x](../../core/vec.x)): `Empty` (`anno empty? [a] Bool`, implemented for `(Vec a)` and `Str`)

## Standard Testing Module (`core/testing`)

Import explicitly via `import core/testing [...]` ([core/testing/testing.x](../../core/testing/testing.x)) and run co-located `*_test.x` suites with `go run main.go test` / `make test-lm`:

| Name | Signature / Purpose |
|---|---|
| `Failure` | `struct Failure {:msg Str :line Int :col Int}` (with `Eq` impl) — structured assertion failure with call-site location |
| `Check` | Nominal wrapper `type Check (List Failure)` (empty = pass, non-empty = failures); inherent messages `passed?`, `failures`, `messages` |
| `TestCase` / `Suite` / `Test` | Pure test tree types (`alias Test (Union TestCase Suite)`) with lazy `(Fn [] Check)` thunks |
| `CaseResult` / `Summary` | Result types returned by `run` / `report`; inherent messages `CaseResult.passed?`, `CaseResult.messages`, `Summary.ok?` |
| `pass` / `fail` | `pass : (Fn [] Check)` and `defmacro fail [msg]` (recording call-site `:line`/`:col`; underlying `fail_at : (Fn [Str Int Int] Check)`) |
| `eq` / `neq` | Assertion macros recording call-site `:line`/`:col` (`actual` then `expected`/`unexpected`; underlying `eq_at` / `neq_at : (Fn [a a Int Int] Check where (Eq a))`) |
| `ok` / `is_false` | Boolean assertion macros recording call-site `:line`/`:col` (underlying `ok_at` / `is_false_at : (Fn [Bool Int Int] Check)`) |
| `is_nil` | Nil assertion macro recording call-site `:line`/`:col` (underlying `is_nil_at : (Fn [Any Int Int] Check)`) |
| `all` | `(Fn [..Check] Check)` — combines multiple checks, collecting every failure and its location in order |
| `label` | `(Fn [Str Check] Check)` — prefixes `:msg` on each failure of a `Check` while preserving `:line` and `:col` |
| `test` / `test_case` | `defmacro test [name first ..rest]` (hygienic lazy thunk sugar) and `test_case : (Fn [Str (Fn [] Check)] TestCase)` |
| `describe` | `(Fn [Str ..Test] Suite)` — groups test cases and nested suites |
| `run` / `report` | `(Fn [Test] Summary)` — execute a suite purely in `lm` (`report` prints `line:col: msg` for REPL use) |

## External Command Module (`core/cmd`)

Import explicitly via `import core/cmd [...]` ([core/cmd/cmd.x](../../core/cmd/cmd.x), [core/cmd/macros.x](../../core/cmd/macros.x)). Executes external processes directly via argv (no shell interpolation) and keeps working directory / environment stateless and explicit per command:

| Name | Signature / Purpose |
|---|---|
| `Command` | `struct Command {:program Str :args (Vec Str) :dir (Maybe Str) :env (Vec [Str Str]) :clear_env Bool :stdin (Maybe Str) :timeout_ms (Maybe Int)}` (with `Eq` impl); set fields directly via immutable `:dir`, `:clear_env`, `:stdin`, `:timeout_ms`, append with bound messages `push_arg`, `push_args`, `push_env`, capture silently with `run : [Command] (Result ExecError Output)`, or stream stdio live with `exec : [Command] (Result ExecError Int)` |
| `Output` | `struct Output {:code Int :stdout Str :stderr Str}` (with `Eq` impl); bound message `ok? : [Output] Bool` (`= (o :code) 0`). Non-zero exit codes return `Output` (not `Err`) |
| `ExecError` | `struct ExecError {:kind Keyword :message Str :code Int :stdout Str :stderr Str}` (with `Eq` impl); `:kind` is one of `:invalid`, `:not_found`, `:permission_denied`, `:timeout`, `:os_error` |
| `command` | `(Fn [Str (Vec Str)] Command)` — construct a `Command` ready for chaining via `->` (`:dir`, `:clear_env`, `:stdin`, `:timeout_ms`, `.push_arg`, `.push_args`, `.push_env`, `.run`, `.exec`) |
| `run` | `(Fn [Str (Vec Str)] (Result ExecError Output))` — shorthand for `(command prog args).run` (silent capture) |
| `exec` | `(Fn [Str (Vec Str)] (Result ExecError Int))` — shorthand for `(command prog args).exec` (live stdio streaming) |
| `$` | `defmacro $ [..tokens]` — ergonomic live-streaming command macro built on `command` + `.exec`, returning `(Result ExecError Int)`. Bare words (including flags, ints, strings, and dot-chains like `main.go`, `.gitignore`, `./script.sh`) become literal string args; `~expr` interpolates a value via `str`; `~..expr` splices a `(Vec Str)`; `~prog` supports a dynamic program |
| `$!` | `defmacro $! [..tokens]` — silent capture counterpart to `$`, built on `command` + `.run`, returning `(Result ExecError Output)` |

## Process & OS Module (`core/os`)

Import explicitly via `import core/os [...]` ([core/os/os.x](../../core/os/os.x)). Provides script arguments (passed verbatim after `<file.x>` in `lm run <file.x> [args...]`), environment lookup, stderr printing, and clean process exit:

| Name | Signature / Purpose |
|---|---|
| `args` | `(Fn [] (Vec Str))` — CLI arguments passed to the running script (empty in REPL/`lm test`) |
| `env` | `(Fn [Str] (Maybe Str))` — lookup an environment variable (`nil` when unset) |
| `eprint` / `eprintln` | `(Fn [..Any] Nil)` — print values to stderr without / with a trailing newline |
| `exit` | `(Fn [Int] Nil)` — terminate the script cleanly with the given exit status code |

## CLI Argument Parsing Module (`core/cli`)

Import explicitly via `import core/cli [...]` ([core/cli/cli.x](../../core/cli/cli.x)). Pure-`lm` Unix/GNU flag parser built on top of `core/os.args`, splitting raw argv into positional args, bare flags (`Flags`), and key-value options (`Kwargs`). Preserves flag names verbatim (e.g. `"dry-run"`), expands `-abc` clusters as bare flags only, treats `-` and negative numbers (`-5`, `-3.14`) as values/positionals, and stops flag parsing at `--`:

| Name | Signature / Purpose |
|---|---|
| `Flags` | Nominal `type Flags (Vec Str)` (with `Eq`, `Empty` impls) — bare flags only; inherent messages `has? : [Flags Str] Bool`, `count : [Flags Str] Int`, `all : [Flags] (Vec Str)` |
| `Kwargs` | Nominal `type Kwargs (Vec [Str Str])` (with `Eq`, `Empty` impls) — key-value options only; inherent messages `get : [Kwargs Str] (Maybe Str)` (last value wins, `nil` when absent), `get_all : [Kwargs Str] (Vec Str)`, `keys : [Kwargs] (Vec Str)` (unique in first-seen order), `entries : [Kwargs] (Vec [Str Str])` |
| `ParsedArgs` | `struct ParsedArgs {:args (Vec Str) :flags Flags :kwargs Kwargs}` (with `Eq` impl) |
| `parse_args` | `(Fn [(Vec Str)] ParsedArgs)` — pure parser for any raw argument vector |
| `args` | `(Fn [] (Vec Str))` — parsed positional arguments from `(os.args)` |
| `flags` | `(Fn [] Flags)` — parsed bare flags from `(os.args)` |
| `kwargs` | `(Fn [] Kwargs)` — parsed key-value options from `(os.args)` |

## Task Runner Module (`core/task`)

Import explicitly via `import core/task [...]` ([core/task/base.x](../../core/task/base.x), [core/task/doc.x](../../core/task/doc.x), [core/task/exec.x](../../core/task/exec.x), [core/task/parse.x](../../core/task/parse.x), [core/task/runner.x](../../core/task/runner.x), [core/task/syntax.x](../../core/task/syntax.x)). Pure-`lm` Rake/Makefile-style task runner with typed positional args, kwargs, flags, strict schema-aware CLI parsing, and automatic `--help` / `--list` / `help <task>` documentation. Pair with `#!/usr/bin/env lm` for standalone executable taskfiles (such as [tasks.x](../../tasks.x)):

| Name | Signature / Purpose |
|---|---|
| `deftask` | `defmacro deftask [name ..clauses]` — defines a normal typed function `name` returning `(Result Str Nil)` plus task metadata. Supports 4-space indented `:doc "..."`, `:arg var Type "desc"` (or `{:default ... :desc "..."}`), `:kwarg var Type {:long "..." :short "..." :default ... :desc "..."}`, and `:flag var {:long "..." :short "..." :desc "..."}` clauses; supported types are `Str`, `Int`, `(Maybe Str)`, `(Maybe Int)`, `(Vec Str)`, `(Vec Int)` (and `Bool` for `:flag`). Compose tasks by calling them directly as ordinary functions |
| `exec` | `defmacro exec [..tokens]` — echoes `+ <cmd...>` to stderr, streams output live via `core/cmd` `.exec`, and returns `(Result Str Nil)` (`nil` on exit `0`, `Err` on spawn error or non-zero exit) |
| `ok_exec` | `(Fn [(Result ExecError Int)] (Result Str Nil))` — converts a raw `core/cmd.$` / `.exec` result into `(Result Str Nil)` |
| `format_cmd` | `(Fn [Command] Str)` — formats a `Command` as `+ prog args...` with shell-safe quoting for spaces/newlines |
| `app` / `run_cli` | `defmacro app [opts? [t1 t2 ...]]` builds a pure `App` from task names; `defmacro run_cli [opts? [t1 t2 ...]]` dispatches against `(os.args)` and exits with `0` (ok/help), `1` (runtime `Err`), or `2` (CLI usage/validation error) |
| `dispatch` | `(Fn [App (Vec Str)] DispatchResult)` — pure CLI dispatcher supporting `-h`/`--help`, `-l`/`--list`, `help <task>`, `<task> --help`, `:default` task, strict option validation, and schema-aware flag/kwarg/positional parsing |
| `format_help` / `format_list` / `format_task_help` | Pure documentation formatters returning `Str` for app overview, task list, and per-task typed parameter help |
| `Task` / `App` / `DispatchResult` | Core immutable data types (`ArgSpec`, `KwargSpec`, `FlagSpec`, `ParsedInput`, `TaskFailure`, `TaskResult`) |
