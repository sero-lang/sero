; Pure Lisp `$` command macro built strictly on `command` and bound `.push_arg` / `.push_args` / `.run`.
; Bare words (symbols, flags, ints, strings, dot-chains like main.go / .gitignore / ./script.sh)
; become literal string arguments; `~expr` interpolates an evaluated expression via `str`;
; `~..expr` splices a `(Vec Str)`.

defmacro $ [..tokens]
    let lit_str
        fn [self node]
            match node
                (Str s)
                    s
                ((List Any) lst)
                    if (= (car lst) '.)
                        do
                            let parts (cdr lst)
                            if (= (car (cdr parts)) nil)
                                concat "." (self self (car parts))
                                concat (self self (car parts)) "." (self self (car (cdr parts)))
                        str lst
                other
                    str other
    let is_spread
        fn [node]
            match node
                (Str _)
                    false
                other
                    = (str other) ".."
    let build
        fn [self acc rest]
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
                                            self self `((. ~acc push_args) ~expr) (cdr (cdr after))
                                    self self `((. ~acc push_arg) (~str ~next)) (cdr after)
                        do
                            let val (lit_str lit_str tok)
                            self self `((. ~acc push_arg) ~val) after
    match (car tokens)
        Nil
            `((. (~command "" []) run))
        first
            let after (cdr tokens)
            if (= first '~)
                match (car after)
                    Nil
                        `((. (~command "~" []) run))
                    next
                        let base `(~command (~str ~next) [])
                        let full (build build base (cdr after))
                        `((. ~full run))
                do
                    let prog (lit_str lit_str first)
                    let base `(~command ~prog [])
                    let full (build build base after)
                    `((. ~full run))
