# 2. Values & Collections

All values in Sero are **immutable**. Operations on collections, strings, bytes, and structs always return new values.

| Literal | Example | Type |
|---|---|---|
| Integer | `0`, `-5`, `42`, `1,000` | `Int` |
| Float | `0.5`, `-3.14`, `1e5`, `-1.5e-3` | `Float` |
| String | `"hello"`, `"a\nb"` (`\n`, `\t`, `\r`, `\"`, `\\`, raw multi-line) | `Str` |
| Bytes | `"hi".to_bytes`, `Bytes.from_vec [72 105]` | `Bytes` |
| Boolean | `true`, `false` | `Bool` |
| Nil | `Nil` (side-effect return value, never null) | `Nil` |
| Symbol | `'add`, `'my_var` (`snake_case` by convention) | `Symbol` |
| Keyword | `:id`, `:username` | `Keyword` |
| Vector | `[1 2 3]` | `(Vec T)` or tuple `[T1 T2]` |
| List | `'(1 2 3)`, `(list 1 2 3)` | `(List T)` |
| Map | `Map.from [["a" 1]]`, `((Map Str Int).empty)` | `(Map K V)` |
| Struct | `{:name "alice" :age 30}` | `{:name Str :age Int}` / `Struct` |

## Strings & `format`

Strings are UTF-8; indexing and `.count` operate on **Unicode runes**. Use `format` for compile-time-checked `{}` interpolation (every argument must implement `ToStr`; escape literal braces with `{{` / `}}`).

```clojure
def s "café"
s.count                      ; => 4 (runes)
"--dry-run".starts_with? "--" ; => true
"a=1=2".split_once "="       ; => (Some [ "a" "1=2" ])
"8080".parse_int             ; => (Some 8080)
",".join ["a" "b" "c"]       ; => "a,b,c"

format "user={} count={} {{raw}}" "alice" 3 ; => "user=alice count=3 {raw}"
```

## Bytes

`Bytes` is an immutable, zero-copy-sliceable byte sequence (used for binary data and `core/cmd` stdio). Convert to/from `Str` explicitly with `.to_bytes`, `.to_utf8`, or `.to_utf8_lossy`.

```clojure
def b ("hello".to_bytes)
b.count                      ; => 5
b.nth 0                      ; => (Some 104)
b.slice 1 4                  ; => (Some <"ell">)
b.to_utf8                    ; => (Ok "hello")

Bytes.from_vec [72 105]      ; => (Ok <"Hi">) — errors on values outside 0..255
```

## Vectors (`Vec`)

Vectors (`[...]`) are immutable, O(1)-indexed sequences. `.conj` **appends** to the end; `.peek` / `.pop` operate on the end.

```clojure
def v [10 20 30]
v.count                      ; => 3
v.empty?                     ; => false
v.nth 1                      ; => (Some 20)
v.conj 40                    ; => [ 10 20 30 40 ] (v is unchanged)
v.assoc 1 99                 ; => (Some [ 10 99 30 ])
v.subvec 1 3                 ; => (Some [ 20 30 ])
v.map (fn [x] (x.* 2))       ; => [ 20 40 60 ]
v.filter (fn [x] (x.> 15))   ; => [ 20 30 ]
v.reduce 0 Int.+             ; => 60
v.to_list                    ; => ( 10 20 30 )
```

## Lists (`List`)

Lists are immutable sequential collections used for head/tail recursion and Lisp ASTs. `.conj` **prepends** to the front; `.peek` / `.pop` operate on the front.

```clojure
def xs (list 10 20 30)
xs.count                     ; => 3
xs.first                     ; => (Some 10)
xs.rest                      ; => ( 20 30 )
xs.conj 5                    ; => ( 5 10 20 30 )
xs.map (fn [x] (x.+ 1))      ; => ( 11 21 31 )
xs.filter (fn [x] (x.> 15))  ; => ( 20 30 )
xs.reduce 0 Int.+            ; => 60
xs.to_vec                    ; => [ 10 20 30 ]
```

## Maps (`Map`)

Maps (`(Map K V)`) are immutable hash-bucketed key/value collections requiring `Hash K` (which implies `Eq K`). Construct them with `Map.empty`, `((Map K V).empty)`, or `Map.from`:

```clojure
def m (Map.from [["a" 1] ["b" 2]])
def m2 (m.assoc "c" 3)
def m3 (m2.dissoc "a")
[ (m.count) (m2.get "c") (m3.has? "a") ] ; => [ 2 (Some 3) false ]
```

## Numbers (`Int`, `Float`), Booleans & Unnamed Structs

Arithmetic, equality (`Eq.=`), ordering (`Ord`), and boolean negation live as methods and protocol methods (use value-first dot sugar like `a.+ b` and `a.= b`, or qualified `Int.+` / `Eq.=` in higher-order positions). Float literals require digits on both sides of `.` (`0.5`, `3.0`) or scientific notation (`1e5`, `-1.5e-3`):

```clojure
10.- 3                       ; => 7  (also +, *, <, <=, >, >=, abs, neg, to_float)
10.quot 3                    ; => (Some 3) — None on divide-by-zero (also rem, mod)
(3.5./ 2.0).to_int           ; => (Some 1) (None on NaN / Inf / out-of-range)
"3.14".parse_float           ; => (Some 3.14)
true.not                     ; => false
{:b "x" :a 1}.entries        ; => ( [ :a 1 ] [ :b "x" ] ) (sorted by key)
```

For the full method list, see [Built-ins & Prelude](../std/builtins.md).
