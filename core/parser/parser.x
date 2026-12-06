; Parse lm source text into its top-level `(do ...)` AST list.
; Backed by a module-private Go primitive injected by evaluator/parse.go.

import core [Result Err Ok]

anno parse [Str] (Result Str (List Expr))
defn parse [src]
    let res (__parser_parse src)
    if (res :ok)
        Ok (res :ast)
        Err (res :err)
