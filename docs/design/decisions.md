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
- **Immutable by default:** Bindings and values do not mutate in place; updates return new values. Intentional shared mutable state belongs in an explicit container (e.g. `Atom`/`Ref`).
- **Eval enables macros:** `eval` exists so macros can execute Lisp code at expansion time.
- **Core & stdlib implementation principles:**
  - **Use `?` for predicate checks** in Lisp style (e.g. `empty?`).
  - **Prefer defining messages/functions in `lm` itself (`core/*.x`)** whenever there is no runtime performance penalty (e.g. `empty?` implemented as `= (v.len) 0` in `core/vec.x` rather than in Go).
  - **Keep the core minimal — ask "do we need it right now?":** Removing a message, function, or feature later is far harder than adding it later.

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
- **Single-definition, fixed-arity `defn`, uniform parameter destructuring, & one-shape binding forms:** No multi-arity functions, no `MultiFn`, no positional default arguments, and no inline parameter type annotations in `defn`, `msg`, or `fn` (Elm-style: types come from `anno` or bidirectional inference, including IIFEs/`->`/`->>` and struct/vector/list literals). Every binding site (`let`, `local`, `match`, `defn`, `msg`, `fn`) shares one uniform pattern syntax (`_`, `{:k pat}`, `[a b]`, `(Type pat)`). Each binding/sequencing form keeps one canonical AST shape: `do` is strictly unscoped sequencing (so macros can emit multiple top-level definitions), `let pat expr` is flat irrefutable binding in the current scope, and `local [pat expr ...] body...` is scoped sequential multi-binding in a fresh child frame.
  - **Why:** Keeps `Environment.store`, `anno` signatures, higher-order functions, and future deep destructuring simple and unambiguous.
  - Trailing variadic `[..xs]` is supported.
  - For optional values, use `Maybe` (`Union Nil t`) or an options `struct`.

---

## Polymorphism: `protocol`, `impl`, and Generics

- **Strict nominal dispatch (Option P1):** `type UserId Int` creates a distinct concrete type (not an alias) and does **not** inherit `Int`'s protocol impls — it must opt in explicitly via `impl Proto UserId`.
- **No automatic wrap/unwrap coercion for nominal `type` / `struct`:** Explicit construction (`MyInt ...`, `User {...}`) and extraction (`unwrap` / destructuring / `match`) preserve nominal safety (preventing `Int`/`YourInt` leaks, keeping `Err`/`Result` and validated types sound, and keeping Phase 2 a pure checker without hidden AST rewrites). `(unwrap x)` works uniformly on both nominal `type` wrappers and nominal `struct` records (returning the underlying immutable unnamed struct in O(1)).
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
  - Go-backed built-in impls for `Int`, `Str`, `Bool`, `Nil`, `Symbol`, `Keyword`, `(List a) where (Eq a)`, `(Vec a) where (Eq a)`, and unnamed `Struct` (checking field-level `Eq`), plus `Err` impl in `core/types.x`.
  - Untagged unions (`Maybe`, `Result`, `(Union ...)`, recursive unions) and `Expr` satisfy `Eq` when every variant satisfies `Eq` (returning `false` at runtime when active variants differ).
  - Nominal `struct`/`type` opt in explicitly via `impl Eq MyType`; containers (`List`, `Vec`, unnamed `Struct`, `Err`) dispatch element/field-wise through `Eq.=`.

---

## Type System & Data Modeling

- **Unified `type`:** Handles both concrete (`type UserId Int`) and parameterized (`type Err [e] e`) nominal wrappers (`typefn` was removed). Transparent aliases use `alias` (e.g. `alias Maybe [t] (Union Nil t)`, `alias Result [e t] (Union (Err e) t)`).
- **Why no OCaml-style enums or `enum [:int Int] [:str Str]`:**
  - Vector-tagged syntax (`enum [:int Int] [:str Str]`) collides with plain vectors: the compiler could not differentiate a normal vector `[:int 1]` from enum initialization `[:int 1]`.
  - Tagged OCaml-like enums would require changing the AST and runtime objects into enum wrappers as well, complicating macros (e.g., how would macros return lists wrapped in enums, and how would `car`/`cdr` work on them? How do we return early when types don't match?).
- **Untagged `Union` types (lean `Maybe` & `Result`):** Store minimal runtime type info on nodes and work cleanly with plain lists and macros. Both `Maybe` and `Result` keep the happy path unwrapped (`t` directly), using `Nil` and covariant nominal `Err` respectively as the failure markers:
  ```lisp
  alias Result [e t]
      Union (Err e) t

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
  user :name "alicia" ; set -> returns an updated shallow copy without mutating user
  ```
- **Collections (`List`, `Vec`, and planned fixed-size `Array`):**
  - **`(List T)`** handles Lisp S-expressions, macros, and head/tail recursion (`car`, `cdr`, `cons`, `append`).
  - **`(Vec T)` / `[...]`** is `lm`'s dynamically sized, immutable, O(1)-indexed collection with core primitives (`len`, `get`, `set`, `push`) and `Empty.empty?` in `core/vec.x` (keeping immutable value semantics so `Vec` avoids Go's mutable shared-backing-array slice aliasing bugs while remaining ready for future COW/FBIP optimization).
  - **Planned fixed-size `(Array T N)`:** When fixed-size arrays are added (e.g. for buffers, matrices, and Go `[N]T` codegen), they will use `(Array T N)` (element type first, compile-time non-negative integer literal `N` or size variable `n` second, e.g. `(Array Int 3)`, `(Array a n)`):
    - Fixed-size arrays are strictly non-growable (`get`, `set`, `len`), zero-initialized to `N` zero-filled elements, and do not guard recursive `struct`/`type` cycles when `N > 0`.
    - `Vec` will provide a `.to_array` message (e.g. `[1 2 3].to_array`) to convert a `Vec` into a fixed-size `Array` once `Array` is supported.

---

## Mutability, Value Semantics & Performance

- **Decision — Immutable by default:** `lm` adopts Elm/Clojure-style immutable value semantics. Bindings (`let`), strings, lists (`cons`, `cdr`, `append`), vectors (`push`, `set`), and struct field updates (`user :name "alicia"`, shallow copy-on-update) are all immutable.
- **Why immutable by default fits `lm`:**
  - **AST-as-value & macro safety:** Because quoted AST nodes are runtime values, immutability guarantees user code can never accidentally corrupt quoted code.
  - **Type system simplicity & soundness:** Eliminates mutable-container variance bugs and aliasing hazards without needing borrow checking, lifetimes, or `mut`/`readonly` qualifiers.
  - **Concurrency & `Eq`:** Immutable values are automatically race-free across goroutines/threads and keep structural equality (`Eq`), future map keys, and REPL inspection predictable.
  - **Syntax alignment:** `user :name "alicia"` and `->` pipelines already return the updated struct, so copy-on-update keeps chaining identical while removing aliasing surprises.
- **Design models evaluated:**

  | Model | Examples | Mental model | Update cost | Concurrency safety | Language complexity |
  |---|---|---|---|---|---|
  | **Mutable by default** | Go, Python, JS | Watch for aliasing | O(1) in place | Convention + race detector | Low |
  | **Immutable + copy / persistent** | Elm, Clojure | Values never change | O(fields) / O(log₃₂ n) | Race-free by default | Low |
  | **Exclusive mutability (ownership)** | Rust | Aliasing XOR mutability (`&T` / `&mut T`) | O(1) in place, no GC | Compile-time proof | Very high (fights Lisp closures/macros) |
  | **Immutable + COW / FBIP** | Swift, Roc, Koka, Lean | Values never change | O(1) when unshared (`rc == 1`) | Race-free by default (atomic `rc`) | Low for users; refcounted runtime |

  - **Copy-on-Write (COW) / Functional-But-In-Place (FBIP):** Preserves 100% immutable user-facing semantics while checking reference count at update time: when `rc == 1` (unshared, e.g. single-threaded pipelines/loops with last-use ownership transfer), the runtime mutates in place with zero allocation; when `rc > 1` (shared locally or across threads), it clones before writing so other holders never observe mutation. Because the user-facing semantics match Elm/Clojure identically, COW/FBIP can be adopted later in a refcounted VM or native backend without changing `.x` code.
- **Go host & staged performance strategy:**
  - Go uses a non-generational, non-moving GC (relying on escape analysis rather than a generational nursery like HotSpot), so heavy short-lived heap churn from persistent trees (HAMT/RRB) in a Go tree-walker adds unnecessary GC pressure early on.
  - Because Phase 1 finishes macros and Phase 2 proves static types, Phase 3 can evolve independently without breaking `.x` semantics:
    1. **Near term:** Shallow copy-on-update for `Struct` (O(fields), cheap for records), nested update macros (`assoc-in` / `update`), tail-call optimization (TCO), and an explicit `Atom`/`Ref` escape hatch for intentional shared state.
    2. **Medium term (faster interpreter/VM):** Replace `map[string]Node` frames and map-backed structs with indexed local/field slots, compact unboxed `Value` representation, or a typed bytecode VM (capable of beating tree-walking Clojure interpreters like Babashka/SCI while keeping ~ms startup and low RAM).
    3. **Long term (compiled backend):** Compile post-Phase-2 typed AST to Go (value-copy Go structs + stack escape analysis) or native code (with COW/FBIP), matching Go's performance and memory footprint while keeping the interpreter for REPL/macros/`eval`.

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

- **Immutable update ergonomics & state:** Add nested update macros (`assoc-in` / `update`), tail-call optimization (TCO) for recursive loops, and an explicit `Atom`/`Ref` container for intentional shared mutable state (shallow copy-on-update for `user :field val` is implemented).
- **Opt-in operator/numeric protocols** (e.g. `Add` / `Num`) + expanding `derive` in `core/macros.x` beyond `Eq` (`derive [Eq]` is implemented for concrete & parameterized `struct`/`type` via `(= (unwrap a) (unwrap b))`).
- **Typed core stdlib modules** (`core/list`, additional `core/vec` helpers, `core/maybe`, `core/result` with `map`, `filter`, `reduce`, `unwrap_or` — keeping additions minimal until needed) and arithmetic/comparison/boolean builtins.
- **Fixed-size `(Array T N)` type & `Vec.to_array` conversion** (see Collections design above).
- **Go transpilation backend** (`lm run <file.x> [args...]` CLI `.x` file execution is implemented in `runner/`).
- **`match` exhaustiveness checking** on `Union` types (builds on residual union narrowing in `typechecker/match.go`).
- **`nil` / empty list / falsy semantics:** explore `nil == ()`, `(car nil) -> nil`, `(cdr nil) -> ()`.
- **Identity vs. structural equality:** `is?` (same reference) alongside structural `=` (and future float/char/hashmap/set data types).
- **`format` / `printf`** string formatting.
- **Runtime `Map` literals and operations** (`Map` is currently type-only).

---

## References

- [Algebraic structures — what I wish someone had explained about functional programming](https://jrsinclair.com/articles/2019/algebraic-structures-what-i-wish-someone-had-explained-about-functional-programming/)
