# 3. Variables & Control Flow

## `let`

Binds a symbol or **irrefutable pattern** in the current scope (and exports all bound names automatically when at module top level). Supported irrefutable patterns include symbols, wildcards (`_`), struct patterns (`{:field pat ...}` on nominal or unnamed structs, arbitrarily nested), fixed-length tuples (`[a b]`), and exact nominal wrappers (`(Flags items)`):

```lisp
let name "alice"
let greeting
    if (= name "alice") "Yo" "Hello"

let {:args a :flags fl :kwargs kw} (parse_args raw)
let {:profile {:city c}} user
let [k v] ["env" "prod"]
let (Flags items) fl
let _ (println "ignored")        ; with import core/io [println]
```

Refutable patterns (literals, union variants, dynamic `(Vec T)`) are rejected statically in `let` — use `match` for those.

## `local`

Introduces a fresh child lexical scope with sequential multi-binding pairs `[pat1 expr1, pat2 expr2 ...]` followed by one or more body expressions (returning the last value). Outer variables may be shadowed, while duplicate names in the same `local` vector are rejected. Supports the same irrefutable destructuring patterns as `let`, making it ideal inside `if` branches without leaking bindings:

```lisp
if (tok.starts_with? "-")
    local [short_rest (tok.trim_prefix "-")]
        and ((short_rest.starts_with? "=").not) ((starts_with_digit? short_rest).not)
    false

local [x 10
       y (+ x 5)
       {:name n} user]
    format "{}:{}" n (+ x y)
```

## `do`

Evaluates a sequence of expressions in order and returns the last value. `do` intentionally does **not** open a new scope so macros can expand into multiple top-level definitions:

```lisp
do
    let x 10
    + x 5
```

## `if`

Evaluates a strict `Bool` condition and branches (non-`Bool` conditions are rejected statically). The else branch is optional only when the then-branch has type `Nil` (returning `Nil` when the condition is `false`):

```lisp
if (= 1 2) "yes" "no"
if debug (println "debug mode")
```

## `cond`, `and`, `or`, `->`, and `->>`

Multi-branch `cond` (with `else` catch-all support, or returning `Nil` for side-effecting branches), short-circuiting `and`/`or`, and pipeline threading macros `->` (thread-first) and `->>` (thread-last) are provided in [core/macros.sr](../../core/macros.sr) (auto-imported in the REPL):

```lisp
cond
    (= x 1) "first"
    (= x 2) "second"
    else "other"

-> u
    :id 2
    :username "alice"
    .greet "hello"
    shout

-> u
    :profile
    :city

-> [1 2]
    .conj 3
    .conj 4
    .count

->> (list 1 2 3)
    map Int.show
    reduce (fn [a b] (a.concat b)) ""
```

Inside `->`, leading `.fn` steps desugar directly to value-first type/protocol function calls (`(.push_arg "-s")` → `((. x push_arg) "-s")`, `.run` → `((. x run))`), mirroring `:field` threading for struct fields. Outside `->`, a standalone `.fn` without an attached target is rejected statically by the typechecker.
