# `lm` Design Decisions & Rationale

Core architectural decisions, trade-offs, and open TODOs behind `lm`. Read this before proposing fundamental changes to the lexer, parser, macro expander, typechecker, or evaluator.

---

## Philosophy & Language Principles

- **Take baby steps first:** Lisp and Smalltalk went through several versions before arriving at their final designs.
- **No OOP:** Records are structs; behavior attaches via `impl` / `protocol` messages, never inheritance.
- **Indentation = lists:** Every increase in indent level (4 spaces) opens a nested list.
- **AST is the runtime value:** The AST is lists, symbols, and values — there is no separate object layer, keeping the evaluator simple and making macros operate directly on plain AST lists.
- **Eval vs. Apply:** `eval` takes care of special forms; `apply` takes care of function/message/constructor calls.
- **Static typing inspired by Elm:** Follow Elm for type design (`Union`, `alias`, parameterized `type`, rank-1 erased generics).
- **Eval enables macros:** `eval` exists so macros can execute Lisp code at expansion time.

---

## 3-Phase Execution Pipeline

1. **Phase 1 — Macro expansion (`evaluator/macro_expand.go`):** `defmacro` runs dynamically via `eval` to expand AST forms into core forms.
2. **Phase 2 — Static type checking (`typechecker/`):** A separate static evaluator maps bindings to static types and validates `anno`, `defn` bodies/returns, `protocol`/`impl`, `if` branches, `match`, struct fields, and calls before runtime without side effects.
3. **Phase 3 — Lean runtime evaluation (`evaluator/`):** Maps variables to values in a single unified `Environment.store` with no per-call type validation on plain functions.

---

## Functions & Signatures

- **Explicit annotations (`anno` + `defn`):**
  ```lisp
  anno add [Int Int] Int
  defn add [x y]
      + x y
  ```
- **Single-definition, fixed-arity `defn`:** No multi-arity functions, no `MultiFn`, no positional default arguments.
  - **Why:** Keeps `Environment.store`, `anno` signatures, higher-order functions, and future deep destructuring simple and unambiguous.
  - Trailing variadic `[..xs]` is supported.
  - For optional values, use `Maybe` (`Union Nil t`) or an options `struct`.

---

## Polymorphism: `protocol`, `impl`, and Generics

- **Strict nominal dispatch (Option P1):** `type UserId Int` creates a distinct concrete type (not an alias) and does **not** inherit `Int`'s protocol impls — it must opt in explicitly via `impl Proto UserId`.
- **No automatic wrap/unwrap coercion for nominal `type` wrappers (`type MyInt Int`):** Explicit construction (`MyInt ...`) and extraction (`unwrap` / `match`) preserve nominal safety (preventing `Int`/`YourInt` leaks, keeping `Ok`/`Err`/`Result` and validated types sound, and keeping Phase 2 a pure checker without hidden AST rewrites).
- **Existential 1-parameter protocols:** A 1-parameter protocol can also be used directly as an existential type in `anno` and `match` (single-dispatch methods only; multi-position methods like `combine [a a] a` require a constrained generic with `where`).
- **Elm-style capitalization (enforced):** Capitalized (`A-Z`) for types and protocols; lowercase (`a-z`) for type variables and `match` catch-all bindings.
- **Rank-1 erased generics with `where`:** Generic functions use lowercase type variables in `anno` with optional `where` protocol constraints, erased after Phase 2 with zero runtime overhead:
  ```lisp
  anno double [a] a
      where (Combinable a)
  ```
- **Super-constraints & method-level generics:** `protocol` supports super-constraints (`where (Eq a)`) and method-level generic type variables.
- **Blanket / generic `impl` with coherence:** Parameterized impls (e.g. `impl Printable (List a)` with `where (Printable a)`) are checked under strict non-overlap coherence.
- **Built-in `Eq` protocol & `=`:**
  - `protocol Eq [a]` with `anno = [a a] Bool`, plus constrained variadic top-level `= : (Fn [a a ..a] Bool where (Eq a))`.
  - Go-backed built-in impls for `Int`, `Str`, `Bool`, `Nil`, `Symbol`, `Keyword`, `(List a) where (Eq a)`, `(Vec a) where (Eq a)`, and unnamed `Struct` (checking field-level `Eq`), plus `Ok`/`Err` impls in `core/types.x`.
  - Untagged unions (`Maybe`, `Result`, `(Union ...)`, recursive unions) and `Expr` satisfy `Eq` when every variant satisfies `Eq` (returning `false` at runtime when active variants differ).
  - Nominal `struct`/`type` opt in explicitly via `impl Eq MyType`; containers (`List`, `Vec`, unnamed `Struct`, `Ok`, `Err`) dispatch element/field-wise through `Eq.=`.

---

## Type System & Data Modeling

- **Unified `type`:** Handles both concrete (`type UserId Int`) and parameterized (`type Ok [t] t`) nominal wrappers (`typefn` was removed). Transparent aliases use `alias` (e.g. `alias Maybe [t] (Union Nil t)`).
- **Why no OCaml-style enums or `enum [:int Int] [:str Str]`:**
  - Vector-tagged syntax (`enum [:int Int] [:str Str]`) collides with plain vectors: the compiler could not differentiate a normal vector `[:int 1]` from enum initialization `[:int 1]`.
  - Tagged OCaml-like enums would require changing the AST and runtime objects into enum wrappers as well, complicating macros (e.g., how would macros return lists wrapped in enums, and how would `car`/`cdr` work on them? How do we return early when types don't match?).
- **Untagged `Union` types:** Store minimal runtime type info on nodes and work cleanly with plain lists and macros:
  ```lisp
  alias Result [e t]
      Union (Err e) (Ok t)

  alias Maybe [t]
      Union Nil t

  ; Built-in Expr union:
  ; Union Nil Int Str Bool Symbol Keyword (List Expr) (Vec Expr) Struct
  ```
- **Keyword-keyed structs vs. dot-selector messages:**
  Records use `:keyword` field access (with Go-like zero-value defaults on construction), cleanly separated from dot-selector messages (`x.msg`):
  ```lisp
  struct User {:name Str :age Int}
  let user (User {:name "alice" :age 30})
  user :name          ; get -> "alice"
  user :name "alicia" ; set -> mutates field in place and returns struct
  ```

---

## Syntax & Formatting

- **Leading `,` for line continuation & grouping** (chosen over `\`, which has trailing-whitespace pitfalls and sits at the wrong margin):
  - Outside delimiters, a leading `,` swallows preceding whitespace/newlines/indent to continue the previous logical line (lenient indentation for free alignment).
  - Mid-line `,` is whitespace (trailing `,` does not continue).
  - `,` directly between two digits groups digits (`1,000,000` → `1000000`, `[1,2,3]` → `[123]`).
  ```lisp
  [ 1 2
  , 3 4
  ]

  {:name Str
  ,:location {:postcode Int
             ,:suburb Str
             }
  }

  type Atom
      Union Int
                 , Str
                 , Bool
                 , Keyword
  ```
- **`;` line comments:** Everything after `;` (outside strings) until end of line is a comment.
  - Closing delimiters inside a comment are ignored too, so `(+ 1 2 ; add)` is a syntax error.
  - Comment-only lines behave like blank lines (no indent change).

---

## Modules & Naming

- **Directory-based modules:** Resolved starting from the project root (directory containing `main.go`), e.g. `core` or `core/int`.
  - `import module/path`
  - `import module/path alias`
  - `import module/path [add sub]`
- **Naming conventions:** `snake_case` for variables and functions; `Capitalized` for types and protocols.

---

## Planned / Open TODOs

- **Opt-in operator/numeric protocols** (e.g. `Add` / `Num`) + stdlib `derive` macros for nominal `type` wrappers (so wrappers like `MyInt` can opt in to operations cleanly without inheriting methods automatically or leaking ops onto types like `UserId` / `Err`).
- **Typed core stdlib modules** (`core/list`, `core/vec`, `core/maybe`, `core/result` with `map`, `filter`, `reduce`, `unwrap_or`) and arithmetic/comparison/boolean builtins.
- **CLI `.x` file runner** (and Go transpilation backend).
- **`match` exhaustiveness checking** on `Union` types (builds on residual union narrowing in `typechecker/match.go`).
- **Deep destructuring** in `defn`, `let`, and `match`.
- **`nil` / empty list / falsy semantics:** explore `nil == ()`, `(car nil) -> nil`, `(cdr nil) -> ()`.
- **Identity vs. structural equality:** `is?` (same reference) alongside structural `=` (and future float/char/hashmap/set data types).
- **`format` / `printf`** string formatting.
- **Runtime `Map` literals and operations** (`Map` is currently type-only).

---

## References

- [Algebraic structures — what I wish someone had explained about functional programming](https://jrsinclair.com/articles/2019/algebraic-structures-what-i-wish-someone-had-explained-about-functional-programming/)
