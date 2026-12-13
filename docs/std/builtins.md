# Built-ins & Prelude

Everything on this page is **available automatically in every `.sr` file and the REPL** — no `import` needed.

## Global Built-in Functions

| Function | Signature | Behavior |
|---|---|---|
| `+` | `(Fn [..Int] Int)` | Variadic integer addition (`+ 1 2 3`) |
| `=` | `(Fn [a a ..a] Bool where (Eq a))` | Variadic (2+) structural equality via `Eq.=` |
| `bytes` | `(Fn [(Vec Int)] (Result Bytes Str))` | Construct `Bytes` from integer byte values (`0..255`) |
| `source_loc` | `(Fn [Expr] {:line Int :col Int})` | Source `{:line :col}` of an AST node (for macros) |
| `gensym` | `(Fn [Str] Symbol)` | Unique lowercase symbol for macro hygiene |

## Prelude Macros (`core`)

| Macro | Purpose |
|---|---|
| `cond` | Multi-way `Bool` conditional with optional `else` |
| `and` / `or` | Variadic, short-circuiting logical ops over strict `Bool` |
| `->` / `->>` | Thread-first (`.fn`, `:key`, fn) and thread-last pipelines |
| `derive` | Generate `Eq` and/or `ToStr` impls (`derive [Eq ToStr]`) |
| `format` | Compile-time `{}` string interpolation via `ToStr` (`{{`/`}}` escapes) |
| `try` | Short-circuiting `Result` bindings (`try [x expr ...] body`) |

## Built-in & Prelude Protocols

| Protocol | Method | Pre-implemented For |
|---|---|---|
| `Eq [a]` | `= [a a] Bool` | `Int`, `Str`, `Bytes`, `Bool`, `Nil`, `Symbol`, `Keyword`, `(List a)`, `(Vec a)`, unnamed `Struct`, `Option`, `Result`, `Utf8Error`, `Expr`, `Eq`-only `Union`s; opt in on nominal types via `impl Eq` or `derive [Eq]` |
| `ToStr [a]` | `to_str [a] Str` | Same built-ins as `Eq` (`Str.to_str` is identity/unquoted); opt in via `impl ToStr` or `derive [ToStr]` |
| `Empty [a]` | `empty? [a] Bool` | `(List a)`, `(Vec a)`, `Str`, `Bytes`, unnamed `Struct` |

## `Option` & `Result`

Prelude enums: `enum Option [a]` (`None`, `Some a`) and `enum Result [t e]` (`Ok t`, `Error e`).

| Type Function | Signature | Behavior |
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

## `Int` & `Bool`

| Type Function | Signature | Behavior |
|---|---|---|
| `Int.+` / `-` / `*` | `[Int Int] Int` | Binary addition, subtraction, multiplication |
| `Int.quot` / `rem` / `mod` | `[Int Int] (Option Int)` | Truncating division, remainder, divisor-sign mod (`None` on `/ 0`) |
| `Int.<` / `<=` / `>` / `>=` | `[Int Int] Bool` | Ordering comparisons |
| `Int.abs` / `neg` | `[Int] Int` | Absolute value and negation |
| `Bool.not` | `[Bool] Bool` | Logical negation |

## `Str`

All indices and `.count` operate on **Unicode runes**.

| Type Function | Signature | Behavior |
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
| `parse_int` | `[Str] (Option Int)` | Strict base-10 integer parse |
| `to_bytes` | `[Str] Bytes` | UTF-8 byte sequence |

## `Bytes` & `Utf8Error`

`Utf8Error` is a prelude `struct Utf8Error {:offset Int}` with `Utf8Error.message : [Utf8Error] Str`.

| Type Function | Signature | Behavior |
|---|---|---|
| `count` | `[Bytes] Int` | Byte length |
| `nth` | `[Bytes Int] (Option Int)` | O(1) byte at index (`0..255`) |
| `slice` | `[Bytes Int Int] (Option Bytes)` | O(1) zero-copy half-open slice `[start, end)` |
| `concat` | `[Bytes Bytes] Bytes` | Binary concatenation |
| `index_of` | `[Bytes Bytes] (Option Int)` | First byte offset of subsequence |
| `to_utf8` | `[Bytes] (Result Str Utf8Error)` | Strict UTF-8 decode |
| `to_utf8_lossy` | `[Bytes] Str` | UTF-8 decode replacing invalid bytes with `U+FFFD` |

## `Vec` & `List`

Both are immutable. `Vec.conj` **appends** (and `peek`/`pop` work on the end); `List.conj` **prepends** (and `peek`/`pop` work on the front).

| Type Function | `Vec` Signature | `List` Signature | Behavior |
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
| `to_list` / `to_vec` | `[(Vec a)] (List a)` | `[(List a)] (Vec a)` | Convert between `Vec` and `List` |

## `Symbol`, `Keyword` & `Struct`

| Type Function / Constructor | Signature | Behavior |
|---|---|---|
| `Symbol.name` / `Keyword.name` | `[Symbol] Str` / `[Keyword] Str` | Name string (`Keyword.name` strips leading `:`) |
| `Struct.entries` / `Struct.count` | `[Struct] (List [Keyword Expr])` / `[Struct] Int` | Sorted `[key val]` pairs and field count on unnamed `Struct` |
| `Symbol` / `Keyword` / `Struct` | `[Str] Symbol` / `[Str] Keyword` / `[(List [Keyword Expr])] Struct` | Dynamic AST constructors (for macros) |

```clojure
[ ('foo.name) (:bar.name) ({:b 2 :a 1}.count) ] ; => [ "foo" "bar" 2 ]
```
