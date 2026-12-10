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

defmacro and [..forms]
    match forms
        (list)
            true
        (list first)
            first
        (list first ..rest)
            `(if ~first (and ~..rest) false)

defmacro or [..forms]
    match forms
        (list)
            false
        (list first)
            first
        (list first ..rest)
            `(if ~first true (or ~..rest))

defmacro derive [protos def_form]
    anno map_constraints [Any (List Any)] (List Any)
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

    anno build_eq_chain [(List Any) (List Any)] Any
    defn build_eq_chain [xs ys]
        match [xs ys]
            [(list x) (list y)]
                `(= ~x ~y)
            [(list x ..rx) (list y ..ry)]
                `(if (= ~x ~y) ~(build_eq_chain rx ry) false)
            _
                true

    anno gen_syms [(List Any) Str] (List Any)
    defn gen_syms [types prefix]
        match types
            (list)
                '()
            (list _ ..rest)
                (gen_syms rest prefix).conj (gensym prefix)

    anno build_enum_clauses [(List Any)] (List Any)
    defn build_enum_clauses [vs]
        match vs
            (list)
                list `(_ false)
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

    anno build_impl [Any] Any
    defn build_impl [proto]
        if (= proto 'Eq)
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
            match (concat "derive: unsupported protocol " (str proto))
                0
                    Nil

    anno build_all [Int] (List Any)
    defn build_all [i]
        match (protos.nth i)
            None
                '()
            (Some proto)
                (build_all (+ i 1)).conj (build_impl proto)

    let impls (build_all 0)
    `(do ~def_form ~..impls)
