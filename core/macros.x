;; Multi-way conditional expression.
;; Evaluates test clauses in order and runs the body of the first truthy clause
;; (or an `else` / `true` default clause). Returns Nil if no clause matches.
defmacro cond [..body]
    match body
        (list)
            Nil
        (list (list) .._)
            Nil
        (list (list 'else ..exprs) .._)
            `(do ~..exprs)
        (list (list true ..exprs) .._)
            `(do ~..exprs)
        (list (list test ..exprs))
            `(if ~test (do ~..exprs) Nil)
        (list (list test ..exprs) ..rest)
            `(if ~test (do ~..exprs) (cond ~..rest))

;; Thread-first pipeline macro.
;; Inserts x as the first argument (or receiver for `.msg` / `:key` steps)
;; into each subsequent form in sequence.
defmacro -> [x ..forms]
    match forms
        (list)
            x
        (list (Keyword kw) ..rest)
            `(-> ~(list x kw) ~..rest)
        (list (list) ..rest)
            `(-> ~'() ~..rest)
        (list (list (Keyword kw) ..args) ..rest)
            `(-> ~((args.conj kw).conj x) ~..rest)
        (list (list (list '. msg_name) ..args) ..rest)
            `(-> ~(args.conj (list '. x msg_name)) ~..rest)
        (list (list '. msg_name) ..rest)
            `(-> ~(list (list '. x msg_name)) ~..rest)
        (list (list '. ..dot_args) ..rest)
            `(-> ~(list (dot_args.conj '.) x) ~..rest)
        (list (list 'fn ..fn_body) ..rest)
            `(-> ~(list (fn_body.conj 'fn) x) ~..rest)
        (list (list head ..args) ..rest)
            `(-> ~((args.conj x).conj head) ~..rest)
        (list step ..rest)
            `(-> ~(list step x) ~..rest)

;; Thread-last pipeline macro.
;; Inserts x as the last argument into each subsequent form in sequence.
defmacro ->> [x ..forms]
    match forms
        (list)
            x
        (list (list '. ..dot_args) ..rest)
            `(->> ~(list (dot_args.conj '.) x) ~..rest)
        (list (list 'fn ..fn_body) ..rest)
            `(->> ~(list (fn_body.conj 'fn) x) ~..rest)
        (list (list ..step) ..rest)
            `(->> ~(step.concat (list x)) ~..rest)
        (list step ..rest)
            `(->> ~(list step x) ~..rest)

;; Short-circuiting logical conjunction.
;; Returns true with no arguments; evaluates forms left to right and stops at
;; the first false result.
defmacro and [..forms]
    match forms
        (list)
            true
        (list first)
            first
        (list first ..rest)
            `(if ~first (and ~..rest) false)

;; Short-circuiting logical disjunction.
;; Returns false with no arguments; evaluates forms left to right and stops at
;; the first true result.
defmacro or [..forms]
    match forms
        (list)
            false
        (list first)
            first
        (list first ..rest)
            `(if ~first true (or ~..rest))

;; Automatically generates protocol implementations (Eq, ToStr) for a nominal
;; struct, type, or enum definition.
defmacro derive [protos def_form]
    anno map_constraints [Expr (List Expr)] (List Expr)
    defn map_constraints [proto params]
        match params
            (list)
                '()
            (list p ..rest)
                (map_constraints proto rest).conj `(~proto ~p)

    let [kind name type_params variant_forms]
        match def_form
            (list k n (Vec params) ..rest)
                [k n params rest]
            (list k n ..rest)
                [k n [] rest]
            (list k)
                [k 'Invalid [] '()]
            _
                ['invalid 'Invalid [] '()]
    let param_list (type_params.to_list)
    let target
        if (= (type_params.count) 0)
            name
            param_list.conj name

    anno build_eq_chain [(List Expr) (List Expr)] Expr
    defn build_eq_chain [xs ys]
        match [xs ys]
            [(list x) (list y)]
                `(= ~x ~y)
            [(list x ..rx) (list y ..ry)]
                `(if (= ~x ~y) ~(build_eq_chain rx ry) false)
            _
                true

    anno gen_syms [(List Expr) Str] (List Expr)
    defn gen_syms [types prefix]
        match types
            (list)
                '()
            (list _ ..rest)
                (gen_syms rest prefix).conj (gensym prefix)

    anno build_enum_clauses [(List Expr)] (List Expr)
    defn build_enum_clauses [vs]
        match vs
            (list)
                list `(_ false)
            (list (list 'doc .._) ..rest)
                build_enum_clauses rest
            (list (list v_name) ..rest)
                (build_enum_clauses rest).conj `([~v_name ~v_name] true)
            (list (list v_name ..v_payloads) ..rest)
                local [xs (gen_syms v_payloads "x")
                       ys (gen_syms v_payloads "y")
                       pat_a (xs.conj v_name)
                       pat_b (ys.conj v_name)
                       eq_body (build_eq_chain xs ys)]
                    (build_enum_clauses rest).conj `([~pat_a ~pat_b] ~eq_body)
            (list v_name ..rest)
                (build_enum_clauses rest).conj `([~v_name ~v_name] true)

    anno build_tostr_enum_parts [(List Expr)] (List Expr)
    defn build_tostr_enum_parts [xs]
        match xs
            (list)
                '()
            (list x)
                list `((. ToStr to_str) ~x)
            (list x ..rest)
                ((build_tostr_enum_parts rest).conj " ").conj `((. ToStr to_str) ~x)

    anno build_tostr_enum_clauses [(List Expr)] (List Expr)
    defn build_tostr_enum_clauses [vs]
        match vs
            (list)
                '()
            (list (list 'doc .._) ..rest)
                build_tostr_enum_clauses rest
            (list (list v_name) ..rest)
                local [v_label (v_name.to_str)]
                    (build_tostr_enum_clauses rest).conj `(~v_name ~v_label)
            (list (list v_name ..v_payloads) ..rest)
                local [v_label (v_name.to_str)
                       xs (gen_syms v_payloads "x")
                       pat (xs.conj v_name)
                       payload_parts (build_tostr_enum_parts xs)
                       open_lit ("".join ["(" v_label " "])
                       all_parts ((payload_parts.concat (list ")")).conj open_lit)]
                    (build_tostr_enum_clauses rest).conj `(~pat ("".join [~..all_parts]))
            (list v_name ..rest)
                local [v_label (v_name.to_str)]
                    (build_tostr_enum_clauses rest).conj `(~v_name ~v_label)

    anno build_tostr_struct_fields [Expr (List [Keyword Expr]) Bool] (List Expr)
    defn build_tostr_struct_fields [recv entries is_first]
        match entries
            (list)
                list "})"
            (list [kw _] ..rest)
                local [prefix (if is_first ("".join ["{" (kw.to_str) " "]) ("".join [" " (kw.to_str) " "]))
                       tail (build_tostr_struct_fields recv rest false)]
                    (tail.conj `((. ToStr to_str) (~recv ~kw))).conj prefix
            (list _ ..rest)
                build_tostr_struct_fields recv rest is_first

    anno build_tostr_body [Expr] Expr
    defn build_tostr_body [a]
        let type_label (name.to_str)
        cond
            (= kind 'enum)
                local [clauses (build_tostr_enum_clauses variant_forms)]
                    `(match ~a ~..clauses)
            (= kind 'struct)
                match (variant_forms.first)
                    (Some (Struct fields_ast))
                        local [entries (fields_ast.entries)]
                            if (= (entries.count) 0)
                                ("".join ["(" type_label " {})"])
                                local [field_parts (build_tostr_struct_fields a entries true)
                                       all_parts (field_parts.conj ("".join ["(" type_label " "]))]
                                    `("".join [~..all_parts])
                    _
                        ("".join ["(" type_label " {})"])
            else
                `("".join [~("".join ["(" type_label " "]) ((. ToStr to_str) (unwrap ~a)) ")"])

    anno build_impl [Expr] Expr
    defn build_impl [proto]
        cond
            (= proto 'Eq)
                local [a (gensym "a")
                       b (gensym "b")
                       eq_body (if (= kind 'enum)
                                   (local [clauses (build_enum_clauses variant_forms)]
                                       `(match [~a ~b] ~..clauses))
                                   `(= (unwrap ~a) (unwrap ~b)))
                       msg_form `(msg = [~a ~b] ~eq_body)]
                    if (= (type_params.count) 0)
                        `(impl Eq ~target ~msg_form)
                        local [where_form ((map_constraints 'Eq param_list).conj 'where)]
                            `(impl Eq ~target ~where_form ~msg_form)
            (= proto 'ToStr)
                local [a (gensym "a")
                       tostr_body (build_tostr_body a)
                       msg_form `(msg to_str [~a] ~tostr_body)]
                    if (= (type_params.count) 0)
                        `(impl ToStr ~target ~msg_form)
                        local [where_form ((map_constraints 'ToStr param_list).conj 'where)]
                            `(impl ToStr ~target ~where_form ~msg_form)
            else
                __macro_error ("derive: unsupported protocol ".concat (proto.to_str))

    anno build_all [Int] (List Expr)
    defn build_all [i]
        match (protos.nth i)
            None
                '()
            (Some proto)
                (build_all (+ i 1)).conj (build_impl proto)

    let impls (build_all 0)
    `(do ~def_form ~..impls)

;; Compile-time string formatting macro.
;; Replaces `{}` placeholders with arguments converted via `ToStr.to_str`.
;; Use `{{` and `}}` for literal braces.
defmacro format [tmpl ..args]
    match tmpl
        (Str s)
            let n (s.count)
            anno scan [Int Str (List Expr) (List Expr)] Expr
            defn scan [i buf parts rem_args]
                if (= i n)
                    match rem_args
                        (list)
                            local [rev_parts (if (= buf "") parts (parts.conj buf))
                                   final_parts (rev_parts.reverse)]
                                match final_parts
                                    (list)
                                        ""
                                    (list single)
                                        single
                                    _
                                        `("".join [~..final_parts])
                        _
                            __macro_error ("".join ["format: too many arguments (" ((rem_args.count).to_str) " unused)"])
                    local [ch ((s.subs i (+ i 1)).unwrap_or "")
                           next_ch (if ((+ i 1).< n) ((s.subs (+ i 1) (+ i 2)).unwrap_or "") "")]
                        cond
                            (= ch "{")
                                cond
                                    (= next_ch "{")
                                        scan (+ i 2) (buf.concat "{") parts rem_args
                                    (= next_ch "}")
                                        match rem_args
                                            (list)
                                                __macro_error "format: not enough arguments for '{}' placeholders"
                                            (list arg ..rest_args)
                                                local [p1 (if (= buf "") parts (parts.conj buf))
                                                       p2 (p1.conj `((. ToStr to_str) ~arg))]
                                                    scan (+ i 2) "" p2 rest_args
                                    else
                                        __macro_error "format: unmatched '{' in format string (use '{{' for a literal '{')"
                            (= ch "}")
                                if (= next_ch "}")
                                    scan (+ i 2) (buf.concat "}") parts rem_args
                                    __macro_error "format: unmatched '}' in format string (use '}}' for a literal '}')"
                            else
                                scan (+ i 1) (buf.concat ch) parts rem_args
            scan 0 "" '() args
        _
            __macro_error "format: first argument must be a string literal"

;; Monadic Result short-circuiting bindings, mirroring `local [pat expr ...] body...`.
;; Expands in Phase 1 into nested `match` forms that unwrap `(Ok pat)` and immediately
;; return `(Error e)` on the first error, remaining 100% statically type-checked.
defmacro try [bindings ..body]
    match body
        (list)
            __macro_error "try: requires a body expression"
        _
            match bindings
                (Vec vec)
                    let n (vec.count)
                    if (= ((n.rem 2).unwrap_or 0) 1)
                        __macro_error "try: binding vector requires an even number of elements [pat expr ...]"
                        do
                            let final_body
                                match body
                                    (list single)
                                        single
                                    _
                                        `(do ~..body)
                            anno build [Int] Expr
                            defn build [i]
                                if (= i n)
                                    final_body
                                    local [pat ((vec.nth i).unwrap_or '_)
                                           expr ((vec.nth (+ i 1)).unwrap_or 'Nil)
                                           err_sym (gensym "try_err")
                                           rest_body (build (+ i 2))]
                                        `(match ~expr ((Ok ~pat) ~rest_body) ((Error ~err_sym) (Error ~err_sym)))
                            build 0
                _
                    __macro_error "try: first argument must be a binding vector [pat expr ...]"
