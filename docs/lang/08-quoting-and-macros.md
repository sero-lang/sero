# 8. Quoting & Macros

## Quotes, Quasiquote & `eval`

- `quote expr` or `'expr`: returns `expr` unevaluated.
- `` `(...) ``: quasiquote — builds a list template where `~expr` unquotes a single value and `~..expr` splices a list into the surrounding list.
- `eval expr`: evaluates an AST expression dynamically.

```lisp
quote (1 2 (a b))
car '(1 2 3)

let x 5
`+ ~x 1
`a ~..(list 1 2) c

eval '(+ 1 2)
```

## Defining Macros (`defmacro`)

Macros expand in **Phase 1** (before static type checking and runtime evaluation). They receive their arguments unevaluated, run their body to construct a new AST form, and expand recursively until only core forms remain — which are then statically type-checked in Phase 2. Inside quasiquoted macro templates, use classic parentheses `(...)`:

```lisp
defmacro unless [condition ..body]
    `(if ~condition nil (do ~..body))

unless false (+ 1 2)
```

Macros work seamlessly with `protocol` and `impl` (for example, generating boilerplate `impl` blocks that are automatically verified by the static type checker):

```lisp
defmacro derive_printable [type_name prefix]
    `(impl Printable ~type_name
        (msg show [x] (concat ~prefix (str (unwrap x))))
        (msg describe [x label] (concat label "=" ~prefix (str (unwrap x)))))
```

### Call-Site Reflection (`&form` and `source_loc`)

Every `defmacro` body implicitly receives `&form` bound to the unevaluated call list (unless shadowed by an explicit parameter named `&form`). Combined with the built-in `source_loc` (`[Any] {:line Int :col Int}`), macros can bake call-site line and column numbers into expanded code at zero runtime cost (used by `core/testing` assertions):

```lisp
defmacro my_eq [actual expected]
    let loc (source_loc &form)
    `(~eq_at ~actual ~expected ~(loc :line) ~(loc :col))
```
