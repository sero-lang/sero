defmacro cond [..body]
    match body
        (list)
            unit
        (list (list) .._)
            unit
        (list (list 'else ..exprs) .._)
            `(do ~..exprs)
        (list (list true ..exprs) .._)
            `(do ~..exprs)
        (list (list test ..exprs))
            `(if ~test (do ~..exprs) unit)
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
            `(-> ~(cons x (cons kw args)) ~..rest)
        (list (list (list '. msg_name) ..args) ..rest)
            `(-> ~(cons (list '. x msg_name) args) ~..rest)
        (list (list '. msg_name) ..rest)
            `(-> ~(list (list '. x msg_name)) ~..rest)
        (list (list '. ..dot_args) ..rest)
            `(-> ~(list (cons '. dot_args) x) ~..rest)
        (list (list 'fn ..fn_body) ..rest)
            `(-> ~(list (cons 'fn fn_body) x) ~..rest)
        (list (list head ..args) ..rest)
            `(-> ~(cons head (cons x args)) ~..rest)
        (list step ..rest)
            `(-> ~(list step x) ~..rest)

defmacro ->> [x ..forms]
    match forms
        (list)
            x
        (list (list '. ..dot_args) ..rest)
            `(->> ~(list (cons '. dot_args) x) ~..rest)
        (list (list 'fn ..fn_body) ..rest)
            `(->> ~(list (cons 'fn fn_body) x) ~..rest)
        (list (list ..step) ..rest)
            `(->> ~(append step (list x)) ~..rest)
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
    anno vec_to_list [(Vec Any) Int] (List Any)
    defn vec_to_list [v i]
        match (v.get i)
            None
                '()
            (Some item)
                cons item (vec_to_list v (+ i 1))

    anno map_constraints [Any (List Any)] (List Any)
    defn map_constraints [proto params]
        match params
            (list)
                '()
            (list p ..rest)
                cons `(~proto ~p) (map_constraints proto rest)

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
    let param_list (vec_to_list type_params 0)
    let target
        if (= (type_params.len) 0)
            name
            cons name param_list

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
                cons (gensym prefix) (gen_syms rest prefix)

    anno build_enum_clauses [(List Any)] (List Any)
    defn build_enum_clauses [vs]
        match vs
            (list)
                list `(_ false)
            (list (list v_name) ..rest)
                cons `([~v_name ~v_name] true) (build_enum_clauses rest)
            (list (list v_name ..v_payloads) ..rest)
                local [xs (gen_syms v_payloads "x")
                       ys (gen_syms v_payloads "y")
                       pat_a (cons v_name xs)
                       pat_b (cons v_name ys)
                       eq_body (build_eq_chain xs ys)]
                    cons `([~pat_a ~pat_b] ~eq_body) (build_enum_clauses rest)
            (list v_name ..rest)
                cons `([~v_name ~v_name] true) (build_enum_clauses rest)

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
                if (= (type_params.len) 0)
                    `(impl Eq ~target ~msg_form)
                    local [where_form (cons 'where (map_constraints 'Eq param_list))]
                        `(impl Eq ~target ~where_form ~msg_form)
            match (concat "derive: unsupported protocol " (str proto))
                0
                    unit

    anno build_all [Int] (List Any)
    defn build_all [i]
        match (protos.get i)
            None
                '()
            (Some proto)
                cons (build_impl proto) (build_all (+ i 1))

    let impls (build_all 0)
    `(do ~def_form ~..impls)
