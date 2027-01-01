# Built-ins & Prelude

Everything on this page is **available automatically in every `.sr` file and the REPL** — no `import` needed.

## Global & Prelude Functions

| Function | Signature | Behavior |
|---|---|---|
| `print` / `println` | `[a] Nil where (ToStr a)` | Write `x.to_str` to stdout without / with trailing newline (also re-exported from `core/io`) |
| `eprint` / `eprintln` | `[a] Nil where (ToStr a)` | Write `x.to_str` to stderr without / with trailing newline (also re-exported from `core/io`) |
| `hash_combine` | `(Fn [Int Int] Int)` | Mix two hash values (for manual `Hash` impls) |
| `source_loc` | `(Fn [Expr] {:line Int :col Int})` | Source `{:line :col}` of an AST node (for macros) |
| `gensym` | `(Fn [Str] Symbol)` | Unique lowercase symbol for macro hygiene |

## Prelude Macros (`core`)

| Macro | Purpose |
|---|---|
| `cond` | Multi-way strict `Bool` conditional with optional final `true` default |
| `and` / `or` | Variadic, short-circuiting logical ops over strict `Bool` |
| `->` / `->>` | Thread-first (call lists, `.fn` steps) and thread-last pipelines |
| `get_in` / `assoc_in` | Nested struct field read and immutable update along a literal `[:a :b]` path |
| `update` / `update_in` | Immutable struct field transform via a 1-arg function (`update u :age f`, `update_in u [:a :b] f`) |
| `derive` | Generate `Eq`, `Hash`, `Ord`, and/or `ToStr` impls (`derive [Eq Hash Ord ToStr]`) |
| `format` | Compile-time `{}` string interpolation via `ToStr` (`{{`/`}}` escapes) |
| `try` | Short-circuiting `Result` bindings (`try [x expr ...] body`) |
| `dbg` | Evaluate `expr` once, print `[line:col] <label or expr> = <val>` to stderr via `ToStr`, and return `val` (`dbg expr` or `dbg expr label`) |

## Built-in & Prelude Protocols

| Protocol | Methods | Pre-implemented For |
|---|---|---|
| `Eq [a]` | `= [a a] Bool` | `Int`, `Float` (IEEE 754: `NaN = NaN` is `false`), `Str`, `Bytes`, `Bool`, `Nil`, `Symbol`, `Keyword`, `(List a)`, `(Vec a)`, `(Map k v)`, unnamed `Struct`, `Ordering`, `Option`, `Result`, `Utf8Error`, `MacroError`, `Expr`, `Eq`-only `Union`s; opt in via `impl Eq` or `derive [Eq]` |
| `Ord [a]` *(where `Eq a`)* | `cmp [a a] Ordering`, defaulted `<`, `<=`, `>`, `>=` (`[a a] Bool`), `min`, `max` (`[a a] a`) | `Int`, `Float` (total order: `NaN < -Inf`, `NaN.cmp NaN = Equal`), `Str`, `Bytes`, `Bool`, `Nil`, `Symbol`, `Keyword`, `(List a)`, `(Vec a)`, unnamed `Struct`, `Ordering`, `Option`, `Result`, `Utf8Error`, `Expr`, `Ord`-only `Union`s; opt in via `impl Ord` or `derive [Ord]` |
| `Hash [a]` *(where `Eq a`)* | `hash [a] Int` | `Int`, `Str`, `Bytes`, `Bool`, `Nil`, `Symbol`, `Keyword`, `(List a)`, `(Vec a)`, unnamed `Struct`, `Ordering`, `Option`, `Result`, `Utf8Error`, `Hash`-only `Union`s (not `Float` or `Map`); opt in via `impl Hash` or `derive [Hash]` |
| `ToStr [a]` | `to_str [a] Str` | All built-ins above (including `MacroError`) plus `Map` (`Map{...}` sorted display) and `ToStr`-only `Union`s (`Str.to_str` is identity/unquoted); opt in via `impl ToStr` or `derive [ToStr]` |
| `Empty [a]` | `empty? [a] Bool` | `(List a)`, `(Vec a)`, `(Map k v)`, `Str`, `Bytes`, unnamed `Struct` |

## `Option`, `Result` & `Ordering`

Prelude enums: `enum Option [a]` (`None`, `Some a`), `enum Result [t e]` (`Ok t`, `Error e`), and `enum Ordering` (`Less`, `Equal`, `Greater`).

| Method | Signature | Behavior |
|---|---|---|
| `Option.some?` / `none?` | `[(Option a)] Bool` | Variant predicates |
| `Option.unwrap_or` | `[(Option a) a] a` | Value or default |
| `Option.map` | `[(Option a) (Fn [a] b)] (Option b)` | Transform `Some` value |
| `Option.and_then` | `[(Option a) (Fn [a] (Option b))] (Option b)` | Chain fallible step |
| `Option.ok_or` | `[(Option a) e] (Result a e)` | Convert `None` to `(Error e)` |
| `Result.ok?` / `error?` | `[(Result t e)] Bool` | Variant predicates |
| `Result.unwrap_or` | `[(Result t e) t] t` | Value or default |
| `Result.map` | `[(Result t e) (Fn [t] u)] (Result u e)` | Transform `Ok` value |
| `Result.and_then` | `[(Result t e) (Fn [t] (Result u e))] (Result u e)` | Chain fallible step |
| `Result.map_err` | `[(Result t e) (Fn [e] f)] (Result t f)` | Transform `Error` value |

## `Int`, `Float` & `Bool`

| Method | Signature | Behavior |
|---|---|---|
| `Int.+` / `-` / `*` | `[Int Int] Int` | Binary addition, subtraction, multiplication |
| `Int.quot` / `rem` / `mod` | `[Int Int] (Option Int)` | Truncating division, remainder, divisor-sign mod (`None` on `/ 0`) |
| `Int.<` / `<=` / `>` / `>=` | `[Int Int] Bool` | Ordering comparisons (also implements `Ord`) |
| `Int.abs` / `neg` | `[Int] Int` | Absolute value and negation |
| `Int.to_float` | `[Int] Float` | Convert `Int` to IEEE 754 `Float` |
| `Float.+` / `-` / `*` / `/` | `[Float Float] Float` | IEEE 754 arithmetic (`/` produces `±Inf` / `NaN` on `0.0`) |
| `Float.abs` / `neg` | `[Float] Float` | Absolute value and negation |
| `Float.floor` / `ceil` / `round` | `[Float] Float` | Rounding to nearest integral `Float` |
| `Float.nan?` / `inf?` | `[Float] Bool` | IEEE `NaN` / `±Inf` predicates |
| `Float.to_int` | `[Float] (Option Int)` | Truncate toward zero (`None` on `NaN`, `±Inf`, or out-of-range) |
| `Bool.not` | `[Bool] Bool` | Logical negation |

## `Str`

All indices and `.count` operate on **Unicode runes**.

| Method | Signature | Behavior |
|---|---|---|
| `count` | `[Str] Int` | Unicode rune count |
| `starts_with?` / `ends_with?` / `includes?` | `[Str Str] Bool` | Prefix, suffix, substring check |
| `blank?` | `[Str] Bool` | `true` if empty or whitespace-only |
| `trim` / `trim_prefix` / `trim_suffix` | `[Str] Str` / `[Str Str] Str` | Strip whitespace or affix |
| `replace` | `[Str Str Str] Str` | Replace all occurrences (`s.replace old new`) |
| `split` / `split_once` / `split_lines` | `[Str Str] (Vec Str)` / `[Str Str] (Option [Str Str])` / `[Str] (Vec Str)` | Split all, first, or `\r?\n` lines |
| `subs` | `[Str Int Int] (Option Str)` | Half-open rune slice `[start, end)` (`None` if out of bounds) |
| `upper_case` / `lower_case` | `[Str] Str` | Case conversion |
| `concat` | `[Str Str] Str` | Binary concatenation |
| `index_of` | `[Str Str] (Option Int)` | First rune index (`None` if absent) |
| `join` | `[Str (Vec Str)] Str` | Join vector with receiver separator (`",".join xs`) |
| `reverse` | `[Str] Str` | Rune-safe reversal |
| `parse_int` / `parse_float` | `[Str] (Option Int)` / `[Str] (Option Float)` | Strict base-10 `Int` or finite IEEE `Float` parse |
| `Str.from_codepoint` | `[Int] (Option Str)` | Static method: single-rune string from Unicode scalar (`None` on surrogate / out-of-range) |
| `to_bytes` | `[Str] Bytes` | UTF-8 byte sequence |

## `Bytes`, `Utf8Error` & `MacroError`

- `Utf8Error` is a prelude `struct Utf8Error {:offset Int}` with `Utf8Error.message : [Utf8Error] Str`.
- `MacroError` is a prelude `struct MacroError {:msg Str :at Expr}` (with built-in `Eq` and `ToStr`) returned inside `(Error [(MacroError ...) ...])` from fallible `defmacro` definitions (`(Result Expr (Vec MacroError))`); omitting `:at` defaults to `Nil` and pins the macro call site (`&form`).

| Method | Signature | Behavior |
|---|---|---|
| `Bytes.from_vec` | `[(Vec Int)] (Result Bytes Str)` | Static method: build `Bytes` from integer byte values (`0..255`) |
| `count` | `[Bytes] Int` | Byte length |
| `nth` | `[Bytes Int] (Option Int)` | O(1) byte at index (`0..255`) |
| `slice` | `[Bytes Int Int] (Option Bytes)` | O(1) zero-copy half-open slice `[start, end)` |
| `concat` | `[Bytes Bytes] Bytes` | Binary concatenation |
| `index_of` | `[Bytes Bytes] (Option Int)` | First byte offset of subsequence |
| `to_utf8` | `[Bytes] (Result Str Utf8Error)` | Strict UTF-8 decode |
| `to_utf8_lossy` | `[Bytes] Str` | UTF-8 decode replacing invalid bytes with `U+FFFD` |

## `Vec` & `List`

Both are immutable. `Vec.conj` **appends** (and `peek`/`pop` work on the end); `List.conj` **prepends** (and `peek`/`pop` work on the front).

| Method | `Vec` Signature | `List` Signature | Behavior |
|---|---|---|---|
| `count` | `[(Vec a)] Int` | `[(List a)] Int` | Element count |
| `nth` | `[(Vec a) Int] (Option a)` | `[(List a) Int] (Option a)` | Indexed lookup (`None` out of bounds) |
| `conj` | `[(Vec a) a] (Vec a)` | `[(List a) a] (List a)` | Append (`Vec`) / prepend (`List`) |
| `first` / `last` | `[(Vec a)] (Option a)` | `[(List a)] (Option a)` | First / last element |
| `rest` | `[(Vec a)] (Vec a)` | `[(List a)] (List a)` | Tail (empty if empty) |
| `peek` / `pop` | `[(Vec a)] (Option a)` / `(Option (Vec a))` | `[(List a)] (Option a)` / `(Option (List a))` | Stack ops (`None` if empty) |
| `concat` / `reverse` | `[(Vec a) (Vec a)] (Vec a)` / `[(Vec a)] (Vec a)` | `[(List a) (List a)] (List a)` / `[(List a)] (List a)` | Concatenate / reverse |
| `take` / `drop` | `[(Vec a) Int] (Vec a)` | `[(List a) Int] (List a)` | Take / drop `n` elements (clamped) |
| `map` | `[(Vec a) (Fn [a] b)] (Vec b)` | `[(List a) (Fn [a] b)] (List b)` | Eager map |
| `filter` | `[(Vec a) (Fn [a] Bool)] (Vec a)` | `[(List a) (Fn [a] Bool)] (List a)` | Eager filter |
| `reduce` | `[(Vec a) b (Fn [b a] b)] b` | `[(List a) b (Fn [b a] b)] b` | Left fold (`xs.reduce init f`) |
| `each` | `[(Vec a) (Fn [a] Nil)] Nil` | `[(List a) (Fn [a] Nil)] Nil` | Eager side-effecting iteration |
| `assoc` / `subvec` | `[(Vec a) Int a] (Option (Vec a))` / `[(Vec a) Int Int] (Option (Vec a))` | — | Update index / half-open slice (`Vec` only) |
| `sort` / `sort_by` | `[(Vec a)] (Vec a) where (Ord a)` / `[(Vec a) (Fn [a a] Ordering)] (Vec a)` | — | Immutable stable sort (`Vec` only) |
| `to_list` / `to_vec` | `[(Vec a)] (List a)` | `[(List a)] (Vec a)` | Convert between `Vec` and `List` |

## `Map`

`(Map k v)` is an immutable hash-bucketed map. Keys must satisfy `Hash k` (which implies `Eq k`). Iteration order (`entries`/`keys`/`values`) is unspecified.

| Method | Signature | Behavior |
|---|---|---|
| `Map.empty` | `[] (Map k v) where (Hash k)` | Static method: empty map (also `((Map Str Int).empty)`) |
| `Map.from` | `[(Vec [k v])] (Map k v) where (Hash k)` | Static method: build map from `[k v]` pairs (last duplicate key wins) |
| `get` | `[(Map k v) k] (Option v) where (Hash k)` | Look up value by key |
| `has?` | `[(Map k v) k] Bool where (Hash k)` | Key membership check |
| `assoc` | `[(Map k v) k v] (Map k v) where (Hash k)` | Return updated map with `k -> v` |
| `dissoc` | `[(Map k v) k] (Map k v) where (Hash k)` | Return updated map without `k` |
| `entries` / `keys` / `values` | `[(Map k v)] (Vec [k v])` / `(Vec k)` / `(Vec v)` | Snapshot of pairs / keys / values (unspecified order) |
| `count` | `[(Map k v)] Int` | Entry count |
| `merge` | `[(Map k v) (Map k v)] (Map k v) where (Hash k)` | Merge two maps (right-hand map wins on key conflict) |

```sero
def m (Map.from [["a" 1] ["b" 2]])
def m2 (m.assoc "c" 3)
[ (m2.count) (m2.get "b") (m2.has? "z") ] ; => [ 3 (Some 2) false ]
```

## `Symbol`, `Keyword` & `Struct`

| Method / Constructor | Signature | Behavior |
|---|---|---|
| `Symbol.name` / `Keyword.name` | `[Symbol] Str` / `[Keyword] Str` | Name string (`Keyword.name` strips leading `:`) |
| `Struct.entries` / `Struct.count` | `[Struct] (List [Keyword Expr])` / `[Struct] Int` | Sorted `[key val]` pairs and field count on unnamed `Struct` |
| `Symbol` / `Keyword` / `Struct` | `[Str] Symbol` / `[Str] Keyword` / `[(List [Keyword Expr])] Struct` | Dynamic AST constructors (for macros) |

```sero
[ ('foo.name) (:bar.name) ({:b 2 :a 1}.count) ] ; => [ "foo" "bar" 2 ]
```
