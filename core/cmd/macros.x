; Pure Lisp `$` (live streaming via `.exec`) and `$!` (silent capture via `.run`)
; command macros built strictly on `command` and bound `.push_arg` / `.push_args`.
; Bare words (symbols, flags, ints, strings, dot-chains like main.go / .gitignore / ./script.sh)
; become literal string arguments; `~expr` interpolates an evaluated expression via `ToStr.to_str`;
; `~..expr` splices a `(Vec Str)`.

anno build_cmd_ast [(List Expr)] Expr
defn build_cmd_ast [tokens]
    anno lit_str [Expr] Str
    defn lit_str [node]
        match node
            (Str s)
                s
            (list '. first_part)
                concat "." (lit_str first_part)
            (list '. first_part second_part .._)
                concat (lit_str first_part) "." (lit_str second_part)
            other
                other.to_str

    anno build [Expr (List Expr)] Expr
    defn build [acc rest]
        match rest
            (list)
                acc
            (list '~)
                `((. ~acc push_arg) "~")
            (list '~ '..)
                `((. ~acc push_arg) "~..")
            (list '~ '.. expr ..more)
                build `((. ~acc push_args) ~expr) more
            (list '~ next ..more)
                build `((. ~acc push_arg) ((. ToStr to_str) ~next)) more
            (list tok ..more)
                build `((. ~acc push_arg) ~(lit_str tok)) more

    match tokens
        (list)
            `(~command "" [])
        (list '~)
            `(~command "~" [])
        (list '~ next ..more)
            build `(~command ((. ToStr to_str) ~next) []) more
        (list first ..more)
            build `(~command ~(lit_str first) []) more

;; Executes an external command with live streaming output (via Command.exec).
;; Bare words become literal argv tokens; `~expr` interpolates via ToStr; `~..expr` splices a `(Vec Str)`.
defmacro $ [..tokens]
    let full (build_cmd_ast tokens)
    `((. ~full exec))

;; Executes an external command and captures its Output (via Command.run).
;; Bare words become literal argv tokens; `~expr` interpolates via ToStr; `~..expr` splices a `(Vec Str)`.
defmacro $! [..tokens]
    let full (build_cmd_ast tokens)
    `((. ~full run))
