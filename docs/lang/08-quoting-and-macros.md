# 8. Quoting & Macros

## Quotes, Quasiquote & `eval`

- `quote expr` or `'expr`: returns `expr` unevaluated.
- `` `(...) ``, `` `[...] ``, `` `{...} ``: quasiquote — builds list, vector, or struct AST templates where `~expr` unquotes a single value and `~..expr` splices a sequence into a surrounding list or vector (`~..` in vectors accepts both `List` and `Vec`).
- `eval expr`: evaluates an AST expression dynamically.

```lisp
quote (1 2 (a b))
List.first '(1 2 3)

let x 5
`+ ~x 1
`a ~..(list 1 2) c
`[0 ~x ~..[6 7]]
`{:port ~x :label "web"}

eval '(+ 1 2)
```

## Defining Macros (`defmacro`)

Macros expand in **Phase 1** (before static type checking and runtime evaluation). They receive their arguments unevaluated, run their body to construct a new AST form, and expand recursively until only core forms remain — which are then statically type-checked in Phase 2. Inside quasiquoted macro templates, use classic parentheses `(...)`:

```lisp
defmacro unless [condition ..body]
    `(if ~condition Nil (do ~..body))

unless false (println "ran")
```

Macros work seamlessly with `protocol` and `impl` (for example, generating boilerplate `impl` blocks that are automatically verified by the static type checker):

```lisp
defmacro derive_printable [type_name prefix]
    `(impl Printable ~type_name
        (msg show [x] (concat ~prefix (str (unwrap x))))
        (msg describe [x label] (concat label "=" ~prefix (str (unwrap x)))))
```

### Call-Site Reflection & Dynamic AST Construction

- **`&form` and `source_loc`**: Every `defmacro` body implicitly receives `&form` bound to the unevaluated call list (unless shadowed by an explicit parameter named `&form`). Combined with `source_loc` (`[Any] {:line Int :col Int}`), macros can bake call-site line and column numbers into expanded code at zero runtime cost (used by `core/testing` assertions):

```lisp
defmacro my_eq [actual expected]
    let loc (source_loc &form)
    `(~eq_at ~actual ~expected ~(loc :line) ~(loc :col))
```

- **Dynamic `Symbol`, `Keyword`, `Struct`, `Struct.entries`, and `gensym`**: Macros can synthesize valid symbols, keywords, and dynamic unnamed structs using the existing type constructors, inspect unnamed struct ASTs safely via `.entries`, and generate unique lowercase local bindings with `gensym`:

```lisp
let type_sym (Symbol "DeployOpts")
let field_kw (-> "--dry-run" (.trim_prefix "--") (.replace "-" "_") Keyword)
let body_ast (Struct (list [field_kw 'Bool] [:port 'Int]))
let opts_entries ({:short -p :default 8080}.entries)
let tmp (gensym "opts")
```
