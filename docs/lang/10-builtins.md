# 10. Built-in Reference

## Built-in Functions & Types (`LoadBuiltins`)

| Name | Signature / Purpose |
|---|---|
| `+` | `(Fn [..Int] Int)` — integer addition |
| `Eq` | Built-in `protocol Eq [a]` declaring `anno = [a a] Bool`, pre-implemented for `Int`, `Str`, `Bool`, `Nil`, `Symbol`, `Keyword`, `(List a) where (Eq a)`, `(Vec a) where (Eq a)`, unnamed `Struct`, `Expr`, and unions whose variants satisfy `Eq` (`Ok`/`Err` impls in [core/types.x](../../core/types.x)); extensible via `impl Eq MyType` |
| `=` | `(Fn [a a ..a] Bool where (Eq a))` — variadic (2+-arg) constrained polymorphic equality delegating pairwise to `Eq.=` (`= 1 1 1`, message `x.= y`, bound `1.=`, unbound `Int.=` / `Eq.=`, and passing `=` to 2+-arg or variadic higher-order functions) |
| `concat` | `(Fn [..Str] Str)` — string concatenation |
| `str` | `(Fn [..Any] Str)` — stringify and concatenate values |
| `car` | `(Fn [(List a)] (Maybe a))` — first element of a list (or `nil` if empty) |
| `cdr` | `(Fn [(List a)] (List a))` — rest of a list |
| `cons` | `(Fn [a (List a)] (List a))` — prepend element to a list |
| `append` | `(Fn [..(List a)] (List a))` — concatenate lists |
| `print` | `(Fn [..Any] Nil)` — print values without a trailing newline |
| `println` | `(Fn [..Any] Nil)` — print values with a trailing newline |
| `Any` | Universal top type accepting all runtime values |
| `Expr` | Union of `Nil`, `Int`, `Str`, `Bool`, `Symbol`, `Keyword`, `List`, `Vec`, `Struct` |

## Auto-Imported from `core/` in the REPL

- **Macros** ([core/macros.x](../../core/macros.x)): `cond`, `->`, `->>`
- **Types & Aliases** ([core/types.x](../../core/types.x)): `Maybe`, `Result`, `Ok`, `Err`
