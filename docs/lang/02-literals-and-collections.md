# 2. Literals & Collections

| Kind | Examples | Type |
|---|---|---|
| Integer | `0`, `42` | `Int` |
| String | `"hello world"` | `Str` |
| Boolean | `true`, `false` | `Bool` |
| Nil | `nil` | `Nil` |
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
v.get 1         ; -> 20 (Maybe Int; nil if out of bounds)
v.push 40       ; -> [ 10 20 30 40 ] (v remains [ 10 20 30 ])
v.set 1 99      ; -> [ 10 99 30 ] (Maybe (Vec Int); nil if out of bounds)
```
