defmacro cond [..body]
    let first (car body)
    let rest (cdr body)
    `(if ~(car first)
        ~..(cdr first)
        ~(if (= nil (car rest))
            nil
            (cons 'cond rest)))

defmacro $ [cmd]
    `(exec ~cmd {})