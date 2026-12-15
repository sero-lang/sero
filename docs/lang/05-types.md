# 5. Type System

Built-in types are capitalized: `Int`, `Float`, `Str`, `Bytes`, `Bool`, `Nil`, `Symbol`, `Keyword`, `Expr`, `List`, `Vec`, `Map`, `Struct`, `Fn`, `Union`, plus prelude `enum`s `Option`, `Result`, and `Ordering`, and built-in protocols `Eq`, `Ord`, `Hash`, and `ToStr`.

Sero intentionally has **no `Any` top type** and **no nullability**:
- Use **`enum`** for closed tagged sums.
- Use **`Union`** for open/ad-hoc structural unions.
- Use **`Option`** (`None` / `Some x`) for optional values and **`Result`** (`Ok x` / `Error e`) for fallible operations.
- Use **`Nil`** strictly for side-effect return values (`println`, `exit`, 1-armed `if`).
- Use **`Expr`** for Lisp ASTs in macros and `core/parser` (closed union of `Nil`, `Int`, `Float`, `Str`, `Bool`, `Symbol`, `Keyword`, `List`, `Vec`, `Struct`). Nominal `struct`/`type`/`enum` values never silently decay into `Struct` or `Expr`.
- Use **1-parameter protocols** for existential polymorphism (no implicit zero value).

## Tagged Enums (`enum`) & Prelude `Option` / `Result`

`enum` defines a nominal algebraic data type (concrete or parameterized). Variants are **module-scoped** (unique within their module, constructed directly as `Point` / `(Circle 5)`, or qualified via `m/Point`), checked for **exhaustiveness** in `match`, and support `impl` and `derive [Eq ToStr]`.

```clojure
derive [Eq ToStr]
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
            r.* r
        (Rect w h)
            w.* h

area (Rect 3 4) ; => 12
```

- `enum` types have **no implicit zero value** — any `struct` field of an `enum` type must be provided explicitly at construction.
- `enum` values do not support `unwrap` — extract payloads safely with `match` or type functions.

### Prelude `Option` and `Result`

`Option [a]` (`None`, `Some a`) and `Result [t e]` (`Ok t`, `Error e`) are built in everywhere without imports, with built-in combinators:

```clojure
(Some 42).some?                      ; => true
None.none?                           ; => true
None.unwrap_or 0                     ; => 0
(Some 21).map (fn [x] (x.* 2))       ; => (Some 42)
(Some "10").and_then Str.parse_int   ; => (Some 10)
None.ok_or "missing"                 ; => (Error "missing")

(Ok 42).ok?                          ; => true
(Error "oops").error?                ; => true
(Error "oops").unwrap_or 0           ; => 0
(Ok 5).map (fn [x] (+ x 1))          ; => (Ok 6)
(Error 404).map_err Int.to_str       ; => (Error "404")
```

## Nominal Wrappers (`type`) & `unwrap`

`type` creates a distinct nominal single-value wrapper (like a Rust newtype). Wrappers never auto-coerce or implicitly unwrap. Extract the inner value via pattern destructuring (`(UserId n)`) or `(unwrap x)`.

```clojure
type UserId Int
type Tag [a] a

anno next_id [UserId] UserId
defn next_id [id]
    UserId (+ (unwrap id) 1)

let t (Tag "ok")             ; type argument inferred as (Tag Str)
let explicit ((Tag Int) 7)   ; explicit instantiation
[ (unwrap (next_id (UserId 1))) (unwrap t) (unwrap explicit) ]
; => [ 2 "ok" 7 ]
```

## Type Aliases (`alias`) & Recursive Unions

`alias` creates a transparent, compile-time-only name for any type expression — including function types, unnamed structs, and guarded recursive unions:

```clojure
alias Predicate (Fn [Int] Bool)
alias Tree [a] (Union a (List (Tree a)))

anno sum_tree [(Tree Int)] Int
defn sum_tree [node]
    match node
        (Int n)
            n
        (list)
            0
        (list h ..t)
            + (sum_tree h) (sum_tree t)

sum_tree (list 1 (list 2 3) 4) ; => 10
```

## Collection & Tuple Types

```clojure
type Names (List Str)
type Scores (Vec Int)
type Counts (Map Str Int)
type Point [Int Int]

let ns (Names (list "alice" "bob"))
let sc (Scores [10 20 30])
let cs (Counts (Map.from [["a" 1]]))
let pt (Point [3 4])
[ ((unwrap ns).count) ((unwrap sc).count) ((unwrap cs).count) (unwrap pt) ]
; => [ 2 3 1 [ 3 4 ] ]
```
