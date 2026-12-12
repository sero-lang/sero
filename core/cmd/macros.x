; Pure Lisp `$` (live streaming via `.exec`) and `$!` (silent capture via `.run`)
; command macros built strictly on `command` and bound `.push_arg` / `.push_args` / `.pipe`.
; Bare words (symbols, flags, ints, strings, dot-chains like main.go / .gitignore / ./script.sh)
; become literal string arguments; bare unquoted `|` splits concurrent OS pipeline stages;
; `~expr` interpolates an evaluated expression via `ToStr.to_str`; `~..expr` splices a `(Vec Str)`.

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

    anno build_stage [Expr (List Expr)] Expr
    defn build_stage [acc rest]
        match rest
            (list)
                acc
            (list '~)
                `((. ~acc push_arg) "~")
            (list '~ '..)
                `((. ~acc push_arg) "~..")
            (list '~ '.. expr ..more)
                build_stage `((. ~acc push_args) ~expr) more
            (list '~ next ..more)
                build_stage `((. ~acc push_arg) ((. ToStr to_str) ~next)) more
            (list tok ..more)
                build_stage `((. ~acc push_arg) ~(lit_str tok)) more

    anno build_single [(List Expr)] Expr
    defn build_single [stage_tokens]
        match stage_tokens
            (list)
                `(~command "" [])
            (list '~)
                `(~command "~" [])
            (list '~ next ..more)
                build_stage `(~command ((. ToStr to_str) ~next) []) more
            (list first ..more)
                build_stage `(~command ~(lit_str first) []) more

    anno split_pipes [(List Expr) (List Expr) (List (List Expr))] (List (List Expr))
    defn split_pipes [rem cur_rev stages_rev]
        match rem
            (list)
                (stages_rev.conj (cur_rev.reverse)).reverse
            (list '| ..more)
                split_pipes more '() (stages_rev.conj (cur_rev.reverse))
            (list tok ..more)
                split_pipes more (cur_rev.conj tok) stages_rev

    anno chain_stages [Expr (List (List Expr))] Expr
    defn chain_stages [acc rest]
        match rest
            (list)
                acc
            (list next_stage ..more)
                chain_stages `((. ~acc pipe) ~(build_single next_stage)) more

    match (split_pipes tokens '() '())
        (list)
            `(~command "" [])
        (list first_stage ..more_stages)
            chain_stages (build_single first_stage) more_stages

;; Executes an external command or bare `|` OS pipeline with live streaming output (via Command.exec).
;; Bare words become literal argv tokens; `~expr` interpolates via ToStr; `~..expr` splices a `(Vec Str)`.
defmacro $ [..tokens]
    let full (build_cmd_ast tokens)
    `((. ~full exec))

;; Executes an external command or bare `|` OS pipeline and captures its Output (via Command.run).
;; Bare words become literal argv tokens; `~expr` interpolates via ToStr; `~..expr` splices a `(Vec Str)`.
defmacro $! [..tokens]
    let full (build_cmd_ast tokens)
    `((. ~full run))
