# 5. Type System

Built-in types are capitalized: `Any`, `Int`, `Str`, `Bool`, `Nil`, `Symbol`, `Keyword`, `Expr`, `List`, `Vec`, `Struct`, `Map`, `Fn`, and `Union`.

- **`Any`**: the universal top type (maps to Go's `any`), accepting primitives, collections, structs, functions, and nominal `struct`/`type` values.
- **`Expr`**: the closed Lisp S-expression union (`Nil | Int | Str | Bool | Symbol | Keyword | List | Vec | Struct`) used by macros and `eval`. Nominal `struct`/`type` values do **not** silently decay into `Expr`.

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

Passing `(YourInt 1)` to `inc` fails **static type checking** because `YourInt` is distinct from `MyInt`. Parameterized wrappers work the same way and infer type arguments at construction (`Err "bad" : (Err Str)`) or accept explicit type instantiation (`((Err Str) "bad")`):

```lisp
type Err [e] e
```

## Type Aliases (`alias`) & Recursive Unions

`alias` creates a transparent, compile-time-only name for any type expression (unions, function types, unnamed structs, or guarded recursive unions). `Maybe`, `Result`, and `Err` are defined in [core/types.x](../../core/types.x) and auto-imported in the REPL:

```lisp
alias Maybe [t] (Union Nil t)
alias Result [e t] (Union (Err e) t)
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
