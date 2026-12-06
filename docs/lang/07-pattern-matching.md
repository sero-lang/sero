# 7. Pattern Matching (`match`)

`match` tests a value against clauses in order and evaluates the body of the first matching clause. Phase 2 enforces **compile-time exhaustiveness** on `enum`, `Union`, and `Bool` targets (every variant / boolean case must be handled unless a catch-all `_` or binding is present). Supported patterns include:

- **Literals**: integers (`1`), strings (`"hello"`), booleans (`true`/`false`), keywords (`:ok`), `unit`
- **Enum variants**: unit variants (`Color.Red`, `None`) and payload variants (`(Shape.Rect w h)`, `(Some val)`, `(Ok x)`, `(Err {:kind :not_found :msg m})`) with arbitrarily nested sub-patterns
- **Bare types**: `Unit`, `Int`, `Str`, `Bool`, `Symbol`, `Keyword`, custom type names, or 1-parameter protocols
- **Typed patterns**: `(Int n)`, `(Str s)`, `(User u)`, `(Printable p)`, or recursive sub-patterns like `(TestCase {:name n :run f})`
- **Wildcard & catch-all bindings**: `_` ignores the value; a bare lowercase symbol (`val`) binds the value with its **narrowed residual union type** (for example, matching `(Int n)` then `val` on `(Union Int Str)` gives `val : Str`)
- **Vector destructuring**: `[a b]`, `[0 [label _]]` (supports nested patterns, literals, and `_`)
- **Struct destructuring**: `{:name n :age a}`, `{:code 0 :stdout s}`, `{:profile {:city c}}` (partial field matching on nominal `struct`s and unnamed `Struct`s, arbitrarily nested)

```lisp
let v 42
match v
    1
        "one"
    (Int n)
        + n 1
    (Str s)
        concat "str: " s
```

Vector destructuring:

```lisp
let pair [10 20]
match pair
    [a b]
        + a b
```

Matching on prelude `Result` and `Maybe` enums (exhaustive at compile time — omitting `Err`/`Ok` or `None`/`Some` is a static `TypeError`):

```lisp
anno check_status [Str] (Result Str Str)
defn check_status [status]
    if (= status "ok") (Ok "success") (Err "something went wrong")

match (check_status "ok")
    (Err e)
        concat "error: " e
    (Ok val)
        val
```

> **Note:** On open types (`Int`, `Str`, `Any`, etc.), `match` panics at runtime if no clause matches.
