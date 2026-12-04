# 7. Pattern Matching (`match`)

`match` tests a value against clauses in order and evaluates the body of the first matching clause. Supported patterns include:

- **Literals**: integers (`1`), strings (`"hello"`), booleans (`true`/`false`), keywords (`:ok`), `nil`
- **Bare types**: `Nil`, `Int`, `Str`, `Bool`, `Symbol`, `Keyword`, custom type names, or 1-parameter protocols
- **Typed patterns**: `(Int n)`, `(Str s)`, `(User u)`, `(Err e)`, `(Printable p)`, or recursive sub-patterns like `(TestCase {:name n :run f})` and `(Err {:kind :not_found :msg m})`
- **Wildcard & catch-all bindings**: `_` ignores the value; a bare lowercase symbol (`val`) binds the value with its **narrowed residual union type** (for example, matching `Nil` then `val` on `(Maybe a)` gives `val : a`)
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

Matching on a `Result` union (`Union (Err e) t` — matching the `Err` wrapper destructures one wrapper layer, and the subsequent lowercase catch-all `val` receives the narrowed success type `t`, just like matching `Nil` then `val` on `Maybe`):

```lisp
anno check_status [Str] (Result Str Str)
defn check_status [status]
    if (= status "ok") "success" (Err "something went wrong")

match (check_status "ok")
    (Err e)
        concat "error: " e
    val
        val
```

> **Note:** `match` panics at runtime if no clause matches.
