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
| `print` | `(Fn [..Any] Nil)` — print values without a trailing newline |
| `println` | `(Fn [..Any] Nil)` — print values with a trailing newline |
| `source_loc` | `(Fn [Any] {:line Int :col Int})` — source `{:line :col}` of an AST node's token (unwrapping `INDENT` and synthetic lists to their head element; commonly used with `&form` inside `defmacro`) |
| `Any` | Universal top type accepting all runtime values |
| `Expr` | Union of `Nil`, `Int`, `Str`, `Bool`, `Symbol`, `Keyword`, `List`, `Vec`, `Struct` |

## Auto-Imported from `core/` in the REPL

- **Macros** ([core/macros.x](../../core/macros.x)): `cond`, `->`, `->>`
- **Types & Aliases** ([core/types.x](../../core/types.x)): `Maybe`, `Result`, `Err`
- **Protocols** ([core/vec.x](../../core/vec.x)): `Empty` (`anno empty? [a] Bool`, implemented for `(Vec a)`)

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
