# 8. Quoting & Macros

## Quote & Quasiquote

- `quote expr` or `'expr`: returns `expr` unevaluated as AST data (`Expr`).
- `` `(...) ``, `` `[...] ``, `` `{...} ``: builds list, vector, or struct AST templates:
  - `~expr` unquotes a single expression.
  - `~..expr` splices a sequence into a surrounding list or vector (`~..` in vectors accepts both `List` and `Vec`).

```clojure
def x 5
def q '(1 2 3)
def tmpl `(Int.+ ~x 1)
def spliced `(a ~..(list 1 2) c)
def vec_ast `[0 ~x ~..[6 7]]
def map_ast `{:port ~x :label "web"}

[ (q.first) tmpl spliced vec_ast map_ast ]
```

## Defining Macros (`defmacro`)

Macros expand **before** static type checking and runtime evaluation. They receive unevaluated AST arguments (implicitly typed as `Expr`, with trailing `[..rest]` and `&form` typed as `(List Expr)`), must return either `Expr` (infallible) or `(Result Expr (Vec MacroError))` (fallible), and their bodies are statically type-checked at definition time just like `defn`. Build output AST forms using classic `(...)` inside quasiquote templates; the expanded output is then statically type-checked as well.

```clojure
defmacro unless [condition ..body]
    `(if ~condition Nil (do ~..body))

def res (unless true Nil)
res ; => Nil
```

Macros compose cleanly with `protocol` and `impl` — generated implementations are statically verified just like hand-written code:

```clojure
protocol Tagged [a]
    anno tag_str [a] Str

defmacro derive_tagged [type_name prefix]
    `(impl Tagged ~type_name
        (defn tag_str [x] (format "{}{}" ~prefix (unwrap x))))

type OrderId Int
derive_tagged OrderId "ORD-"

(OrderId 42).tag_str ; => "ORD-42"
```

## Call-Site Reflection & Hygiene

- **`&form` & `source_loc`:** Every `defmacro` body implicitly receives `&form` bound to the unevaluated call list. `(source_loc &form)` returns `{:line Int :col Int}`, allowing macros like `core/testing`'s `eq` to bake call-site coordinates into expanded code at zero runtime cost.
- **`&doc`:** Every `defmacro` body implicitly receives `&doc : (Option Str)` bound to `(Some text)` when a `;;` doc comment immediately precedes the macro call, or `None` otherwise (the `(doc ...)` form remains in place so expanded declarations also retain their docs for LSP hover).
- **`gensym`:** `(gensym "tmp")` generates a unique lowercase symbol to avoid variable capture.
- **Dynamic AST constructors:** `(Symbol "Name")`, `(Keyword "field")`, and `(Struct (list [:a 'Int]))` synthesize AST nodes dynamically; `Struct.entries` inspects unnamed struct ASTs.

```clojure
defmacro with_loc [expr]
    def loc (source_loc &form)
    def tmp (gensym "val")
    `(let [~tmp ~expr]
        {:val ~tmp :line ~(:line loc) :col ~(:col loc)})

def r (with_loc (20.+ 22))
:val r ; => 42
```

## Custom Macro Errors (`MacroError`)

Fallible macros return `(Result Expr (Vec MacroError))` using the prelude `struct MacroError {:msg Str :at Expr}` (which implements `Eq` and `ToStr`):

- Return `(Ok expanded_expr)` on success.
- Return `(Error [(MacroError {:msg "..." :at offending_node}) ...])` to report one or more Phase 1 diagnostics at once (CLI prints each error line; `sero lsp` shows a separate squiggle spanning each `:at` node).
- Omitting `:at` (`MacroError {:msg "..."}`) defaults to `Nil` and pins the diagnostic to the macro call site (`&form`).
- Helper `defn`s returning `(Result a (Vec MacroError))` compose with `try` inside `defmacro` and can be unit-tested directly in `sero test`.

```clojure
defmacro pair_ints [a b]
    match [a b]
        [(Int x) (Int y)]
            Ok `[~x ~y]
        [(Int _) bad]
            Error [(MacroError {:msg "second argument must be an Int literal" :at bad})]
        [bad (Int _)]
            Error [(MacroError {:msg "first argument must be an Int literal" :at bad})]
        [bad1 bad2]
            Error [
                (MacroError {:msg "first argument must be an Int literal" :at bad1})
                (MacroError {:msg "second argument must be an Int literal" :at bad2})
            ]

pair_ints 10 20 ; => [ 10 20 ]
```
