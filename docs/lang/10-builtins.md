# 10. Built-in Reference

## Built-in Functions & Types (`LoadBuiltins`)

| Name | Signature / Purpose |
|---|---|
| `+` | `(Fn [..Int] Int)` — integer addition |
| `Eq` | Built-in `protocol Eq [a]` declaring `anno = [a a] Bool`, pre-implemented for `Int`, `Str`, `Bytes`, `Bool`, `Nil`, `Symbol`, `Keyword`, `(List a) where (Eq a)`, `(Vec a) where (Eq a)`, unnamed `Struct`, prelude `(Option a) where (Eq a)`, `(Result t e) where (Eq t) (Eq e)`, `Utf8Error`, `Expr`, and unions whose variants satisfy `Eq`; extensible via `impl Eq MyType` or `derive [Eq]` |
| `=` | `(Fn [a a ..a] Bool where (Eq a))` — variadic (2+-arg) constrained polymorphic equality delegating pairwise to `Eq.=` (`= 1 1 1`, dot call `x.= y`, partial `1.=`, qualified `Int.=` / `Eq.=`, and passing `=` to 2+-arg or variadic higher-order functions) |
| `ToStr` | Built-in `protocol ToStr [a]` declaring `anno to_str [a] Str`, pre-implemented for `Int`, `Str` (identity / unquoted), `Bytes`, `Bool`, `Nil`, `Symbol`, `Keyword`, `(List a) where (ToStr a)`, `(Vec a) where (ToStr a)`, unnamed `Struct`, prelude `(Option a) where (ToStr a)`, `(Result t e) where (ToStr t) (ToStr e)`, `Utf8Error`, `Expr`, and unions whose variants satisfy `ToStr`; extensible via `impl ToStr MyType` or `derive [ToStr]` (`x.to_str`, `ToStr.to_str`) |
| `List.count` | `(Fn [(List a)] Int)` — number of elements in a list (`xs.count`) |
| `List.nth` | `(Fn [(List a) Int] (Option a))` — indexed lookup (`xs.nth i`; `None` if out of bounds) |
| `List.first` / `rest` / `last` | `(Fn [(List a)] (Option a))` / `(Fn [(List a)] (List a))` / `(Fn [(List a)] (Option a))` — head, tail (`'()` on empty), and last element |
| `List.conj` | `(Fn [(List a) a] (List a))` — immutable copy with element prepended to front (`xs.conj x`, Clojure `PersistentList` semantics) |
| `List.peek` / `pop` | `(Fn [(List a)] (Option a))` / `(Fn [(List a)] (Option (List a)))` — Clojure stack ops at the front of a list (`None` if empty) |
| `List.concat` / `reverse` | `(Fn [(List a) (List a)] (List a))` / `(Fn [(List a)] (List a))` — binary concatenation and reversal |
| `List.take` / `drop` | `(Fn [(List a) Int] (List a))` — take or drop `n` elements (clamped for `n <= 0` or `n >= count`) |
| `List.to_vec` | `(Fn [(List a)] (Vec a))` — convert list to a vector in order |
| `List.map` / `filter` | `(Fn [(List a) (Fn [a] b)] (List b))` / `(Fn [(List a) (Fn [a] Bool)] (List a))` — eager order-preserving map and filter |
| `List.reduce` | `(Fn [(List a) b (Fn [b a] b)] b)` — left fold (`xs.reduce init f`) |
| `List.each` | `(Fn [(List a) (Fn [a] Nil)] Nil)` — eager side-effecting iteration in order (`xs.each f`) |
| `Vec.count` | `(Fn [(Vec a)] Int)` — number of elements in a vector (`v.count`) |
| `Vec.nth` | `(Fn [(Vec a) Int] (Option a))` — indexed lookup (`v.nth i`; `None` if out of bounds) |
| `Vec.assoc` | `(Fn [(Vec a) Int a] (Option (Vec a)))` — immutable copy with index `i` updated (`v.assoc i x`; `None` if out of bounds) |
| `Vec.conj` | `(Fn [(Vec a) a] (Vec a))` — immutable copy with element appended (`v.conj x`) |
| `Vec.first` / `rest` / `last` | `(Fn [(Vec a)] (Option a))` / `(Fn [(Vec a)] (Vec a))` / `(Fn [(Vec a)] (Option a))` — head, tail (empty on empty), and last element |
| `Vec.peek` / `pop` | `(Fn [(Vec a)] (Option a))` / `(Fn [(Vec a)] (Option (Vec a)))` — Clojure stack ops at the end of a vector (`None` if empty) |
| `Vec.concat` / `reverse` | `(Fn [(Vec a) (Vec a)] (Vec a))` / `(Fn [(Vec a)] (Vec a))` — binary concatenation and reversal |
| `Vec.take` / `drop` | `(Fn [(Vec a) Int] (Vec a))` — take or drop `n` elements (clamped for `n <= 0` or `n >= count`) |
| `Vec.subvec` | `(Fn [(Vec a) Int Int] (Option (Vec a)))` — half-open slice `[start, end)` (`None` if out of bounds) |
| `Vec.to_list` | `(Fn [(Vec a)] (List a))` — convert vector to a list in order |
| `Vec.map` / `filter` | `(Fn [(Vec a) (Fn [a] b)] (Vec b))` / `(Fn [(Vec a) (Fn [a] Bool)] (Vec a))` — eager order-preserving map and filter |
| `Vec.reduce` | `(Fn [(Vec a) b (Fn [b a] b)] b)` — left fold (`v.reduce init f`) |
| `Vec.each` | `(Fn [(Vec a) (Fn [a] Nil)] Nil)` — eager side-effecting iteration in order (`v.each f`) |
| `Str.count` | `(Fn [Str] Int)` — Unicode rune count (`s.count`) |
| `Str.starts_with?` / `ends_with?` / `includes?` | `(Fn [Str Str] Bool)` — prefix, suffix, and substring predicates |
| `Str.blank?` | `(Fn [Str] Bool)` — `true` if empty or whitespace-only |
| `Str.trim` / `trim_prefix` / `trim_suffix` | `(Fn [Str] Str)` / `(Fn [Str Str] Str)` — whitespace and affix trimming |
| `Str.replace` | `(Fn [Str Str Str] Str)` — replace all occurrences (`s.replace old new`) |
| `Str.split` / `split_once` / `split_lines` | `(Fn [Str Str] (Vec Str))` / `(Fn [Str Str] (Option [Str Str]))` / `(Fn [Str] (Vec Str))` — full split, first split, or Clojure-style `\r?\n` line split |
| `Str.subs` | `(Fn [Str Int Int] (Option Str))` — rune-indexed half-open slice `[start, end)` (`None` if out of bounds) |
| `Str.upper_case` / `lower_case` | `(Fn [Str] Str)` — uppercase / lowercase conversion |
| `Str.concat` | `(Fn [Str Str] Str)` — binary string concatenation (`a.concat b`) |
| `Str.index_of` | `(Fn [Str Str] (Option Int))` — rune index of first occurrence (`None` if absent) |
| `Str.join` | `(Fn [Str (Vec Str)] Str)` — join a vector of strings with receiver separator (`",".join xs`, `"".join [a b c]`) |
| `Str.reverse` | `(Fn [Str] Str)` — Unicode rune-safe string reversal |
| `Str.parse_int` | `(Fn [Str] (Option Int))` — strict base-10 integer parse (`None` on invalid input or overflow) |
| `Str.to_bytes` | `(Fn [Str] Bytes)` — UTF-8 byte representation of a string |
| `bytes` | `(Fn [(Vec Int)] (Result Bytes Str))` — construct immutable `Bytes` from integer byte values (`0..255`) |
| `Bytes.count` | `(Fn [Bytes] Int)` — byte length (`b.count`) |
| `Bytes.nth` | `(Fn [Bytes Int] (Option Int))` — O(1) indexed byte lookup (`0..255`; `None` if out of bounds) |
| `Bytes.slice` | `(Fn [Bytes Int Int] (Option Bytes))` — O(1) zero-copy half-open slice `[start, end)` (`None` if out of bounds) |
| `Bytes.concat` | `(Fn [Bytes Bytes] Bytes)` — binary byte concatenation |
| `Bytes.index_of` | `(Fn [Bytes Bytes] (Option Int))` — byte offset of first matching subsequence (`None` if absent) |
| `Bytes.to_utf8` | `(Fn [Bytes] (Result Str Utf8Error))` — strict UTF-8 decoding returning `Utf8Error` (`:offset`, `.message`) on invalid bytes |
| `Bytes.to_utf8_lossy` | `(Fn [Bytes] Str)` — UTF-8 decoding replacing invalid bytes with `U+FFFD` |
| `Utf8Error` / `Utf8Error.message` | Built-in prelude `struct Utf8Error {:offset Int}` with type function `message : (Fn [Utf8Error] Str)` |
| `Int.+` / `-` / `*` | `(Fn [Int Int] Int)` — binary integer addition, subtraction, and multiplication type functions (`a.+ b`, `a.- b`, `a.* b`) |
| `Int.quot` / `rem` / `mod` | `(Fn [Int Int] (Option Int))` — integer division truncating toward zero (`quot`), dividend-sign remainder (`rem`), and divisor-sign modulus (`mod`); returns `None` on divide-by-zero |
| `Int.<` / `<=` / `>` / `>=` | `(Fn [Int Int] Bool)` — integer ordering comparison type functions (`a.< b`, etc.) |
| `Int.abs` / `neg` | `(Fn [Int] Int)` — absolute value and unary negation (`(5.neg).abs`, `5.neg`) |
| `Bool.not` | `(Fn [Bool] Bool)` — boolean negation type function (`flag.not`, `(v.empty?).not`) |
| `Symbol.name` / `Keyword.name` | `(Fn [Symbol] Str)` / `(Fn [Keyword] Str)` — string name of a symbol or keyword (`Keyword.name` strips the leading `:`) |
| `Struct.entries` / `count` | `(Fn [Struct] (List [Keyword Expr]))` / `(Fn [Struct] Int)` — sorted `[key value]` pairs and field count of an unnamed `Struct` (separate from `:entries`/`:count` field access; not inherited by nominal `struct`s) |
| `Symbol` / `Keyword` / `Struct` | Type constructors also accept `Str` (`(Symbol "Foo")`, `(Keyword "dry_run")`) and `(List [Keyword Expr])` (`(Struct pairs)`) for dynamic AST construction in macros |
| `source_loc` | `(Fn [Expr] {:line Int :col Int})` — source `{:line :col}` of an AST node's token (unwrapping `INDENT` and synthetic lists to their head element; commonly used with `&form` inside `defmacro`) |
| `gensym` | `(Fn [Str] Symbol)` — generate a unique lowercase-initial symbol for macro hygiene (`(gensym "opts")`) |
| `Option` / `None` / `Some` | Built-in prelude `enum Option [a]` with variants `None` and `Some a` |
| `Option.some?` / `none?` / `unwrap_or` / `map` / `and_then` / `ok_or` | Built-in type functions on `Option` (`some?`, `none?`, `unwrap_or`, `map : [(Option a) (Fn [a] b)] (Option b)`, `and_then : [(Option a) (Fn [a] (Option b))] (Option b)`, `ok_or : [(Option a) e] (Result a e)`) |
| `Result` / `Ok` / `Error` | Built-in prelude `enum Result [t e]` with variants `Ok t` and `Error e` |
| `Result.ok?` / `error?` / `unwrap_or` / `map` / `and_then` / `map_err` | Built-in type functions on `Result` (`ok?`, `error?`, `unwrap_or`, `map : [(Result t e) (Fn [t] u)] (Result u e)`, `and_then : [(Result t e) (Fn [t] (Result u e))] (Result u e)`, `map_err : [(Result t e) (Fn [e] f)] (Result t f)`) |
| `Expr` | Closed S-expression union of `Nil`, `Int`, `Str`, `Bool`, `Symbol`, `Keyword`, `List`, `Vec`, `Struct` |

## Auto-Imported from `core/` in the REPL

- **Macros** ([core/macros.sr](../../core/macros.sr)): `cond`, `->`, `->>`, `and`, `or`, `derive` (`Eq`, `ToStr`), `format` (compile-time `{}` string interpolation with `{{`/`}}` escapes expanding to static `.to_str` + `"".join`), `try` (monadic `Result` short-circuiting bindings mirroring `local`)
- **Prelude Types & Protocols** (built-in everywhere): `Option` (`None`, `Some`), `Result` (`Ok`, `Error`), `Utf8Error`, `Eq` (`=`), `ToStr` (`to_str`)
- **Protocols** ([core/empty.sr](../../core/empty.sr), [core/list.sr](../../core/list.sr), [core/str.sr](../../core/str.sr), [core/struct.sr](../../core/struct.sr), [core/vec.sr](../../core/vec.sr)): `Empty` (`anno empty? [a] Bool`, implemented for `(List a)`, `(Vec a)`, `Str`, `Bytes`, and unnamed `Struct`)

## Standard I/O Module (`core/io`)

Import explicitly via `import core/io [...]` ([core/io/io.sr](../../core/io/io.sr)). Plain `[Str] Nil` writers that compose cleanly with `format` and `ToStr.to_str`:

| Name | Signature / Purpose |
|---|---|
| `print` / `println` | `(Fn [Str] Nil)` — write a string to stdout without / with a trailing newline |
| `eprint` / `eprintln` | `(Fn [Str] Nil)` — write a string to stderr without / with a trailing newline |

## Standard Testing Module (`core/testing`)

Import explicitly via `import core/testing [...]` ([core/testing/testing.sr](../../core/testing/testing.sr)) and run co-located `*_test.sr` suites with `go run main.go test` / `lake test_sero`:

| Name | Signature / Purpose |
|---|---|
| `Failure` | `struct Failure {:msg Str :line Int :col Int}` (with `Eq`, `ToStr` impls) — structured assertion failure with call-site location |
| `Check` | Nominal wrapper `type Check (List Failure)` (empty = pass, non-empty = failures); type functions `passed?`, `failures`, `messages` |
| `TestCase` / `Suite` / `Test` | Pure test tree types (`alias Test (Union TestCase Suite)`) with lazy `(Fn [] Check)` thunks |
| `CaseResult` / `Summary` | Result types returned by `run` / `report`; type functions `CaseResult.passed?`, `CaseResult.messages`, `Summary.ok?` |
| `pass` / `fail` | `pass : (Fn [] Check)` and `defmacro fail [msg]` (recording call-site `:line`/`:col`; underlying `fail_at : (Fn [Str Int Int] Check)`) |
| `eq` / `neq` | Assertion macros recording call-site `:line`/`:col` (`actual` then `expected`/`unexpected`; underlying `eq_at` / `neq_at : (Fn [a a Int Int] Check where (Eq a) (ToStr a))`) |
| `ok` / `is_false` | Boolean assertion macros recording call-site `:line`/`:col` (underlying `ok_at` / `is_false_at : (Fn [Bool Int Int] Check)`) |
| `is_none` | `None` assertion macro recording call-site `:line`/`:col` (underlying `is_none_at : (Fn [(Option a) Int Int] Check)`) |
| `all` | `(Fn [..Check] Check)` — combines multiple checks, collecting every failure and its location in order |
| `label` | `(Fn [Str Check] Check)` — prefixes `:msg` on each failure of a `Check` while preserving `:line` and `:col` |
| `test` / `test_case` | `defmacro test [name first ..rest]` (hygienic lazy thunk sugar) and `test_case : (Fn [Str (Fn [] Check)] TestCase)` |
| `describe` | `(Fn [Str ..Test] Suite)` — groups test cases and nested suites |
| `run` / `report` | `(Fn [Test] Summary)` — execute a suite purely in `sero` (`report` prints `line:col: msg` for REPL use) |

## External Command Module (`core/cmd`)

Import explicitly via `import core/cmd [...]` ([core/cmd/cmd.sr](../../core/cmd/cmd.sr), [core/cmd/macros.sr](../../core/cmd/macros.sr)). Executes external processes and concurrent OS pipelines directly via argv and kernel `os.Pipe`s (no shell interpolation), using raw immutable `Bytes` for stdio and fail-fast `ExecError` results:

| Name | Signature / Purpose |
|---|---|
| `Stdin` | `enum Stdin [c]` (`Default`, `Inherit`, `Null`, `FromBytes Bytes`, `FromPipe c`, with `Eq`, `ToStr` impls) — standard input source for a `Command` stage (`Default` inherits parent stdin in `.exec` and uses `/dev/null` in `.run`) |
| `Command` | `struct Command {:program Str :args (Vec Str) :dir (Option Str) :env (Vec [Str Str]) :clear_env Bool :stdin (Stdin Command) :timeout_ms (Option Int) :allow_nonzero Bool}` (with `Eq`, `ToStr` impls); configure fields via `:dir`, `:clear_env`, `:stdin`, `:timeout_ms`, `:allow_nonzero`, append with `push_arg`, `push_args`, `push_env`, set stdin with `stdin_bytes`/`stdin_str`, chain OS pipes with `pipe : [Command Command] Command`, capture silently with `run : [Command] (Result Output ExecError)`, or stream live with `exec : [Command] (Result Nil ExecError)` |
| `Output` | `struct Output {:code Int :stdout Bytes :stderr Bytes}` (with `Eq`, `ToStr` impls); type function `ok? : [Output] Bool` (`= (o :code) 0`). In multi-stage `.run` pipelines, `:stderr` concatenates each stage's stderr in stage order |
| `ExecError` | `enum ExecError` (`Exit Str Output`, `NotFound Str`, `PermissionDenied Str`, `Timeout Output`, `Invalid Str`, `OsError Str`, with `Eq`, `ToStr` impls) + `ExecError.message : (Fn [ExecError] Str)`. Non-zero exits fail fast with `(Error (Exit prog output))` (with `pipefail` and downstream-closed `SIGPIPE` exemption; opt out per stage via `:allow_nonzero true`) |
| `command` | `(Fn [Str (Vec Str)] Command)` — construct a `Command` ready for chaining via `->` (`:dir`, `:clear_env`, `:stdin`, `:timeout_ms`, `:allow_nonzero`, `.stdin_str`, `.stdin_bytes`, `.push_arg`, `.push_args`, `.push_env`, `.pipe`, `.run`, `.exec`) |
| `run` | `(Fn [Str (Vec Str)] (Result Output ExecError))` — shorthand for `(command prog args).run` (silent capture) |
| `exec` | `(Fn [Str (Vec Str)] (Result Nil ExecError))` — shorthand for `(command prog args).exec` (live stdio streaming) |
| `$` | `defmacro $ [..tokens]` — ergonomic live-streaming command & bare-`\|` OS pipeline macro built on `command` + `.pipe` + `.exec`, returning `(Result Nil ExecError)`. Bare words (including flags, ints, strings, and dot-chains like `main.go`, `.gitignore`, `./script.sh`) become literal string args; bare unquoted `\|` splits concurrent OS pipeline stages (quoted `"a\|b"` stays literal); `~expr` interpolates via `ToStr.to_str`; `~..expr` splices a `(Vec Str)`; `~prog` supports a dynamic program |
| `$!` | `defmacro $! [..tokens]` — silent capture counterpart to `$`, supporting inline bare `\|` OS pipes via `command` + `.pipe` + `.run`, returning `(Result Output ExecError)` |

## Process & OS Module (`core/os`)

Import explicitly via `import core/os [...]` ([core/os/os.sr](../../core/os/os.sr)). Provides script arguments (passed verbatim after `<file.sr>` in `sero run <file.sr> [args...]`), environment lookup, and clean process exit:

| Name | Signature / Purpose |
|---|---|
| `args` | `(Fn [] (Vec Str))` — CLI arguments passed to the running script (empty in REPL/`sero test`) |
| `env` | `(Fn [Str] (Option Str))` — lookup an environment variable (`None` when unset) |
| `exit` | `(Fn [Int] Nil)` — terminate the script cleanly with the given exit status code |

## CLI Argument Parsing Module (`core/cli`)

Import explicitly via `import core/cli [...]` ([core/cli/cli.sr](../../core/cli/cli.sr)). Pure-`sero` Unix/GNU flag parser built on top of `core/os/args`, splitting raw argv into positional args, bare flags (`Flags`), and key-value options (`Kwargs`). Preserves flag names verbatim (e.g. `"dry-run"`), expands `-abc` clusters as bare flags only, treats `-` and negative numbers (`-5`, `-3.14`) as values/positionals, and stops flag parsing at `--`:

| Name | Signature / Purpose |
|---|---|
| `Flags` | Nominal `type Flags (Vec Str)` (with `Eq`, `ToStr`, `Empty` impls) — bare flags only; type functions `has? : [Flags Str] Bool`, `count : [Flags Str] Int`, `all : [Flags] (Vec Str)` |
| `Kwargs` | Nominal `type Kwargs (Vec [Str Str])` (with `Eq`, `ToStr`, `Empty` impls) — key-value options only; type functions `get : [Kwargs Str] (Option Str)` (last value wins, `None` when absent), `get_all : [Kwargs Str] (Vec Str)`, `keys : [Kwargs] (Vec Str)` (unique in first-seen order), `entries : [Kwargs] (Vec [Str Str])` |
| `ParsedArgs` | `struct ParsedArgs {:args (Vec Str) :flags Flags :kwargs Kwargs}` (with `Eq`, `ToStr` impls) |
| `parse_args` | `(Fn [(Vec Str)] ParsedArgs)` — pure parser for any raw argument vector |
| `args` | `(Fn [] (Vec Str))` — parsed positional arguments from `(os/args)` |
| `flags` | `(Fn [] Flags)` — parsed bare flags from `(os/args)` |
| `kwargs` | `(Fn [] Kwargs)` — parsed key-value options from `(os/args)` |

## Filesystem Module (`core/fs`)

Import explicitly via `import core/fs [...]` ([core/fs/fs.sr](../../core/fs/fs.sr)). Minimal filesystem inspection and file reading:

| Name | Signature / Purpose |
|---|---|
| `read_file` | `(Fn [Str] (Result Str Str))` — read the entire file at `path` into a `Str`, or return `Error` with the OS error message |
| `exists?` | `(Fn [Str] Bool)` — return `true` if `path` exists on disk, `false` otherwise |

## Parser Module (`core/parser`)

Import explicitly via `import core/parser [...]` ([core/parser/parser.sr](../../core/parser/parser.sr)). Parses `sero` source code into its AST while preserving original `line:col` tokens:

| Name | Signature / Purpose |
|---|---|
| `parse` | `(Fn [Str] (Result (List Expr) Str))` — parse `sero` source text into its top-level `(do ...)` AST list (suitable for AST inspection and tooling), or return `Error` with formatted parser errors |

## Concurrency Module (`core/conc`)

Import explicitly via `import core/conc [...]` ([core/conc/conc.sr](../../core/conc/conc.sr), [core/conc/macros.sr](../../core/conc/macros.sr), [core/conc/ops.sr](../../core/conc/ops.sr)). Provides colorless structured concurrency, safe typed channels, `select`, shielded cleanup, and self-hosted combinators (see [11. Concurrency](11-concurrency.md)):

| Name | Signature / Purpose |
|---|---|
| `Scope` | Built-in parameterized type `(Scope e)` — structured concurrency scope handle; type functions `Scope.spawn : (Fn [(Scope e) (Fn [] (Result a e))] (Task a))` and `Scope.cancel : (Fn [(Scope e)] Nil)` |
| `Task` | Built-in parameterized type `(Task a)` — handle to a spawned task; type function `Task.await : (Fn [(Task a)] a)` |
| `Chan` | Built-in parameterized type `(Chan a)` — safe typed channel constructed via `((Chan T) cap)` or bidirectional `(chan cap)` (`0` = unbuffered, `> 0` = bounded); type functions `Chan.send : (Fn [(Chan a) a] (Result Nil SendError))`, `Chan.recv : (Fn [(Chan a)] (Option a))`, `Chan.close : (Fn [(Chan a)] Nil)` (idempotent) |
| `SelectCase` | Built-in parameterized type `(SelectCase r)` — select arm constructed by `on_recv` / `on_send` / `on_after` |
| `SendError` / `ChannelClosed` | Built-in `enum SendError` (with `Eq`, `ToStr`) with variant `ChannelClosed` returned by `Chan.send` on a closed channel |
| `TimeoutError` / `TimedOut` / `Failed` | Built-in `enum TimeoutError [e]` (with `Eq where (Eq e)` and `ToStr where (ToStr e)`) with variants `TimedOut` and `Failed e`, returned by timed scopes and `timeout` |
| `with_scope` / `with_scope_timeout` | `(Fn [(Fn [(Scope e)] (Result a e))] (Result a e))` / `(Fn [Int (Fn [(Scope e)] (Result a e))] (Result a (TimeoutError e)))` — underlying Go scope primitives |
| `chan` / `sleep` / `with_finally` | `chan : (Fn [Int] (Chan a))` (bidirectional element inference), `sleep : (Fn [Int] Nil)` (cancellation-aware), `with_finally : (Fn [(Fn [] Nil) (Fn [] a)] a)` (shielded cleanup) |
| `on_recv` / `on_send` / `on_after` / `select_run` | Underlying Go `select` case constructors and runner (`select_run : (Fn [..(SelectCase r)] r)`) |
| `scope` / `spawn` / `try_spawn` / `spawn_ok` / `ensure` / `select` | Phase 1 macros for structured scopes (`scope`, `scope [s]`, `scope {:timeout_ms ms}`, `scope [s] {:timeout_ms ms}`), fail-fast/isolated/pure task spawning, shielded cleanup, and channel/timer multiplexing |
| `settle` / `all_or_errors` / `first_ok` / `race` / `timeout` / `retry` / `pmap` | Self-hosted high-level concurrency combinators written in pure `sero` |
