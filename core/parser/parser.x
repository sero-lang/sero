; Parse lm source text into its top-level `(do ...)` AST list.
; Backed by a module-private Go primitive injected by evaluator/parse.go.

anno parse [Str] (Result (List Expr) Str)
defn parse [src]
    let res (__parser_parse src)
    if (res :ok)
        Ok (res :ast)
        Error (res :err)
