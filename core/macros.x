defmacro cond [..body]
    let first (car body)
    let rest (cdr body)
    `(if ~(car first)
        ~..(cdr first)
        ~(if (= nil (car rest))
            nil
            (cons 'cond rest)))

defmacro -> [x ..forms]
    match (car forms)
        Nil
            x
        (Keyword kw)
            let threaded (list x kw)
            `(-> ~threaded ~..(cdr forms))
        ((List Any) step)
            let threaded
                match (car step)
                    (Keyword _)
                        cons x step
                    ((List Any) head)
                        if (= (car head) '.)
                            if (= (car (cdr (cdr head))) nil)
                                cons (list '. x (car (cdr head))) (cdr step)
                                cons head (cons x (cdr step))
                            cons head (cons x (cdr step))
                    _
                        if (= (car step) '.)
                            if (= (car (cdr (cdr step))) nil)
                                list (list '. x (car (cdr step)))
                                list step x
                            if (= (car step) 'fn)
                                list step x
                                cons (car step) (cons x (cdr step))
            `(-> ~threaded ~..(cdr forms))
        step
            let threaded (list step x)
            `(-> ~threaded ~..(cdr forms))

defmacro ->> [x ..forms]
    match (car forms)
        Nil
            x
        ((List Any) step)
            let threaded
                if (= (car step) '.)
                    list step x
                    if (= (car step) 'fn)
                        list step x
                        append step (list x)
            `(->> ~threaded ~..(cdr forms))
        step
            let threaded (list step x)
            `(->> ~threaded ~..(cdr forms))

defmacro and [..forms]
    match (car forms)
        Nil
            true
        first
            let rest (cdr forms)
            match (car rest)
                Nil
                    first
                _
                    `(if ~first (and ~..rest) false)

defmacro or [..forms]
    match (car forms)
        Nil
            false
        first
            let rest (cdr forms)
            match (car rest)
                Nil
                    first
                _
                    `(if ~first true (or ~..rest))

defmacro derive [protos def_form]
    anno vec_to_list [(Vec Any) Int] (List Any)
    defn vec_to_list [v i]
        match (v.get i)
            Nil
                '()
            item
                cons item (vec_to_list v (+ i 1))

    anno map_constraints [Any (List Any)] (List Any)
    defn map_constraints [proto params]
        match (car params)
            Nil
                '()
            p
                cons `(~proto ~p) (map_constraints proto (cdr params))

    let after_kind (cdr def_form)
    let name (car after_kind)
    let rest1 (cdr after_kind)
    let second (car rest1)
    let type_params
        match second
            (Vec params)
                params
            _
                []
    let param_list (vec_to_list type_params 0)
    let target
        if (= (type_params.len) 0)
            name
            cons name param_list

    anno build_impl [Any] Any
    defn build_impl [proto]
        if (= proto 'Eq)
            local [a (gensym "a")
                   b (gensym "b")
                   msg_form `(msg = [~a ~b] (= (unwrap ~a) (unwrap ~b)))]
                if (= (type_params.len) 0)
                    `(impl Eq ~target ~msg_form)
                    local [where_form (cons 'where (map_constraints 'Eq param_list))]
                        `(impl Eq ~target ~where_form ~msg_form)
            match (concat "derive: unsupported protocol " (str proto))
                Nil
                    nil

    anno build_all [Int] (List Any)
    defn build_all [i]
        match (protos.get i)
            Nil
                '()
            proto
                cons (build_impl proto) (build_all (+ i 1))

    let impls (build_all 0)
    `(do ~def_form ~..impls)
