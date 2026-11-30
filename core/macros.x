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
                    _
                        if (= (car step) '.)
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
