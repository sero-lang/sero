defmacro cond [..body]
    match (car body)
        None
            unit
        (Some first)
            let rest (cdr body)
            let fallback
                match (car rest)
                    None
                        unit
                    (Some _)
                        cons 'cond rest
            match (car first)
                None
                    unit
                (Some test)
                    if (= test 'else)
                        `(do ~..(cdr first))
                        if (= test true)
                            `(do ~..(cdr first))
                            `(if ~test (do ~..(cdr first)) ~fallback)

defmacro -> [x ..forms]
    match (car forms)
        None
            x
        (Some (Keyword kw))
            let threaded (list x kw)
            `(-> ~threaded ~..(cdr forms))
        (Some ((List Any) step))
            let threaded
                match (car step)
                    None
                        step
                    (Some (Keyword _))
                        cons x step
                    (Some ((List Any) head))
                        match (car head)
                            (Some head_sym)
                                if (= head_sym '.)
                                    match (car (cdr (cdr head)))
                                        None
                                            match (car (cdr head))
                                                (Some msg_name)
                                                    cons (list '. x msg_name) (cdr step)
                                                None
                                                    cons head (cons x (cdr step))
                                        (Some _)
                                            cons head (cons x (cdr step))
                                    cons head (cons x (cdr step))
                            None
                                cons head (cons x (cdr step))
                    (Some first_sym)
                        if (= first_sym '.)
                            match (car (cdr (cdr step)))
                                None
                                    match (car (cdr step))
                                        (Some msg_name)
                                            list (list '. x msg_name)
                                        None
                                            list step x
                                (Some _)
                                    list step x
                            if (= first_sym 'fn)
                                list step x
                                cons first_sym (cons x (cdr step))
            `(-> ~threaded ~..(cdr forms))
        (Some step)
            let threaded (list step x)
            `(-> ~threaded ~..(cdr forms))

defmacro ->> [x ..forms]
    match (car forms)
        None
            x
        (Some ((List Any) step))
            let threaded
                match (car step)
                    (Some first_sym)
                        if (= first_sym '.)
                            list step x
                            if (= first_sym 'fn)
                                list step x
                                append step (list x)
                    None
                        append step (list x)
            `(->> ~threaded ~..(cdr forms))
        (Some step)
            let threaded (list step x)
            `(->> ~threaded ~..(cdr forms))

defmacro and [..forms]
    match (car forms)
        None
            true
        (Some first)
            let rest (cdr forms)
            match (car rest)
                None
                    first
                (Some _)
                    `(if ~first (and ~..rest) false)

defmacro or [..forms]
    match (car forms)
        None
            false
        (Some first)
            let rest (cdr forms)
            match (car rest)
                None
                    first
                (Some _)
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
        match (car params)
            None
                '()
            (Some p)
                cons `(~proto ~p) (map_constraints proto (cdr params))

    let kind
        match (car def_form)
            (Some k)
                k
            None
                'invalid
    let after_kind (cdr def_form)
    let name
        match (car after_kind)
            (Some n)
                n
            None
                'Invalid
    let rest1 (cdr after_kind)
    let type_params
        match (car rest1)
            (Some (Vec params))
                params
            _
                []
    let param_list (vec_to_list type_params 0)
    let target
        if (= (type_params.len) 0)
            name
            cons name param_list
    let variant_forms
        if (= (type_params.len) 0)
            rest1
            cdr rest1

    anno build_eq_chain [(List Any) (List Any)] Any
    defn build_eq_chain [xs ys]
        match (car xs)
            None
                true
            (Some x)
                let y
                    match (car ys)
                        (Some yv)
                            yv
                        None
                            x
                let rx (cdr xs)
                let ry (cdr ys)
                match (car rx)
                    None
                        `(= ~x ~y)
                    (Some _)
                        `(if (= ~x ~y) ~(build_eq_chain rx ry) false)

    anno gen_syms [(List Any) Str] (List Any)
    defn gen_syms [types prefix]
        match (car types)
            None
                '()
            (Some _)
                cons (gensym prefix) (gen_syms (cdr types) prefix)

    anno build_enum_clauses [(List Any)] (List Any)
    defn build_enum_clauses [vs]
        match (car vs)
            None
                list `(_ false)
            (Some v)
                let v_name
                    match v
                        ((List Any) vl)
                            match (car vl)
                                (Some vn)
                                    vn
                                None
                                    v
                        _
                            v
                let v_payloads
                    match v
                        ((List Any) vl)
                            cdr vl
                        _
                            '()
                let qual `(. ~name ~v_name)
                let clause
                    match (car v_payloads)
                        None
                            `([~qual ~qual] true)
                        (Some _)
                            local [xs (gen_syms v_payloads "x")
                                   ys (gen_syms v_payloads "y")
                                   pat_a (cons qual xs)
                                   pat_b (cons qual ys)
                                   eq_body (build_eq_chain xs ys)]
                                `([~pat_a ~pat_b] ~eq_body)
                cons clause (build_enum_clauses (cdr vs))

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
