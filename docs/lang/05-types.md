# 5. Type System

Built-in types are capitalized: `Int`, `Str`, `Bool`, `Nil`, `Symbol`, `Keyword`, `Expr`, `List`, `Vec`, `Struct`, `Map`, `Fn`, `Union`, plus the prelude `enum`s `Option` and `Result` (and built-in protocols `Eq` and `ToStr`). `lm` intentionally has **no universal `Any` top type** — use `enum` for closed sums, `Union` for ad-hoc unions, `Expr` for Lisp ASTs, and 1-parameter protocols for existential polymorphism.

- **`Expr`**: the closed Lisp S-expression union (`Nil | Int | Str | Bool | Symbol | Keyword | List | Vec | Struct`) used by macros and `core/parser`. Bare `List`, `Vec`, and `Struct` hold `Expr` elements/fields; nominal `struct`/`type`/`enum` values do **not** silently decay into `Struct` or `Expr`.
- **`Nil`**: the single-value type and literal value for side-effecting operations (`core/io` `print`/`println`, `core/os` `exit`, `impl`, 1-armed `if`, `with_finally` cleanup thunks). `Nil` is not a nullable sentinel or falsy value — use `Option` (`Some` / `None`) for optional values.

## Tagged Enums (`enum`) & Prelude `Option` / `Result`

`enum` defines a nominal algebraic data type (concrete or parameterized) with named variants. Variants are **Elm-style module-scoped** (unique within their module, constructed and matched directly as `Point`, `(Circle 5)`, or via module alias `m/Point`, `(m/Circle 5)`), checked for **exhaustiveness** in `match`, and support inherent/protocol `impl`s and `derive [Eq ToStr]`:

```lisp
derive [Eq]
    enum Shape
        Point
        Circle Int
        Rect Int Int

anno area [Shape] Int
defn area [s]
    match s
        Point
            0
        (Circle r)
            + r r
        (Rect w h)
            + w h

area (Circle 5)
```

`Option` and `Result` are built-in prelude `enum`s whose variants (`None`, `Some`, `Ok`, `Error`) follow the exact same rules and are available everywhere without imports:

```lisp
; Built-in prelude definitions:
; enum Option [a]
;     None
;     Some a
;
; enum Result [t e]
;     Ok t
;     Error e
```

Built-in inherent methods on `Option` and `Result`:

```lisp
(Some 42).some?       ; -> true
None.none?            ; -> true
None.unwrap_or 0      ; -> 0

(Ok 42).ok?           ; -> true
(Error "oops").error? ; -> true
(Error "oops").unwrap_or 0 ; -> 0
```

- `enum` types have **no implicit zero value** — any `struct` field of an `enum` type must be explicitly initialized at construction.
- `enum` values cannot be passed to `unwrap` — extract payloads safely with `match`.

## Nominal Wrapper Types (`type`) & `unwrap`

`type` creates a distinct nominal single-value wrapper (like a Rust tuple newtype). Wrappers are strictly isolated from their underlying type — they do **not** auto-coerce or implicitly unwrap. Extract the inner value via destructuring (`(MyInt n)` in `let`/`local`/`match`/`defn`/`msg`/`fn`) or explicit `(unwrap x)` (which also unpacks any nominal `struct` to its underlying unnamed `{:field Type ...}` record in O(1) without copying):

```lisp
type MyInt Int
type YourInt Int

anno inc [MyInt] MyInt
defn inc [num]
    MyInt (+ (unwrap num) 1)

inc (MyInt 1)
```

Passing `(YourInt 1)` to `inc` fails **static type checking** because `YourInt` is distinct from `MyInt`. Parameterized wrappers work the same way and infer type arguments at construction (`Tag "ok" : (Tag Str)`) or accept explicit type instantiation (`((Tag Str) "ok")`):

```lisp
type Tag [a] a
```

## Type Aliases (`alias`) & Recursive Unions

`alias` creates a transparent, compile-time-only name for any type expression (unions, function types, unnamed structs, or guarded recursive unions):

```lisp
alias Handler (Fn [Str] Bool)
alias Tree [a] (Union a (List (Tree a)))
```

## Collection & Tuple Types

```lisp
type Names (List Str)
let ns (Names (list "alice" "bob"))

type Scores (Vec Int)
let scores (Scores [10 20 30])

type Point [Int Int]
let p (Point [1 2])

type Lookup (Map Str Int)
```

> **Note:** `Map` is currently supported as a type definition only; runtime map literals are not yet implemented. Use `struct` / `{...}` for named-field records.
