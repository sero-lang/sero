# 3. Bindings & Control Flow

## `def`

Binds a symbol or **irrefutable pattern** in the current lexical scope. Top-level `def` bindings export automatically from a module; inside functions or blocks, `def` stays strictly lexical (like Janet's `def` or Scheme's `define` — never global mutation). Supported patterns: symbols, `_`, struct patterns (`{:k pat}`), fixed-length tuples (`[a b]`), and exact nominal wrappers (`(Tag x)`).

```sero
struct Profile {:city Str}
struct User {:name Str :profile Profile}
type Tag Str

def name "alice"
def [k v] ["env" "prod"]
def {:name n :profile {:city c}} (User {:name name :profile (Profile {:city "NYC"})})
def (Tag label) (Tag "v1")
def _ (1.+ 2)

format "{} {} {} {} {}" k v n c label ; => "env prod alice NYC v1"
```

Refutable patterns (literals, `enum` variants, dynamic `Vec`, `(list ...)`) are rejected in `def` — use `match` instead.

## `let`

Opens a fresh child scope with sequential `[pat expr ...]` bindings and evaluates one or more body expressions, returning the last value. Outer bindings may be shadowed; bindings do not leak outside `let`.

```sero
def x 100
def result
    let [x 10
         y (x.+ 5)
         [a b] [1 2]]
        (x.+ y).+ (a.+ b)

[x result] ; => [ 100 18 ]
```

## `do`

Evaluates expressions in order and returns the last value. `do` does **not** open a new scope (so macros can expand into multiple top-level declarations).

```sero
do
    def a 10
    a.+ 5 ; => 15
```

## `if`, `cond`, `and`, `or`

- **`if`** requires a **strict `Bool`** condition (there is no truthiness coercion). The `else` branch may be omitted only when the `then` branch has type `Nil`.
- **`cond`** evaluates strict `Bool` conditions in order, with an optional final `true` catch-all (omitting `true` is allowed only when every branch has type `Nil`, returning `Nil` on fallthrough).
- **`and` / `or`** are variadic, short-circuiting macros requiring strict `Bool` on every operand (`(and)` is `true`, `(or)` is `false`).

```sero
import core/io [println]

def debug false
if debug (println "debug on")

anno classify [Int] Str
defn classify [n]
    cond
        (n.< 0) "negative"
        (n.= 0) "zero"
        (and (n.> 0) (n.< 10)) "small"
        true "large"

classify 5 ; => "small"
```

## Pipelines (`->` and `->>`)

- **`->` (thread-first)** inserts the previous value as the first argument (or receiver for `.fn` steps).
- **`->>` (thread-last)** inserts the previous value as the last argument (works with regular functions, `Type.fn`, `Protocol.fn`, `val.fn`, `fn`, and 1-arg `:field` reads).
- Every pipeline step must be a call list: indented multiline steps (like `:age 31`, `.count`, `Str.upper_case`) automatically parse as lists; inline steps must be wrapped in parentheses (`(-> u (:profile) (:city))`, `(-> xs (.count))`, `(->> s (Str.upper_case))`).

```sero
struct User {:name Str :age Int}

impl User
    anno greet [User Str] Str
    defn greet [u prefix]
        format "{}, {}!" prefix (:name u)

def u (User {:name "alice" :age 30})

def msg
    -> u
        :age 31
        :name "alicia"
        .greet "Hello"

def doubled_count
    -> [1 2 3]
        .conj 4
        .map (fn [n] (n.* 2))
        .count

anno add_tag [Str Str] Str
defn add_tag [tag s]
    format "[{}] {}" tag s

def tagged
    ->> msg
        add_tag "info"
        Str.upper_case

[tagged doubled_count] ; => [ "[INFO] HELLO, ALICIA!" 4 ]
```

> **Note:** Leading `.fn` steps and `:field val` updates work only inside `->` (since methods and struct updates are receiver-first). Chained `.a.b` is rejected — write separate `.a` and `.b` steps. Outside `->`, always attach `.fn` to a target (`x.fn`, `Type.fn`, or `Protocol.fn`).

## `try` (Short-Circuiting `Result` Bindings)

`try [pat expr ...] body...` mirrors `let`, unwrapping each `(Ok pat)` and returning `(Error e)` immediately on the first failure. All error types in the chain must match the return type (use `.map_err` to unify different errors).

```sero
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
        Ok (p1.+ p2)

[ (sum_ports "80" "443") (sum_ports "80" "bad") ]
; => [ (Ok 523) (Error "not an integer") ]
```
