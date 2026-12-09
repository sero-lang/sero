; Ergonomic zero-special-form concurrency macros built strictly on core/conc primitives.
;
;   scope body...                      -> structured scope binding implicit __scope
;   scope [s] body...                  -> structured scope with explicit handle `s` (also binds __scope)
;   scope {:timeout_ms ms} body...     -> timed structured scope returning (Result a (TimeoutError e))
;   scope [s] {:timeout_ms ms} body... -> timed structured scope with explicit handle `s`
;   spawn body...                      -> fail-fast child task on enclosing __scope
;   try_spawn body...                  -> isolated fallible task returning (Task (Result a e))
;   spawn_ok body...                   -> pure/infallible task returning (Task a)
;   ensure cleanup body...             -> shielded cleanup thunk guaranteed on normal/Error/cancel exit
;   select clauses...                  -> multiplexed recv / send / after over channels and timers

defmacro scope [..body]
    match body
        (list [s] {:timeout_ms ms} ..exprs)
            `(~with_scope_timeout ~ms (fn [~s] (local [__scope ~s] ~..exprs)))
        (list {:timeout_ms ms} [s] ..exprs)
            `(~with_scope_timeout ~ms (fn [~s] (local [__scope ~s] ~..exprs)))
        (list {:timeout_ms ms} ..exprs)
            `(~with_scope_timeout ~ms (fn [__scope] ~..exprs))
        (list [s] ..exprs)
            `(~with_scope (fn [~s] (local [__scope ~s] ~..exprs)))
        _
            `(~with_scope (fn [__scope] ~..body))

defmacro spawn [..body]
    `((. __scope spawn) (fn [] ~..body))

defmacro try_spawn [..body]
    `((. __scope spawn) (fn [] (~Ok (do ~..body))))

defmacro spawn_ok [..body]
    `((. __scope spawn) (fn [] (~Ok (do ~..body))))

defmacro ensure [cleanup ..body]
    `(~with_finally (fn [] ~cleanup) (fn [] ~..body))

defmacro select [..clauses]
    anno lower_clauses [(List Expr)] (List Expr)
    defn lower_clauses [cs]
        match cs
            (list)
                '()
            (list (list (list 'recv ch pat) ..body) ..rest)
                cons `(~on_recv ~ch (fn [~pat] ~..body)) (lower_clauses rest)
            (list (list (list 'recv ch) ..body) ..rest)
                cons `(~on_recv ~ch (fn [_] ~..body)) (lower_clauses rest)
            (list (list (list 'send ch val pat) ..body) ..rest)
                cons `(~on_send ~ch ~val (fn [~pat] ~..body)) (lower_clauses rest)
            (list (list (list 'send ch val) ..body) ..rest)
                cons `(~on_send ~ch ~val (fn [_] ~..body)) (lower_clauses rest)
            (list (list (list 'after ms) ..body) ..rest)
                cons `(~on_after ~ms (fn [] ~..body)) (lower_clauses rest)
            (list other ..rest)
                cons other (lower_clauses rest)

    let lowered (lower_clauses clauses)
    `(~select_run ~..lowered)
