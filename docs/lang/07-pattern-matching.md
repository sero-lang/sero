# 7. Pattern Matching (`match`)

`match` tests a value against clauses in order and evaluates the body of the first matching clause. Supported patterns include:

- **Literals**: integers (`1`), strings (`"hello"`), booleans (`true`/`false`), keywords (`:ok`), `nil`
- **Bare types**: `Nil`, `Int`, `Str`, `Bool`, `Symbol`, `Keyword`, custom type names, or 1-parameter protocols
- **Typed bindings**: `(Int n)`, `(Str s)`, `(User u)`, `(Err e)`, `(Printable p)`
- **Wildcard & catch-all bindings**: `_` ignores the value; a bare lowercase symbol (`val`) binds the value with its **narrowed residual union type** (for example, matching `Nil` then `val` on `(Maybe a)` gives `val : a`)
- **Vector destructuring**: `[a b]` (supports `_` to ignore elements)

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

Matching on a `Result` union (using built-in `Ok`/`Err` wrappers — matching a `type` wrapper destructures one wrapper layer, while matching a `struct` binds the struct value directly):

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

> **Note:** `match` panics at runtime if no clause matches.
