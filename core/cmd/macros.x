; Pure Lisp `$` (live streaming via `.exec`) and `$!` (silent capture via `.run`)
; command macros built strictly on `command` and bound `.push_arg` / `.push_args`.
; Bare words (symbols, flags, ints, strings, dot-chains like main.go / .gitignore / ./script.sh)
; become literal string arguments; `~expr` interpolates an evaluated expression via `str`;
; `~..expr` splices a `(Vec Str)`.

anno build_cmd_ast [(List Expr)] Any
defn build_cmd_ast [tokens]
    anno lit_str [Expr] Str
    defn lit_str [node]
        match node
            (Str s)
                s
            ((List Expr) lst)
                if (= (car lst) '.)
                    do
                        let parts (cdr lst)
                        if (= (car (cdr parts)) nil)
                            concat "." (lit_str (car parts))
                            concat (lit_str (car parts)) "." (lit_str (car (cdr parts)))
                    str lst
            other
                str other

    anno is_spread [Expr] Bool
    defn is_spread [node]
        match node
            (Str _)
                false
            other
                = (str other) ".."

    anno build [Any (List Expr)] Any
    defn build [acc rest]
        match (car rest)
            Nil
                acc
            tok
                let after (cdr rest)
                if (= tok '~)
                    match (car after)
                        Nil
                            `((. ~acc push_arg) "~")
                        next
                            if (is_spread next)
                                match (car (cdr after))
                                    Nil
                                        `((. ~acc push_arg) "~..")
                                    expr
                                        build `((. ~acc push_args) ~expr) (cdr (cdr after))
                                build `((. ~acc push_arg) (~str ~next)) (cdr after)
                    do
                        let val (lit_str tok)
                        build `((. ~acc push_arg) ~val) after

    match (car tokens)
        Nil
            `(~command "" [])
        first
            let after (cdr tokens)
            if (= first '~)
                match (car after)
                    Nil
                        `(~command "~" [])
                    next
                        let base `(~command (~str ~next) [])
                        build base (cdr after)
                do
                    let prog (lit_str first)
                    let base `(~command ~prog [])
                    build base after

defmacro $ [..tokens]
    let full (build_cmd_ast tokens)
    `((. ~full exec))

defmacro $! [..tokens]
    let full (build_cmd_ast tokens)
    `((. ~full run))
