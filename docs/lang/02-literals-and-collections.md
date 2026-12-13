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

## Core `List` Type Functions

Lists are immutable sequential collections with Clojure-aligned type functions (`count`, `nth`, `first`, `rest`, `last`, `conj` *(prepends)*, `peek` *(front)*, `pop` *(tail)*, `concat`, `reverse`, `take`, `drop`, `to_vec`, `map`, `filter`, `reduce`, `each`) and `Empty.empty?` from [core/list.sr](../../core/list.sr):

```lisp
let xs (list 10 20 30)
xs.count                        ; -> 3
xs.first                        ; -> (Some 10)
xs.rest                         ; -> ( 20 30 )
xs.conj 5                       ; -> ( 5 10 20 30 ) (prepends; xs remains ( 10 20 30 ))
xs.map (fn [x] (+ x 1))         ; -> ( 11 21 31 )
xs.filter (fn [x] (x.> 15))     ; -> ( 20 30 )
xs.reduce 0 +                   ; -> 60
xs.each (fn [x] (println (x.to_str))) ; prints 10, 20, 30 -> Nil (with import core/io [println])
xs.to_vec                       ; -> [ 10 20 30 ]
```

## Core `Vec` Type Functions

Vectors are immutable, dynamically sized indexed sequences with built-in Clojure-aligned type functions (`count`, `nth`, `assoc`, `conj`, `first`, `rest`, `last`, `peek`, `pop`, `concat`, `reverse`, `take`, `drop`, `subvec`, `to_list`, `map`, `filter`, `reduce`, `each`) and `Empty.empty?` from [core/vec.sr](../../core/vec.sr):

```lisp
let v [10 20 30]
v.count                         ; -> 3
v.empty?                        ; -> false
[].empty?                       ; -> true
v.nth 1                         ; -> (Some 20) (Option Int; None if out of bounds)
v.conj 40                       ; -> [ 10 20 30 40 ] (v remains [ 10 20 30 ])
v.assoc 1 99                    ; -> (Some [ 10 99 30 ]) (Option (Vec Int); None if out of bounds)
v.subvec 1 3                    ; -> (Some [ 20 30 ])
v.map (fn [x] (x.* 2))          ; -> [ 20 40 60 ]
v.filter (fn [x] (x.> 15))      ; -> [ 20 30 ]
v.reduce 0 +                    ; -> 60
v.each (fn [x] (println (x.to_str))) ; prints 10, 20, 30 -> Nil (with import core/io [println])
v.to_list                       ; -> ( 10 20 30 )
```

## Core `Str`, `Int`, `Bool`, and `Struct` Type Functions

Built-in primitives and unnamed structs expose type functions via dot-selectors (nominal `type`/`struct` wrappers never inherit them):

```lisp
"café".count                ; -> 4 (Unicode rune count)
"--dry-run".starts_with? "--" ; -> true
"--env=A=B".split_once "="  ; -> (Some [ "--env" "A=B" ]) (Option [Str Str])
"8080".parse_int            ; -> (Some 8080) (Option Int; None on invalid int)
10.- 3                      ; -> 7  (also +, *, quot, rem, mod, <, <=, >, >=, abs, neg)
true.not                    ; -> false
{:a 1 :b "x"}.entries       ; -> ( [ :a 1 ] [ :b "x" ] ) (sorted by key)
```
