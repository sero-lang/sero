# 10. Built-in Reference

## Built-in Functions & Types (`LoadBuiltins`)

| Name | Signature / Purpose |
|---|---|
| `+` | `(Fn [..Int] Int)` — integer addition |
| `Eq` | Built-in `protocol Eq [a]` declaring `anno = [a a] Bool`, pre-implemented for `Int`, `Str`, `Bool`, `Nil`, `Symbol`, `Keyword`, `(List a) where (Eq a)`, `(Vec a) where (Eq a)`, unnamed `Struct`, `Expr`, and unions whose variants satisfy `Eq` (`Err` impl in [core/types.x](../../core/types.x)); extensible via `impl Eq MyType` |
| `=` | `(Fn [a a ..a] Bool where (Eq a))` — variadic (2+-arg) constrained polymorphic equality delegating pairwise to `Eq.=` (`= 1 1 1`, message `x.= y`, bound `1.=`, unbound `Int.=` / `Eq.=`, and passing `=` to 2+-arg or variadic higher-order functions) |
| `concat` | `(Fn [..Str] Str)` — string concatenation |
| `str` | `(Fn [..Any] Str)` — stringify and concatenate values |
| `car` | `(Fn [(List a)] (Maybe a))` — first element of a list (or `nil` if empty) |
| `cdr` | `(Fn [(List a)] (List a))` — rest of a list |
| `cons` | `(Fn [a (List a)] (List a))` — prepend element to a list |
| `append` | `(Fn [..(List a)] (List a))` — concatenate lists |
| `Vec.len` | `(Fn [(Vec a)] Int)` — number of elements in a vector (`v.len`) |
| `Vec.get` | `(Fn [(Vec a) Int] (Maybe a))` — indexed lookup (`v.get i`; `nil` if out of bounds) |
| `Vec.set` | `(Fn [(Vec a) Int a] (Maybe (Vec a)))` — immutable copy with index `i` updated (`v.set i x`; `nil` if out of bounds) |
| `Vec.push` | `(Fn [(Vec a) a] (Vec a))` — immutable copy with element appended (`v.push x`) |
| `print` | `(Fn [..Any] Nil)` — print values without a trailing newline |
| `println` | `(Fn [..Any] Nil)` — print values with a trailing newline |
| `Any` | Universal top type accepting all runtime values |
| `Expr` | Union of `Nil`, `Int`, `Str`, `Bool`, `Symbol`, `Keyword`, `List`, `Vec`, `Struct` |

## Auto-Imported from `core/` in the REPL

- **Macros** ([core/macros.x](../../core/macros.x)): `cond`, `->`, `->>`
- **Types & Aliases** ([core/types.x](../../core/types.x)): `Maybe`, `Result`, `Err`
- **Protocols** ([core/vec.x](../../core/vec.x)): `Empty` (`anno empty? [a] Bool`, implemented for `(Vec a)`)
