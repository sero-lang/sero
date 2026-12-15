# 7. Pattern Matching (`match`)

`match` tests a value against clauses in order and evaluates the body of the first match. Exhaustiveness is checked **at compile time** for every target:

- `enum`, `Union`, `Bool`, and `List` targets check every variant / boolean / length case.
- Open types (`Int`, `Str`, `Expr`, `(Vec T)`, `Keyword`, `Symbol`, unnamed `Struct`, existential protocols) require a catch-all `_`, lowercase binding, or irrefutable pattern.

## Pattern Reference

| Pattern | Matches |
|---|---|
| `1`, `"hi"`, `true`, `:ok`, `Nil` | Literal values |
| `'else`, `'.`, `'..`, `'()` | Quoted symbols and empty list (`(quote ...)` also supported) |
| `Point`, `(Rect w h)`, `(Some v)`, `(Error e)` | `enum` variants (with arbitrarily nested sub-patterns) |
| `(Int n)`, `(Str s)`, `(User u)`, `(Printable p)` | Typed / nominal / 1-param protocol bindings |
| `(list)`, `(list a b)`, `(list h ..t)` | List destructuring (`..t` strictly trailing; `match` only) |
| `[a b]`, `[0 [label _]]` | Fixed-length `Vec` destructuring (strictly `Vec`, never `List`) |
| `{:name n :age a}`, `{:profile {:city c}}` | Partial struct matching on nominal or unnamed structs |
| `_` / `x` | Wildcard / catch-all (narrows residual `Union` type) |

## Unions & Residual Type Narrowing

Matching a variant narrows the remaining union type for later clauses:

```clojure
alias Value (Union Int Str Bool)

anno describe_val [Value] Str
defn describe_val [v]
    match v
        0
            "zero"
        (Int n)
            format "int:{}" n
        (Str s)
            format "str:{}" s
        b
            ; narrowed to Bool automatically
            if b "yes" "no"

[ (describe_val 0) (describe_val 7) (describe_val "hi") (describe_val true) ]
; => [ "zero" "int:7" "str:hi" "yes" ]
```

## Lists & Quoted Symbols

`(list)` + `(list h ..t)` proves full exhaustiveness over `(List T)`. Non-empty quoted list patterns like `'(1 2)` are rejected — use `(list 1 2)` instead.

```clojure
anno sum_list [(List Int)] Int
defn sum_list [xs]
    match xs
        (list)
            0
        (list h ..t)
            + h (sum_list t)

anno classify_form [Expr] Str
defn classify_form [form]
    match form
        (list '. msg_name)
            format "dot:{}" msg_name
        (list 'else .._)
            "else-branch"
        _
            "other"

[ (sum_list (list 1 2 3)) (classify_form '(. count)) (classify_form '(else 1 2)) ]
; => [ 6 "dot:count" "else-branch" ]
```

## Enums, Vectors & Structs

```clojure
struct Response {:code Int :body Str}

anno handle_result [(Result Response Str)] Str
defn handle_result [res]
    match res
        (Ok {:code 200 :body b})
            b
        (Ok {:code c})
            format "status:{}" c
        (Error msg)
            format "err:{}" msg

def pair [10 20]
def total
    match pair
        [a b]
            + a b

[ (handle_result (Ok (Response {:code 200 :body "ok"}))) total ]
; => [ "ok" 30 ]
```

> **Note:** When downcasting a generic type against an existential protocol, specify concrete type arguments (`((Box Int) b)`) or a wildcard (`(Box _)`). Wildcard enum payloads on unannotated `None` require `_` (`(Some _)`).
