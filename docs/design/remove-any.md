# Removing `Any` from `sero` (`ToStr`, `format`, `core/io`, & Typed AST Boundaries)

**Status:** Implemented (Phases 1–6 complete across `ast/`, `typechecker/`, `evaluator/`, `repl/`, `core/`, and `docs/`).

This document records the decision to remove `Any` completely from `sero` (both user-facing and compiler-internal), the replacements for every current `Any` surface, how dynamic external data like JSON fits without `Any`, and a staged implementation plan.

---

## Motivation & Philosophy

`sero` is a statically typed, Elm-inspired Lisp aimed at systems programming, CLI tooling, and services, with a planned compiled Go/native backend ([decisions.md](decisions.md)).

### Why `sero` does not need `Any`
- **External untyped data (JSON, YAML, TOML, wire protocols) is closed, not `Any`:** Neither Elm nor Rust uses `Any` for JSON. JSON has a closed 6-type grammar — modeled cleanly with a tagged `enum Json` (exhaustive `match` at compile time) and typed decoders / `derive` into domain structs.
- **Systems I/O & concurrency don't need `Any`:** Files, processes, CLI parsing, sockets, and `core/conc` (`Scope`, `Task`, `Chan`, `Result`, `Option`) are strictly safer and faster without `Any`.
- **Dynamic dispatch & downcasting already work without `Any`:** Existential 1-parameter protocols (e.g. `protocol Error [a]`, `protocol Closer [a]`) already support heterogeneous collections (`(Vec Closer)`) and runtime downcasting in `match` without accepting arbitrary `Int` or `Fn` values.
- **Compiled backend friendliness:** Removing `Any` eliminates arbitrary runtime boxing, reflection-backed formatting, and an embedded runtime interpreter from compiled binaries.
- **Minimalism & reversibility:** Removing a core type later is much harder than adding an explicit opt-in escape hatch (like Rust's library-level `dyn Any` box) later if an open-world plugin/middleware framework ever genuinely requires one.

---

## Audit of Current `Any` Surfaces

Every user-facing occurrence of `Any` in the codebase today falls into 6 surfaces:

| Current surface | Location | Replacement |
|---|---|---|
| `str`, `print`, `println`, `core/os/eprint`, `core/os/eprintln` (`[..Any]`) | `evaluator/builtin.go`, `core/os/os.sr` | Built-in `ToStr` protocol + `format` macro (`core`) + `[Str] Nil` writers in new `core/io`; drop `str` |
| `eval : (Fn [Expr] Any)` | `typechecker/checker.go`, `evaluator/eval.go` | Remove runtime `eval` special form from user code (macros & REPL keep internal Go `evalRuntime`) |
| `Struct.entries`, `(Struct pairs)`, bare `Struct` `match` | `ast/struct_methods.go`, `typechecker/call.go`, `typechecker/destructure.go` | Bare `Struct` = `Expr`-valued unnamed struct (`(List [Keyword Expr])`) |
| `source_loc : (Fn [Any] {:line Int :col Int})` | `evaluator/builtin.go` | `(Fn [Expr] {:line Int :col Int})` |
| `with_finally : (Fn [(Fn [] Any) (Fn [] a)] a)` | `evaluator/conc_preload.go` | Strict `(Fn [(Fn [] Nil) (Fn [] a)] a)` |
| Macro helper annotations (`derive`, `$`/`$!`) | `core/macros.sr`, `core/cmd/macros.sr` | `Expr` / `(List Expr)` |

---

## Core Design Decisions

### 1. Delete `Any` completely (user-facing and compiler-internal)
- Remove `"Any"` from both `ast.NewEnvironment()` and `typechecker.NewTypeEnv()`.
- Delete `ast/any.go` (`AnyType`), `ast.AAnyType`, `"any": "Any"` in `ast/generics.go`, and all `AnyType` special-case branches in `ast/`, `typechecker/`, and `evaluator/`.
- **Two `match` edge cases that previously fell back to `AAnyType`:**
  1. Matching a bare generic type `(Box b)` against an open existential protocol (`p : Printable`) where `Box`'s type argument cannot be inferred from `Printable` → static `TypeError`; write concrete `((Box Int) b)` or wildcard `(Box _)`. *(Matching `(Box b)` against `(Union Int (Box Str))` still infers `b : (Box Str)`.)*
  2. Binding a payload variable against an unconstrained wildcard enum (e.g. `(Some x)` on bare `None : (Option _)`, or `(Error e)` on bare `(Ok 1) : (Result Int _)`) → static `TypeError`; use `(Some _)` / `(Error _)` or annotate the target type.
- Keeping `ast.AnyType` completely deleted guarantees `Any` can never leak into typechecker diagnostics.

### 2. Remove the runtime `eval` special form
- Remove `"eval"` from `ast.SpecialForms` (`ast/special_forms.go`) and the three synchronized switches (`evaluator/eval.go`, `typechecker/checker.go`, `evaluator/macro_expand.go`).
- **`defmacro` is unaffected:** Phase 1 macro expansion calls Go's internal `evalRuntime` directly (`evaluator/macro_expand.go`); no macro in `core/` invokes the `eval` special form.
- **`core/parser/parse` stays:** parsing `sero` source into `(Result (List Expr) Str)` remains available for linters, formatters, and macro/AST tooling without forcing compiled binaries to embed an interpreter.

### 3. Built-in `ToStr` protocol & drop variadic `str`
- Add built-in **`protocol ToStr [a]`** to the prelude (mirroring `Eq` in `ast/eq.go` and `evaluator/eq.go`):
  ```lisp
  protocol ToStr [a]
      anno to_str [a] Str
  ```
- **Naming consistency:** Matches `sero`'s `Str` type and conversion messages (`List.to_vec`, `Vec.to_list`, planned `Vec.to_array`). Everyday calls use dot syntax (`x.to_str`); passing as a higher-order callback or disambiguating uses `ToStr.to_str` (matching `Empty.empty?`).
- **Built-in Go-backed impls:**
  - Primitives: `Int`, `Str` (identity / unquoted so `format "hi {}" "world"` produces `"hi world"`), `Bool`, `Nil`, `Symbol`, `Keyword`.
  - Parameterized containers & prelude enums: `(List a) where (ToStr a)`, `(Vec a) where (ToStr a)`, `(Option a) where (ToStr a)`, `(Result t e) where (ToStr t) (ToStr e)`.
  - Unnamed `Struct` (formatting fields via `ToStr.to_str`), `Expr`, and untagged unions whose variants satisfy `ToStr`.
- **`derive [ToStr]`:** Extend `derive` in `core/macros.sr` so nominal `struct`, `type`, and `enum` (concrete and parameterized, with automatic `where (ToStr a)` constraints) opt in with `derive [Eq ToStr]` or `derive [ToStr]`.
  - For nominal `struct`, `derive` iterates over the compile-time AST `{:field Type ...}` via `.entries` and emits static field-access code (`(u :name).to_str`), requiring zero runtime reflection.
- **Drop variadic `str`:** Remove `str : (Fn [..Any] Str)` from `evaluator/builtin.go`. Update `$` / `$!` in `core/cmd/macros.sr` to interpolate `~expr` via `to_str` (static dispatch, no `Any`).

### 4. Pure `format` macro (`core`) & new `core/io` module
- **`format` macro in `core` (auto-imported in REPL, no `!` suffix):**
  - Follows `sero`'s macro naming convention (none of `cond`, `->`, `derive`, `eq`, `scope`, `spawn` use `!`).
  - Supports `{}` positional placeholders and `{{` / `}}` literal brace escapes.
  - Parses the format-string literal at **Phase 1 (macro expansion)**, statically checking that the placeholder count matches the argument count, and expands directly to static `(arg.to_str)` calls + `concat`:
    ```lisp
    format "user {} has {} items" name count
    ; expands to:
    (concat "user " (name.to_str) " has " (count.to_str) " items")
    ```
  - Performance: static dispatch per concrete type, zero existential boxing, zero variadic slice allocation, zero runtime format-string parsing.
- **New `core/io` module (plain `[Str] Nil` functions):**
  - `print : (Fn [Str] Nil)`
  - `println : (Fn [Str] Nil)`
  - `eprint : (Fn [Str] Nil)`
  - `eprintln : (Fn [Str] Nil)`
  - No `println!` / `eprintln!` macro duplicates — keep the API minimal and composable (`io/println (format "count: {}" n)`, `lines.each io/println`).
  - Remove global `print` / `println` from `evaluator/builtin.go` and move `eprint` / `eprintln` out of `core/os`, leaving `core/os` strictly for process/environment controls (`args`, `env`, `exit`) and making `core/io` the home for future `Reader`/`Writer` streams.

### 5. `core/testing` assertions without `str` or reflection
- `eq_at` / `neq_at`: require **`where (Eq a) (ToStr a)`** (same pattern as Rust's `assert_eq!` requiring `PartialEq + Debug`) and format failures with `format`.
- `is_none_at`: remains unconstrained **`[(Option a) Int Int] Check`**, reporting `"expected None, got Some"` on failure.
  - Necessary so wildcard calls like `is_none None` and `is_none (List.first '())` (where `a` is `_`) and non-`ToStr` payloads like `(Option (Chan Int))` or `(Option (Fn [] Nil))` continue to typecheck cleanly.
- Add `ToStr` impls (via `derive [Eq ToStr]` or built-in impls) to stdlib value types asserted in tests (`core/testing`, `core/cmd`, `core/cli`, `core/conc` error enums).

### 6. Bare `Struct` = `Expr`-valued unnamed struct
- Today, bare `List` means `(List Expr)` and bare `Vec` means `(Vec Expr)`, so `(List User)` cannot silently widen into `Expr`. Bare `Struct` (`AAnyStructType`) currently skips checking field types against `Expr`, creating a soundness hole where `{:u (User ...)}` can leak a nominal `User` into `Expr`.
- Tightening bare `Struct` to mean **"unnamed struct whose field values are `Expr`"** resolves both `Any` and that soundness hole in one step:
  - `IsAssignableTo(concreteStruct, AAnyStructType)` requires every field type to be assignable to `Expr`.
  - `Struct.entries : (Fn [Struct] (List [Keyword Expr]))`.
  - `(Struct pairs)` accepts `Struct` or `(List [Keyword Expr])`.
  - Struct destructuring `{:k v}` against bare `Struct` in `match` binds `v : Expr`.
  - `Struct.count` and `Empty.empty?` continue to work on any unnamed `{...}` struct.
  - Nominal `struct`s (`struct User ...`) never inherit `.entries`, keeping compiled domain structs unboxed and reflection-free.

### 7. Remaining builtin & stdlib cleanups
- **`source_loc`:** narrow `(Fn [Any] {:line Int :col Int})` → **`(Fn [Expr] {:line Int :col Int})`** so compiled runtime values never need to retain source tokens.
- **`core/conc/with_finally`:** narrow `(Fn [(Fn [] Any) (Fn [] a)] a)` → **`(Fn [(Fn [] Nil) (Fn [] a)] a)`**, matching `List.each`, `Vec.each`, and strict 1-armed `if` so fallible cleanups (e.g. `ch.send`, future `file.flush`) cannot have their `Result` silently discarded.
- **`core/macros.sr` & `core/cmd/macros.sr`:** replace remaining `Any` annotations with `Expr` / `(List Expr)`.

---

## Surface Examples

```lisp
import core [format derive]
import core/io [println eprintln]

derive [Eq ToStr]
    struct User {:name Str :age Int}

let u (User {:name "alice" :age 30})
println (format "hello {}, age {}" (u :name) (u :age))
println (u.to_str)

; First-class callback & higher-order function usage:
let labels ([1 2 3].map ToStr.to_str)
labels.each println

; Error output via core/io:
eprintln (format "failed to load user {}" u)
```

---

## How Future JSON & Dynamic Data Work Without `Any`

Once `(Map K V)` and `Float` are implemented, `core/json` will follow the Rust/Elm pattern with zero `Any`:

1. **Dynamic / arbitrary JSON (closed ADT with exhaustive `match`):**
   ```lisp
   derive [Eq ToStr]
       enum Json
           JsonNull
           JsonBool Bool
           JsonInt Int
           JsonFloat Float
           JsonStr Str
           JsonArray (Vec Json)
           JsonObject (Map Str Json)

   ; parse : (Fn [Str] (Result Json ParseError))
   ```
2. **Typed domain decoding (known schemas):**
   Composable `Decoder a` combinators (Elm-style) and/or `derive [FromJson ToJson]` macros (Rust `serde`-style) producing `(Result User DecodeError)` directly at the parsing boundary.

---

## Staged Implementation Plan

Each phase is self-contained and keeps `lake check` (`gofmt` + `go vet` + `go test ./...` + `sero test`) green:

1. **Phase 1 — `ToStr` protocol, `derive [ToStr]`, and `format` macro:**
   - Add `ast/tostr.go` and `evaluator/tostr.go` (mirroring `ast/eq.go` + `evaluator/eq.go`), register in `LoadBuiltins` and `typechecker.NewTypeEnv()`.
   - Extend `derive` in `core/macros.sr` with `ToStr` support for `struct`, `type`, and `enum` (concrete & generic).
   - Add pure-`sero` `format` macro to `core/macros.sr` (and add `"format"` to REPL auto-imports in `repl/repl.go`).
   - Add Go unit tests (`typechecker/tostr_test.go`, `evaluator/eval_tostr_test.go`) and self-hosted tests (`core/macros_test.sr`).

2. **Phase 2 — New `core/io` module:**
   - Add `evaluator/io.go` (native module preloader for `core/io` with `__io_print`, `__io_println`, `__io_eprint`, `__io_eprintln` taking `[Str] Nil`) and `core/io/io.sr` (+ `core/io/io_test.sr`).
   - Update `core/os/os.sr` and `evaluator/os.go` to remove `eprint`/`eprintln`, and remove global `print`/`println` from `evaluator/builtin.go`.
   - Update callers in `core/testing/testing.sr`, `tasks.x`, tests, and docs.

3. **Phase 3 — Migrate stdlib off `str` and drop variadic `str`:**
   - Update `core/testing/testing.sr` (`eq_at`/`neq_at` → `where (Eq a) (ToStr a)`, `is_none_at` → `"expected None, got Some"`).
   - Add `ToStr` impls / `derive [Eq ToStr]` to stdlib structs/enums (`core/testing`, `core/cmd`, `core/cli`, `core/conc`).
   - Update `core/cmd/macros.sr` (`$`/`$!`) to interpolate via `to_str`, and migrate `core/*_test.sr` & Go tests from `str` to `.to_str` / `format`.
   - Remove `str` from `evaluator/builtin.go` and `typechecker/checker_test.go`.

4. **Phase 4 — Tighten `Struct`, `source_loc`, `with_finally`, and macro annotations:**
   - Tighten `AAnyStructType` assignability in `ast/type_assign.go` (fields must be assignable to `Expr`), change `Struct.entries` & `(Struct pairs)` & `match` on bare `Struct` from `Any` to `Expr`.
   - Narrow `source_loc` to `(Fn [Expr] {:line Int :col Int})`.
   - Narrow `with_finally` in `evaluator/conc_preload.go` (and `typechecker/conc_test.go`, `evaluator/eval_conc_test.go`, `core/conc/`) to `(Fn [(Fn [] Nil) (Fn [] a)] a)`.
   - Replace `Any` with `Expr` / `(List Expr)` in `core/macros.sr` and `core/cmd/macros.sr`.

5. **Phase 5 — Remove runtime `eval` special form:**
   - Remove `"eval"` from `ast/special_forms.go`, `typechecker/checker.go`, `evaluator/eval.go`, and `evaluator/macro_expand.go`.
   - Update `core/parser/parser_test.sr`, `evaluator/eval_parse_test.go`, and `typechecker/alias_nominal_test.go`.

6. **Phase 6 — Delete `Any` and `ast.AnyType` completely:**
   - Delete `ast/any.go` and remove `AAnyType` from `ast/`, `typechecker/`, and `evaluator/` (including rejecting unbound generic `match` patterns on existential protocols and wildcard enum payload bindings with clear `TypeError`s).
   - Update `doc.go` file maps, `docs/lang/*.md`, `docs/design/decisions.md`, `docs/design/concurrency.md`, `readme.md`, and `AGENTS.md`.
   - Run full `lake check` and verify zero remaining references to `AnyType` / `AAnyType`.
