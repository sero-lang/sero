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
                match (car lst)
                    (Some head)
                        if (= head '.)
                            local [parts (cdr lst)]
                                match (car parts)
                                    None
                                        str lst
                                    (Some first_part)
                                        match (car (cdr parts))
                                            None
                                                concat "." (lit_str first_part)
                                            (Some second_part)
                                                concat (lit_str first_part) "." (lit_str second_part)
                            str lst
                    None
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
            None
                acc
            (Some tok)
                let after (cdr rest)
                if (= tok '~)
                    match (car after)
                        None
                            `((. ~acc push_arg) "~")
                        (Some next)
                            if (is_spread next)
                                match (car (cdr after))
                                    None
                                        `((. ~acc push_arg) "~..")
                                    (Some expr)
                                        build `((. ~acc push_args) ~expr) (cdr (cdr after))
                                build `((. ~acc push_arg) (~str ~next)) (cdr after)
                    local [val (lit_str tok)]
                        build `((. ~acc push_arg) ~val) after

    match (car tokens)
        None
            `(~command "" [])
        (Some first)
            let after (cdr tokens)
            if (= first '~)
                match (car after)
                    None
                        `(~command "~" [])
                    (Some next)
                        local [base `(~command (~str ~next) [])]
                            build base (cdr after)
                local [prog (lit_str first)
                       base `(~command ~prog [])]
                    build base after

defmacro $ [..tokens]
    let full (build_cmd_ast tokens)
    `((. ~full exec))

defmacro $! [..tokens]
    let full (build_cmd_ast tokens)
    `((. ~full run))
