; Parse lm source text into its top-level `(do ...)` AST list.
; Backed by a module-private Go primitive injected by evaluator/parse.go.

;; Parses lm source code into its top-level `(do ...)` AST expression list,
;; returning Ok ast on success or Error message on syntax error.
anno parse [Str] (Result (List Expr) Str)
defn parse [src]
    let res (__parser_parse src)
    if (res :ok)
        Ok (res :ast)
        Error (res :err)
