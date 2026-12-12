# 7. Pattern Matching (`match`)

`match` tests a value against clauses in order and evaluates the body of the first matching clause. Phase 2 enforces **compile-time exhaustiveness** on all targets — `enum`, `Union`, `Bool`, and `List` targets check every variant / boolean case / list length, and open types (`Int`, `Str`, `Expr`, `(Vec T)`, `Keyword`, `Symbol`, unnamed `Struct`, existential protocols, etc.) require a catch-all `_`, lowercase binding, or irrefutable typed/structural pattern. Supported patterns include:

- **Literals**: integers (`1`), strings (`"hello"`), booleans (`true`/`false`), keywords (`:ok`), `Nil`, and quoted atom / empty-list literals (`'else`, `'.`, `'..`, `'()`, plus longhand `(quote ...)`)
- **Enum variants**: unit variants (`Red`, `m/Red`, `None`) and payload variants (`(Rect w h)`, `(m/Circle r)`, `(Some val)`, `(Ok x)`, `(Error {:kind :not_found :msg m})`) with arbitrarily nested sub-patterns
- **Bare types**: `Nil`, `Int`, `Str`, `Bool`, `Symbol`, `Keyword`, custom type names, or 1-parameter protocols
- **Typed patterns**: `(Int n)`, `(Str s)`, `(List xs)`, `(User u)`, `(Printable p)`, or recursive sub-patterns like `(TestCase {:name n :run f})`
- **Wildcard & catch-all bindings**: `_` ignores the value; a bare lowercase symbol (`val`) binds the value with its **narrowed residual union type** (for example, matching `(Int n)` then `val` on `(Union Int Str)` gives `val : Str`)
- **List destructuring**: `(list)` / `'()`, `(list a b)`, `(list h ..t)`, `(list '. msg_name ..args)` — mirrors `(list ...)` construction with optional strictly-trailing `..rest` / `.._` (lowercase binding or `_`, bound to the remaining `(List T)` slice). `(list)` + `(list h ..t)` (or `(list ..xs)`) proves full `List` coverage for both bare `(List T)` exhaustiveness and `Union` narrowing. Non-empty quoted list patterns like `'(1 2)` are rejected in favor of `(list 1 2)`.
- **Vector destructuring**: `[a b]`, `[0 [label _]]` (supports nested patterns, literals, and `_`; strictly matches `Vec`, never `List`)
- **Struct destructuring**: `{:name n :age a}`, `{:code 0 :stdout s}`, `{:profile {:city c}}` (partial field matching on nominal `struct`s and unnamed `Struct`s, arbitrarily nested)

```lisp
let v 42
match v
    1
        "one"
    (Int n)
        + n 1
    (Str s)
        "str: ".concat s
```

Vector destructuring:

```lisp
let pair [10 20]
match pair
    [a b]
        + a b
```

List destructuring and quoted symbol patterns (exhaustive over `(List T)` and unions like `Tree`):

```lisp
anno sum [(List Int)] Int
defn sum [xs]
    match xs
        (list)
            0
        (list h ..t)
            + h (sum t)

match form
    (list '. msg_name)
        ...
    (list 'else ..body)
        ...
    _
        ...
```

> **Note:** Like dynamic `Vec`, `(list ...)` is refutable and only valid in `match` (rejected in `let`, `local`, and function parameters).

Matching on prelude `Result` and `Option` enums (exhaustive at compile time — omitting `Ok`/`Error` or `None`/`Some` is a static `TypeError`):

```lisp
anno check_status [Str] (Result Str Str)
defn check_status [status]
    if (= status "ok") (Ok "success") (Error "something went wrong")

match (check_status "ok")
    (Error e)
        "error: ".concat e
    (Ok val)
        val
```

> **Note:** Open types (`Int`, `Str`, `Expr`, dynamic `Vec`, existential protocols, etc.) require a catch-all (`_` or binding) at compile time so well-typed `match` expressions never fail with a runtime match panic. When downcasting a generic type against an existential protocol, specify concrete type arguments (`((Box Int) b)`) or a wildcard (`(Box _)`); likewise, wildcard enum payloads (such as `(Some _)` on bare `None`) must use `_` unless the target type is annotated.
