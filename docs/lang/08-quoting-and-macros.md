# 8. Quoting & Macros

## Quote & Quasiquote

- `quote expr` or `'expr`: returns `expr` unevaluated as AST data (`Expr`).
- `` `(...) ``, `` `[...] ``, `` `{...} ``: builds list, vector, or struct AST templates:
  - `~expr` unquotes a single expression.
  - `~..expr` splices a sequence into a surrounding list or vector (`~..` in vectors accepts both `List` and `Vec`).

```clojure
let x 5
let q '(1 2 3)
let tmpl `(+ ~x 1)
let spliced `(a ~..(list 1 2) c)
let vec_ast `[0 ~x ~..[6 7]]
let map_ast `{:port ~x :label "web"}

[ (q.first) tmpl spliced vec_ast map_ast ]
```

## Defining Macros (`defmacro`)

Macros expand **before** static type checking and runtime evaluation. They receive unevaluated AST arguments, build a new AST form (using classic `(...)` inside quasiquote templates), and the expanded output is then statically type-checked.

```clojure
defmacro unless [condition ..body]
    `(if ~condition Nil (do ~..body))

let res (unless true Nil)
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
- **`gensym`:** `(gensym "tmp")` generates a unique lowercase symbol to avoid variable capture.
- **Dynamic AST constructors:** `(Symbol "Name")`, `(Keyword "field")`, and `(Struct (list [:a 'Int]))` synthesize AST nodes dynamically; `Struct.entries` inspects unnamed struct ASTs.

```clojure
defmacro with_loc [expr]
    let loc (source_loc &form)
    let tmp (gensym "val")
    `(local [~tmp ~expr]
        {:val ~tmp :line ~(loc :line) :col ~(loc :col)})

let r (with_loc (+ 20 22))
r :val ; => 42
```
