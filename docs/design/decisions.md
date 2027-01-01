# Sero Design Decisions & Rationale

Core architectural decisions, trade-offs, and open TODOs behind Sero (`sero`, `.sr` source files, `.xdn` Expressive Data Notation). Read this before proposing fundamental changes to the lexer, parser, macro expander, typechecker, or evaluator.

---

## Philosophy & Language Principles

- **Take baby steps first:** Lisp and Smalltalk went through several versions before arriving at their final designs.
- **No OOP (no classes or inheritance):** Records are structs; methods and protocol methods attach via `impl` / `protocol` using `defn` (no `msg` keyword, no inheritance). Under the hood, all methods are plain first-class functions (`Fn`).
- **Indentation = lists:** Every increase in indent level (4 spaces) opens a nested list.
- **AST is the runtime value:** The AST is lists, symbols, and values — there is no separate object layer, keeping the evaluator simple and making macros operate directly on plain AST lists.
- **Eval vs. Apply:** `eval` takes care of special forms; `apply` takes care of function/method/protocol-method/constructor calls.
- **Static typing inspired by Elm:** Follow Elm for type design (`enum`, `Union`, `alias`, parameterized `type`, rank-1 erased generics).
- **Immutable by default:** Bindings and values do not mutate in place; updates return new values. Intentional shared mutable state belongs in an explicit container (e.g. `Atom`/`Ref`).
- **Internal evaluator enables macros:** Phase 1 macro expansion invokes Go's internal `evalRuntime` to execute statically checked, lowered `defmacro` bodies at expansion time; there is no runtime `eval` special form in user code, so compiled binaries never need to embed an interpreter.
- **Core & stdlib implementation principles:**
  - **Use `?` for predicate checks** in Lisp style (e.g. `empty?`).
  - **Prefer defining methods and protocol methods in `sero` itself (`core/*.sr`)** whenever there is no runtime performance penalty (e.g. `empty?` implemented as `(v.count).= 0` in `core/vec.sr` rather than in Go).
  - **Keep the core minimal — ask "do we need it right now?":** Removing a method, function, or feature later is far harder than adding it later.

---

## 3-Phase Execution Pipeline

1. **Phase 1 — Macro expansion (`evaluator/macro_expand.go`):** `defmacro` bodies are macro-expanded once at definition time, statically checked and lowered over `Expr` / `(List Expr) -> Expr` or `(Result Expr (Vec MacroError))` (supporting single or multiple span-targeted diagnostics via prelude `struct MacroError {:msg Str :at Expr}`), and executed via internal `evalRuntime` to expand macro calls into core forms.
2. **Phase 2 — Static type checking & AST lowering (`typechecker/`):** A separate static evaluator maps bindings to static types, validates `anno`, `defn`/`defmacro` bodies/returns, `protocol`/`impl`, `if` branches, `match`, struct fields, and calls without side effects, and lowers dot selectors (`3.+ 2`, `Int.+ 3 2`, `Map.from [...]`, `u.greet "hi"`, `Printable.show x`, bare-indented `xs.count`) and immutable module exports (`mod/fn`) via single-pass copy-on-write into uniform `*ast.ResolvedRef` / `*ast.PartialExpr` nodes.
3. **Phase 3 — Lean runtime evaluation (`evaluator/`):** Evaluates the lowered AST in a single unified `Environment.store` with no per-call type validation, no runtime `.` dispatch, and no runtime macro expansion.

---

## Functions & Signatures

- **Canonical callable terminology:** Sero uses familiar, developer-friendly names across docs and compiler diagnostics (while keeping zero classes/inheritance — under the hood all methods are first-class `Fn`s):
  - **function** (or *free function* when contrasting): standalone `defn` or anonymous `fn`
  - **method**: `impl Type` `defn` taking `Type` at argument 0 (`u.greet "hi"` or `User.greet u "hi"`)
  - **static method**: `impl Type` `defn` without a `Type` receiver at argument 0 (`User.new ...`, `Map.empty`, `((Map Str Int).empty)`)
  - **protocol method** (+ *default method*): `protocol` / `impl Proto Type` `defn` taking the protocol type parameter at argument 0 (`x.to_str`, `a.= b`, `Eq.=`)
  - **static protocol method**: `protocol` / `impl Proto Type` `defn` without the protocol type parameter in its arguments (`User.from_json j`, `((Map Str Int).from_json j)`, `a.zero` under `where`)
- **Explicit annotations (`anno` + `defn`):**
  ```lisp
  anno add [Int Int] Int
  defn add [x y]
      x.+ y
  ```
- **Single-definition, fixed-arity `defn`, uniform parameter destructuring, & one-shape binding forms:** No multi-arity functions, no `MultiFn`, no positional default arguments, and no inline parameter type annotations in `defn` (top-level or inside `impl`) or `fn` (Elm-style: types come from `anno` or bidirectional inference, including IIFEs/`->`/`->>` and struct/vector/list literals). Every binding site (`def`, `let`, `match`, `defn`, `fn`) shares one uniform pattern syntax (`_`, `{:k pat}`, `[a b]`, `(Type pat)`). Each binding/sequencing form keeps one canonical AST shape: `do` is strictly unscoped sequencing (so macros can emit multiple top-level definitions), `def pat expr` is flat lexical irrefutable binding in the current scope (Janet/Scheme style: exports at module top level, stays strictly lexical inside functions/blocks like nested `defn`, returns the bound value, accepts `;;` doc comments, stays type-inferred without `anno`), and `let [pat expr ...] body...` is scoped sequential multi-binding in a single fresh child frame (allows outer shadowing, rejects duplicate names within the same vector, mirrors `try [pat expr ...] body...`).
  - **Why:** Keeps `Environment.store`, `anno` signatures, higher-order functions, and future deep destructuring simple and unambiguous.
  - Trailing variadic `[..xs]` is supported.
  - For optional values, use the prelude `Option` enum (`None` / `(Some a)`) or an options `struct`.

---

## Polymorphism: `protocol`, `impl`, and Generics

- **Strict nominal dispatch (Option P1):** `type UserId Int` creates a distinct concrete type (not an alias) and does **not** inherit `Int`'s protocol impls — it must opt in explicitly via `impl Proto UserId`.
- **No automatic wrap/unwrap coercion for nominal `type` / `struct`:** Explicit construction (`MyInt ...`, `User {...}`) and extraction (`unwrap` / destructuring / `match`) preserve nominal safety (preventing `Int`/`YourInt` leaks, keeping `Error`/`Result` and validated types sound, and keeping Phase 2 a pure checker without hidden AST rewrites). `(unwrap x)` works uniformly on both nominal `type` wrappers and nominal `struct` records (returning the underlying immutable unnamed struct in O(1)).
- **Existential 1-parameter protocols:** A 1-parameter protocol can also be used directly as an existential type in `anno` and `match` (single-dispatch methods only; multi-position methods like `combine [a a] a` require a constrained generic with `where`). Like `enum`, existential protocol fields have no implicit zero value and must be explicitly initialized.
- **Elm-style capitalization (enforced):** Capitalized (`A-Z`) for types and protocols; lowercase (`a-z`) for type variables and `match` catch-all bindings.
- **Rank-1 erased generics with `where`:** Generic functions use lowercase type variables in `anno` with optional `where` protocol constraints, erased after Phase 2 with zero runtime overhead:
  ```lisp
  anno double [a] a
      where (Combinable a)
  ```
- **Super-constraints, default protocol methods, & method-level generics:** `protocol` supports super-constraints (`where (Eq a)`), method-level generic type variables, and optional default method `defn` bodies (macro-expanded in Phase 1, generically checked in Phase 2 against the protocol's own methods and super-constraints, and automatically inherited or overridable in `impl`).
- **Blanket / generic `impl` with coherence:** Parameterized impls (e.g. `impl Printable (List a)` with `where (Printable a)`) are checked under strict non-overlap coherence.
- **Built-in `Eq`, `Ord`, `Hash`, & `ToStr` protocols:**
  - `protocol Eq [a]` with binary `anno = [a a] Bool` (invoked via `a.= b` or qualified `Eq.=`; there is no top-level `=` or `+`). Go-backed built-in impls cover `Int`, `Float` (IEEE 754: `NaN = NaN` is `false`), `Str`, `Bytes`, `Bool`, `Nil`, `Symbol`, `Keyword`, `(List a) where (Eq a)`, `(Vec a) where (Eq a)`, `(Map k v) where (Eq v)`, unnamed `Struct`, prelude `Ordering`, `(Option a) where (Eq a)`, `(Result t e) where (Eq t) (Eq e)`, `Utf8Error`, `Expr`, and `Eq`-only `Union`s.
  - Prelude `enum Ordering` (`Less`, `Equal`, `Greater` — avoiding collision with `protocol Eq`) + `protocol Ord [a] where (Eq a)` with required `anno cmp [a a] Ordering` and defaulted `<`, `<=`, `>`, `>=`, `min`, `max` (keeping dot-first comparisons with no top-level `<`/`<=`/`>`/`>=`). Go-backed built-in impls cover `Int`, `Float` (total Go `cmp.Compare`-style order where `NaN < -Inf` and `NaN.cmp NaN = Equal`), `Str`, `Bytes`, `Bool`, `Nil`, `Symbol`, `Keyword`, `(List a)`, `(Vec a)`, unnamed `Struct`, `Ordering`, `Option`, `Result`, `Utf8Error`, `Expr`, and `Ord`-only `Union`s. `Vec.sort` (`where (Ord a)`) and `Vec.sort_by` provide immutable stable sorting.
  - `protocol Hash [a] where (Eq a)` with `anno hash [a] Int` backed by per-process random-seeded `hash/maphash`, plus `hash_combine : (Fn [Int Int] Int)`. Built-in impls cover `Int`, `Str`, `Bytes`, `Bool`, `Nil`, `Symbol`, `Keyword`, `(List a)`, `(Vec a)`, unnamed `Struct`, `Ordering`, `Option`, `Result`, `Utf8Error`, and `Hash`-only `Union`s; `Float` and `Map` intentionally omit `Hash` (`NaN` / non-deterministic map iteration order).
  - `protocol ToStr [a]` with `anno to_str [a] Str`, Go-backed built-in impls for all built-in primitives and containers (including `Float` and sorted `Map{...}` display), `Expr`, and `ToStr`-only `Union`s.
  - Nominal `struct`/`type`/`enum` opt in explicitly via `impl` or `derive [Eq Hash Ord ToStr]` (in any order — `derive` emits `Eq` first when present).
  - Pure `format` macro in `core/macros.sr` (auto-imported in REPL) validates `{}` placeholder counts at Phase 1 and expands to static `(arg.to_str)` calls + `"".join`.
  - First-class prelude writers (`print`, `println`, `eprint`, `eprintln : [a] Nil where (ToStr a)`, also re-exported from `core/io`) and the `dbg` debugging macro (`dbg expr` / `dbg expr label` -> stderr `[line:col] ... = val`, returning `val`) replace global variadic `str`/`print`/`println` while remaining statically typed (no `Any`) and blocked in the LSP Phase 1 macro sandbox.

---

## Type System & Data Modeling

- **No `Any` top type — `enum`, `Union`, `Expr`, and existential protocols cover every use case ([remove-any.md](remove-any.md)):**
  - **`enum` (tagged algebraic data types):** First-class nominal sum types (`enum Color ...`, `enum Option [a] ...`, `enum Result [t e] ...`) with **Elm-style module-scoped variant constructors** (`Red`, `(Circle 5)`, unique per module, exported automatically alongside the enum), exhaustive compile-time `match` checking, inherent/protocol `impl`s, and `derive [Eq ToStr]`. `enum` types have no implicit zero value (struct fields of enum type must be explicitly initialized) and do not support `unwrap` (use `match`). Future dynamic formats like JSON will use closed ADTs (`enum Json`) + typed decoders rather than `Any`.
  - **Untagged `Union`:** Open/ad-hoc structural unions (e.g. `(Union Int Str)`, recursive `alias Tree [a] (Union a (List (Tree a)))`, and closed `Expr`), also checked for `match` exhaustiveness in Phase 2.
  - **Existential 1-parameter protocols:** Heterogeneous collections and runtime downcasting without a universal `Any` top type (e.g. `(Vec Closer)`).
- **`Nil` for side effects, prelude `Option`/`Result` for optionality, and strict `Bool` `if`:**
  - **`Nil`** is the sole 1-value type and literal value for side-effecting / void expressions (`core/io` `print`/`println`, `impl`, `exit`, `with_finally` cleanup thunks, and 1-armed `if`), never representing absence of data or nullability. Lowercase `nil` and `unit` are ordinary variable names.
  - **Prelude `Option` and `Result` enums (Rust/OCaml naming):** Built into the root environment (`Option [a]` with `None` and `Some a`; `Result [t e]` with `Ok t` and `Error e`, success type first, error type second; plus built-in inherent methods `Option.some?`, `Option.none?`, `Option.unwrap_or`, `Result.ok?`, `Result.error?`, `Result.unwrap_or`, `Result.map_err`). All fallible/optional builtins (`List.first`, `List.nth`, `List.pop`, `Vec.nth`, `Vec.assoc`, `Vec.subvec`, `Str.subs`, `Str.split_once`, `Str.parse_int`, `Int.quot`, `Int.rem`, `Int.mod`, `os/env`, `cli/Kwargs.get`) return `(Option ...)`, eliminating the `Option (Option a)` collapse hazard and removing nullability from the language.
  - **Strict `Bool` `if`/`cond` and `Nil`-only fallthrough:** `if` requires a strict `Bool` condition (no truthiness coercion — `Nil` is not falsy). A 2-armed `if cond then else` returns the combined branch type; a 1-armed `if cond body` requires `body : Nil` and returns `Nil` when `cond` is `false`. Likewise, `cond` uses final `true` as its sole catch-all (Elixir/Common Lisp style — no bare `else` sentinel that could shadow local bindings, while `match` keeps `_` so `true` remains a literal pattern), rejects empty/bodyless clauses and non-final `true` at Phase 1, and allows omitting `true` only when every branch has type `Nil` (Rust/OCaml style).
  - **Closed `Expr` union & bare `Struct`:** `Expr` is `Union Nil Int Float Str Bool Symbol Keyword (List Expr) (Vec Expr) Struct`, where bare `Struct` means an `Expr`-valued unnamed struct (`Struct.entries : (Fn [Struct] (List [Keyword Expr]))`). Nominal values never silently decay into `Struct` or `Expr`.
- **Unified `type` and `alias`:** `type` handles concrete (`type UserId Int`) and parameterized (`type Tag [a] a`) nominal wrappers (`typefn` was removed). Transparent aliases use `alias` (e.g. `alias Tree [a] (Union a (List (Tree a)))`).
- **Compile-time `match` exhaustiveness & list destructuring:** Phase 2 verifies exhaustiveness statically for `enum` (all variants covered), `Union` (all union variants covered), `Bool` (`true` and `false` covered), and `List` (length coverage tracked across exact `(list ...)` / `'()` and trailing-spread `(list p1 ..rest)` clauses when prefix sub-patterns are exhaustive), and requires a catch-all (`_` / lowercase binding) or irrefutable pattern for open types (`Int`, `Float`, `Str`, `Expr`, `(Vec T)`, `(Map K V)`, `Struct`, existential protocols). Matching a bare generic `(Box b)` against an open existential protocol where type args cannot be inferred, or binding a payload variable `(Some x)` on a wildcard enum `(Option _)`, is rejected statically (use concrete `((Box Int) b)` or wildcard `_`). List destructuring uses Racket-style `(list p1 p2 ..rest)` (keeping `(List xs)` as whole-list type matching and `[...]` strictly for `Vec`), paired with quoted atom and empty-list patterns (`'sym`, `'..`, `'()`, and longhand `(quote ...)`). Non-empty quoted lists (`'(1 2)`) are rejected in favor of `(list 1 2)`.
- **Keyword-keyed structs vs. dot-selector methods & protocol methods (plus Phase 2→3 AST lowering):**
  Records use `:keyword` field access (with Go-like zero-value defaults on construction), cleanly separated from dot-selector methods (`[<module>/]<Type>.<method>`, `(<Type> <Args>...).<method>`, `<Protocol>.<method>`, and value-first sugar `val.method`):
  - `impl Type` (`anno` + `defn`) defines both **methods** (receiver `Type` at arg 0) and **static methods** (no `Type` receiver at arg 0, e.g. `Map.empty`, `Map.from`, `Str.from_codepoint`, `Bytes.from_vec`, user `Type.new`, callable only via `Type.fn` or `((Type Args...).fn)` and rejected on `val.fn`). `impl Protocol Type` (`defn`) defines **protocol methods** and **static protocol methods** (the older `msg` keyword was removed).
  - Value-position `val.func` (e.g. `def f xs.count`, `def add10 10.+`) lowers to `*ast.PartialExpr` (evaluating the receiver once eagerly to build a `PartialFn`); direct calls `(xs.count)`, `(x.+ 2)`, `3.= 4`, `Int.+ 3 2`, `Map.from [...]`, bare-indented 0-arg lines (`xs.count`), and immutable module exports (`os/args`) all lower to uniform plain calls `(<ResolvedRef> args...)` without closure allocation.
  - Phase 2 lowers dot selectors and `mod/fn` exports via single-pass copy-on-write into `*ast.ResolvedRef` nodes carrying canonical `ModuleKey`, `OwnerName`, `Name`, live target hosts / built-in tags / live `*ast.Protocol` pointers, and concrete `ExactKey`/`DispatchKey` impl hints (and `ast.RemapResolvedProtocols` keeps REPL staging safe). Because `defmacro` bodies are also statically typed (`Expr` / `(List Expr) -> Expr`) and lowered, Phase 3 needs zero dynamic `.` dispatch and zero runtime macro expansion.
  - Struct field access uses keyword-first calls `(:field s)` (get) and `(:field s val)` (immutable copy-on-update; unlike Clojure where a 3rd arg is a fallback default) on concrete structs only (`Map` keeps `m.get k` / `m.assoc k v`). Because the struct is argument 0, `->` threads `:field` steps identically to ordinary functions with zero keyword special cases (and both `->` and `->>` require every step to be a call list — multiline indented steps or parenthesized inline steps — to avoid bare-step ambiguity). Prelude macros `get_in`, `assoc_in`, `update`, and `update_in` (strictly 1-arg `f`, struct-first, single-evaluation via `let` + `gensym`) handle nested reads and updates.
  ```lisp
  struct User {:name Str :age Int}
  def user (User {:name "alice" :age 30})
  :name user          ; get -> "alice"
  :name user "alicia" ; set -> returns an updated shallow copy without mutating user
  ```
- **Collections (`List`, `Vec`, `Map`, and planned fixed-size `Array`):**
  - **`(List T)`** handles Lisp S-expressions, macros, and head/tail recursion (`first`, `rest`, `conj`, `concat`, `peek`, `pop`, `count`, `nth`, `last`, `reverse`, `take`, `drop`, `to_vec`, `map`, `filter`, `reduce`, `each`, plus `Empty.empty?` in `core/list.sr`).
  - **`(Vec T)` / `[...]`** is `sero`'s dynamically sized, immutable, O(1)-indexed collection with Clojure-aligned primitives (`count`, `nth`, `assoc`, `conj`, `first`, `rest`, `last`, `peek`, `pop`, `concat`, `reverse`, `take`, `drop`, `subvec`, `to_list`, `map`, `filter`, `reduce`, `each`, `sort`, `sort_by`) and `Empty.empty?` in `core/vec.sr` (keeping immutable value semantics so `Vec` avoids Go's mutable shared-backing-array slice aliasing bugs while remaining ready for future COW/FBIP optimization).
  - **`(Map K V)`** is an immutable hash-bucketed key/value map parameterized by key type `K` (requiring `Hash K` on map operations, which implies `Eq K`) and value type `V`, constructed via static methods `Map.empty` / `((Map K V).empty)` and `Map.from` (`get`, `has?`, `assoc`, `dissoc`, `entries`, `keys`, `values`, `count`, `merge`, `Eq`, sorted `ToStr`, and `Empty.empty?` in `core/map.sr`). Struct fields of `(Map K V)` default to an empty map.
  - **Planned fixed-size `(Array T N)`:** When fixed-size arrays are added (e.g. for buffers, matrices, and Go `[N]T` codegen), they will use `(Array T N)` (element type first, compile-time non-negative integer literal `N` or size variable `n` second, e.g. `(Array Int 3)`, `(Array a n)`):
    - Fixed-size arrays are strictly non-growable (`get`, `set`, `len`), zero-initialized to `N` zero-filled elements, and do not guard recursive `struct`/`type` cycles when `N > 0`.
    - `Vec` will provide a `.to_array` method (e.g. `[1 2 3].to_array`) to convert a `Vec` into a fixed-size `Array` once `Array` is supported.

---

## Mutability, Value Semantics & Performance

- **Decision — Immutable by default:** `sero` adopts Elm/Clojure-style immutable value semantics. Bindings (`def`, `let`), strings, lists (`conj`, `rest`, `concat`), vectors (`conj`, `assoc`), and struct field updates (`:name user "alicia"`, shallow copy-on-update) are all immutable.
- **Why immutable by default fits `sero`:**
  - **AST-as-value & macro safety:** Because quoted AST nodes are runtime values, immutability guarantees user code can never accidentally corrupt quoted code.
  - **Type system simplicity & soundness:** Eliminates mutable-container variance bugs and aliasing hazards without needing borrow checking, lifetimes, or `mut`/`readonly` qualifiers.
  - **Concurrency & `Eq`:** Immutable values are automatically race-free across goroutines/threads and keep structural equality (`Eq`), future map keys, and REPL inspection predictable.
  - **Syntax alignment:** `:name user "alicia"` and `->` pipelines already return the updated struct, so copy-on-update keeps chaining identical while removing aliasing surprises.
- **Design models evaluated:**

  | Model | Examples | Mental model | Update cost | Concurrency safety | Language complexity |
  |---|---|---|---|---|---|
  | **Mutable by default** | Go, Python, JS | Watch for aliasing | O(1) in place | Convention + race detector | Low |
  | **Immutable + copy / persistent** | Elm, Clojure | Values never change | O(fields) / O(log₃₂ n) | Race-free by default | Low |
  | **Exclusive mutability (ownership)** | Rust | Aliasing XOR mutability (`&T` / `&mut T`) | O(1) in place, no GC | Compile-time proof | Very high (fights Lisp closures/macros) |
  | **Immutable + COW / FBIP** | Swift, Roc, Koka, Lean | Values never change | O(1) when unshared (`rc == 1`) | Race-free by default (atomic `rc`) | Low for users; refcounted runtime |

  - **Copy-on-Write (COW) / Functional-But-In-Place (FBIP):** Preserves 100% immutable user-facing semantics while checking reference count at update time: when `rc == 1` (unshared, e.g. single-threaded pipelines/loops with last-use ownership transfer), the runtime mutates in place with zero allocation; when `rc > 1` (shared locally or across threads), it clones before writing so other holders never observe mutation. Because the user-facing semantics match Elm/Clojure identically, COW/FBIP can be adopted later in a refcounted VM or native backend without changing `.sr` code.
- **Go host & staged performance strategy ([performance.md](performance.md)):**
  - Go uses a non-generational, non-moving GC (relying on escape analysis rather than a generational nursery like HotSpot), so heavy short-lived heap churn from persistent trees (HAMT/RRB) in a Go tree-walker adds unnecessary GC pressure early on.
  - Because Phase 1 finishes macros and Phase 2 proves static types, Phase 3 can evolve independently without breaking `.sr` semantics:
    1. **Near term:** Shallow copy-on-update for `Struct` (O(fields), cheap for records), nested update macros (`assoc-in` / `update`), tail-call optimization (TCO), and an explicit `Atom`/`Ref` escape hatch for intentional shared state.
    2. **Medium term (faster interpreter/VM):** Replace `map[string]Node` frames and map-backed structs with indexed local/field slots, compact unboxed `Value` representation, or a typed bytecode VM (capable of beating tree-walking Clojure interpreters like Babashka/SCI while keeping ~ms startup and low RAM).
    3. **Long term (compiled backend):** Compile post-Phase-2 typed AST to Go (value-copy Go structs + stack escape analysis) or native code (with COW/FBIP), matching Go's performance and memory footprint while keeping the interpreter for REPL and Phase 1 macro expansion.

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
- **`;` line comments & `;;` doc comments:** Everything after `;` (outside strings) until end of line is a comment.
  - Closing delimiters inside a comment are ignored too, so `(1.+ 2 ; add)` is a syntax error.
  - Ordinary comment-only lines (`;`, `;;;`+, trailing `;;`, and `;;` inside `()`/`[]`) behave like blank lines (no indent change).
  - **Line-leading exact `;;` doc comments** (chosen over in-body Python/Common Lisp strings because indentation turns in-body strings into 1-element lists and in-body strings cannot unify `protocol`, `struct`, `enum`, `type`, `alias`, and `def`; chosen over Go-style plain `;` comments so Lisp macros, `derive`, and `; TODO` notes stay unambiguous):
    - Consecutive `;;` lines at the same indent merge into a `DOC_COMMENT` token, stripping `;;` and at most one leading space per line.
    - Outside `{...}`, the parser lowers `DOC_COMMENT` to `(doc "...")` (a core special form in `ast.SpecialForms`) so macros can inspect/generate docs as plain lists; inside `{...}`, it attaches to the following `:keyword` field on `StructField.Doc` → `FieldType.Doc`.
    - Phase 2 enforces strict attachment (passes through `anno` and unscoped `do`/`derive`; rejects duplicates, dangling docs, non-declaration targets, and `;;` in struct value literals/patterns); Phase 3 stores `Doc` on runtime AST nodes (`Fn`, `Macro`, `NominalDef`, `FieldType`, `EnumDef`, `EnumVariant`, `TypeAlias`, `Protocol`, `ProtocolMethodSpec`, `TypeFn`) and per-binding maps (`Environment` / `Module.Docs` for `def`). Module-level docs (e.g. `;;!`), query/CLI tooling (`sero doc`, REPL inspection), and `.sr` doc-tests in `sero test` (testing fenced examples inside `;;` doc comments) are planned follow-ups.

---

## Modules & Naming

- **Directory-based modules, packages (`pkg.xdn`), & `<module>/<member>` qualification:** Resolved relative to the importing package root (directory containing `pkg.xdn`), dependency aliases, embedded/local `core/`, or explicit file-relative `"./..."` / `"../..."` paths:
  - `import module/path` binds the **final path segment** (`path/name`)
  - `import module/path alias` (`alias/name`, `alias/Type.fn`, `alias/macro`)
  - `import module/path [add sub]`
  - Using `/` for module members keeps `.` strictly for methods and protocol methods (`val.fn`, `Type.fn`, `Protocol.fn`) and `:keyword` strictly for struct fields (`:name user`).
- **Universal `core` prelude:** `print`, `println`, `eprint`, `eprintln`, `dbg`, `cond`, `->`, `->>`, `and`, `or`, `derive`, `format`, `try`, `get_in`, `assoc_in`, `update`, `update_in`, and `Empty` (plus built-in `Option`/`Result`/`Ordering`/`Utf8Error`/`MacroError`/`Eq`/`Ord`/`Hash`/`ToStr`/`hash_combine`) are auto-imported into the REPL, `sero run`, `sero test`, and non-`core` modules; explicit `import core [...]` and `import core/io [println ...]` remain idempotent.
- **Naming conventions:** `snake_case` for variables and functions; `Capitalized` for types and protocols.

---

## Planned / Open TODOs

- **Documentation tooling:** `sero doc` CLI / REPL doc inspection, module-level `;;!` doc comments, and `.sr` doc-tests in `sero test` (extracting and verifying fenced examples inside `;;` doc comments, complementing `docs_examples_test.go` for Markdown docs).
- **Immutable update ergonomics:** `(Atom a)` lock-free shared state in `core/conc`, shallow copy-on-update for `(:field user val)`, prelude nested/transform macros (`get_in`, `assoc_in`, `update`, `update_in`), and tail-call optimization (TCO) for recursive loops are implemented; Clojure-style `loop`/`recur` remains deferred to keep core syntax minimal.
- **Higher-level concurrency libraries:** Optional self-hosted `sero` actor/supervisor and reactive stream layers on top of `core/conc` (core structured concurrency `core/conc` — `(Scope e)`, `(Task a)`, `(Chan a)`, `(Atom a)`, `SelectCase`, `scope`/`spawn`/`try_spawn`/`spawn_ok`/`ensure`/`select`, panic isolation at task boundaries, and combinators `settle`/`all_or_errors`/`first_ok`/`race`/`timeout`/`retry`/`pmap` — is implemented; see [concurrency.md](concurrency.md)).
- **Opt-in operator/numeric protocols** (e.g. `Add` / `Num`) (`derive [Eq Hash Ord ToStr]` is implemented for concrete & parameterized `struct`, `type`, and `enum`).
- **Fixed-size `(Array T N)` type & `Vec.to_array` conversion** (see Collections design above).
- **Go transpilation backend** (`sero run <file.sr> [args...]` CLI `.sr` file execution is implemented in `runner/`).
- **Identity vs. structural equality:** `is?` (same reference) alongside structural `=`.
- **Web ecosystem packages (outside `core/`):** All 4 stages of [web-core.md](web-core.md) (`Bytes`, `Float`, `Ord`/`Hash`, `(Map k v)`, `(Atom a)`, panic isolation, `core/time`, `core/os` signals, `core/crypto`, `core/io` streams, `core/fs` binary/files/stat, `core/net`, `core/tls`, `core/http`, pure-`sero` `core/json`, and git-backed packages in [packages.md](packages.md)) are implemented; routers, middleware frameworks, HTML templating, schema JSON decoders, and database drivers belong in external packages.

---

## References

- [Algebraic structures — what I wish someone had explained about functional programming](https://jrsinclair.com/articles/2019/algebraic-structures-what-i-wish-someone-had-explained-about-functional-programming/)
