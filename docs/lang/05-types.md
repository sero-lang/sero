# 5. Type System

Built-in types are capitalized: `Any`, `Int`, `Str`, `Bool`, `Unit`, `Symbol`, `Keyword`, `Expr`, `List`, `Vec`, `Struct`, `Map`, `Fn`, `Union`, plus the prelude `enum`s `Maybe` and `Result`.

- **`Any`**: the universal top type (maps to Go's `any`), accepting primitives, collections, structs, functions, and nominal `struct`/`type`/`enum` values.
- **`Expr`**: the closed Lisp S-expression union (`Unit | Int | Str | Bool | Symbol | Keyword | List | Vec | Struct`) used by macros and `eval`. Nominal `struct`/`type`/`enum` values do **not** silently decay into `Expr`.
- **`Unit` (`unit`)**: the single-value return type for side-effecting operations (`print`, `println`, `exit`, `impl`, 1-armed `if`). `lm` has no `nil`/`Nil` — use `Maybe` for optional values.

## Tagged Enums (`enum`) & Prelude `Maybe` / `Result`

`enum` defines a nominal algebraic data type (concrete or parameterized) with named variants. Variants are constructed and matched via qualified selectors (`Color.Red`, `(Shape.Circle 5)`), checked for **exhaustiveness** in `match`, and support inherent/protocol `impl`s and `derive [Eq]`:

```lisp
derive [Eq]
    enum Shape
        Point
        Circle Int
        Rect Int Int

anno area [Shape] Int
defn area [s]
    match s
        Shape.Point
            0
        (Shape.Circle r)
            + r r
        (Shape.Rect w h)
            + w h

area (Shape.Circle 5)
```

`Maybe` and `Result` are built-in prelude `enum`s whose variant constructors (`None`, `Some`, `Err`, `Ok`) are available unqualified everywhere (and also re-exported from `core` for import compatibility):

```lisp
; Built-in prelude definitions:
; enum Maybe [a]
;     None
;     Some a
;
; enum Result [e t]
;     Err e
;     Ok t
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
