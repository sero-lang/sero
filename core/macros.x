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
