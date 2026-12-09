# 2. Literals & Collections

| Kind | Examples | Type |
|---|---|---|
| Integer | `0`, `42` | `Int` |
| String | `"hello world"`, `"line1\nline2"` (supports `\n`, `\t`, `\r`, `\"`, `\\`, plus raw multi-line strings) | `Str` |
| Boolean | `true`, `false` | `Bool` |
| Nil | `Nil` | `Nil` |
| Symbol | `add`, `my_var`, `+` (`snake_case` by convention) | `Symbol` |
| Keyword | `:id`, `:username` | `Keyword` |
| Vector | `[1 2 3]` | `Vec` / tuple `[T1 T2]` |
| List | `'(1 2 3)`, `(list 1 2 3)` | `List` |
| Struct | `{:name "alice" :age 30}` | `Struct` |

## Core `Vec` Messages

Vectors are immutable, dynamically sized indexed sequences with built-in messages (`len`, `get`, `set`, `push`) and `Empty.empty?` from [core/vec.x](../../core/vec.x):

```lisp
let v [10 20 30]
v.len           ; -> 3
v.empty?        ; -> false
[].empty?       ; -> true
v.get 1         ; -> (Some 20) (Option Int; None if out of bounds)
v.push 40       ; -> [ 10 20 30 40 ] (v remains [ 10 20 30 ])
v.set 1 99      ; -> (Some [ 10 99 30 ]) (Option (Vec Int); None if out of bounds)
```

## Core `Str`, `Int`, `Bool`, and `Struct` Messages

Built-in primitives and unnamed structs expose inherent messages via dot-selectors (nominal `type`/`struct` wrappers never inherit them):

```lisp
"café".count                ; -> 4 (Unicode rune count)
"--dry-run".starts_with? "--" ; -> true
"--env=A=B".split_once "="  ; -> (Some [ "--env" "A=B" ]) (Option [Str Str])
"8080".parse_int            ; -> (Some 8080) (Option Int; None on invalid int)
10.- 3                      ; -> 7  (also +, *, quot, rem, mod, <, <=, >, >=, abs, neg)
true.not                    ; -> false
{:a 1 :b "x"}.entries       ; -> ( [ :a 1 ] [ :b "x" ] ) (sorted by key)
```
