# 3. Variables & Control Flow

## `let`

Binds a symbol in the current scope (and exports it automatically when at module top level):

```lisp
let name "alice"
let greeting
    if (= name "alice") "Yo" "Hello"
```

## `do`

Evaluates a sequence of expressions in order and returns the last value:

```lisp
do
    let x 10
    + x 5
```

## `if`

Evaluates the predicate and branches. Only `false` and `nil` are falsy; all other values (including `0` and `""`) are truthy. The else branch is optional (returns `nil` when omitted):

```lisp
if (= 1 2) "yes" "no"
if nil "only-when-truthy"
```

## `cond`, `->`, and `->>`

Multi-branch `cond` and pipeline threading macros `->` (thread-first) and `->>` (thread-last) are provided in [core/macros.x](../../core/macros.x) (auto-imported in the REPL):

```lisp
cond
    (= 1 2) "first"
    (= 1 3) "second"
    (= 1 1) "matched"

-> u
    :id 2
    :username "alice"
    User.greet "hello"
    shout

-> u
    :profile
    :city

->> (list 1 2 3)
    map Int.show
    reduce concat ""
```
