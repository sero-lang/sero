# 3. Bindings & Control Flow

## `let`

Binds a symbol or **irrefutable pattern** in the current scope. Top-level `let` bindings export automatically from a module. Supported patterns: symbols, `_`, struct patterns (`{:k pat}`), fixed-length tuples (`[a b]`), and exact nominal wrappers (`(Tag x)`).

```clojure
struct Profile {:city Str}
struct User {:name Str :profile Profile}
type Tag Str

let name "alice"
let [k v] ["env" "prod"]
let {:name n :profile {:city c}} (User {:name name :profile (Profile {:city "NYC"})})
let (Tag label) (Tag "v1")
let _ (+ 1 2)

format "{} {} {} {} {}" k v n c label ; => "env prod alice NYC v1"
```

Refutable patterns (literals, `enum` variants, dynamic `Vec`, `(list ...)`) are rejected in `let` — use `match` instead.

## `local`

Opens a fresh child scope with sequential `[pat expr ...]` bindings and evaluates one or more body expressions, returning the last value. Outer bindings may be shadowed; bindings do not leak outside `local`.

```clojure
let x 100
let result
    local [x 10
           y (+ x 5)
           [a b] [1 2]]
        + x y a b

[x result] ; => [ 100 18 ]
```

## `do`

Evaluates expressions in order and returns the last value. `do` does **not** open a new scope (so macros can expand into multiple top-level declarations).

```clojure
do
    let a 10
    + a 5 ; => 15
```

## `if`, `cond`, `and`, `or`

- **`if`** requires a **strict `Bool`** condition (there is no truthiness coercion). The `else` branch may be omitted only when the `then` branch has type `Nil`.
- **`cond`** evaluates `Bool` conditions in order, with an optional `else` catch-all (or `Nil` fallthrough if all branches return `Nil`).
- **`and` / `or`** are variadic, short-circuiting macros requiring strict `Bool` on every operand (`(and)` is `true`, `(or)` is `false`).

```clojure
import core/io [println]

let debug false
if debug (println "debug on")

anno classify [Int] Str
defn classify [n]
    cond
        (n.< 0) "negative"
        (= n 0) "zero"
        (and (n.> 0) (n.< 10)) "small"
        else "large"

classify 5 ; => "small"
```

## Pipelines (`->` and `->>`)

- **`->` (thread-first)** inserts the previous value as the first argument (or receiver for `.fn` and `:field` steps).
- **`->>` (thread-last)** inserts the previous value as the last argument.

```clojure
struct User {:name Str :age Int}

impl User
    anno greet [User Str] Str
    defn greet [u prefix]
        format "{}, {}!" prefix (u :name)

let u (User {:name "alice" :age 30})

let msg
    -> u
        :age 31
        :name "alicia"
        .greet "Hello"

let doubled_count
    -> [1 2 3]
        .conj 4
        .map (fn [n] (n.* 2))
        .count

anno add_tag [Str Str] Str
defn add_tag [tag s]
    format "[{}] {}" tag s

let tagged
    ->> msg
        add_tag "info"

[tagged doubled_count] ; => [ "[info] Hello, alicia!" 4 ]
```

> **Note:** Leading `.fn` steps work only inside `->`. Outside `->`, always attach `.fn` to a target (`x.fn` or `Type.fn`).

## `try` (Short-Circuiting `Result` Bindings)

`try [pat expr ...] body...` mirrors `local`, unwrapping each `(Ok pat)` and returning `(Error e)` immediately on the first failure. All error types in the chain must match the return type (use `.map_err` to unify different errors).

```clojure
anno parse_port [Str] (Result Int Str)
defn parse_port [raw]
    try [n ((raw.parse_int).ok_or "not an integer")]
        if (and (n.> 0) (n.<= 65535))
            Ok n
            Error "port out of range"

anno sum_ports [Str Str] (Result Int Str)
defn sum_ports [a b]
    try [p1 (parse_port a)
         p2 (parse_port b)]
        Ok (+ p1 p2)

[ (sum_ports "80" "443") (sum_ports "80" "bad") ]
; => [ (Ok 523) (Error "not an integer") ]
```
