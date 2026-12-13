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

;; Opens a structured concurrency scope with optional `[s]` handle binding and `{:timeout_ms ms}` deadline.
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

;; Spawns a fail-fast child task on the enclosing scope.
defmacro spawn [..body]
    `((. __scope spawn) (fn [] ~..body))

;; Spawns an isolated fallible task returning `(Task (Result a e))` without cancelling sibling tasks on Error.
defmacro try_spawn [..body]
    `((. __scope spawn) (fn [] (~Ok (do ~..body))))

;; Spawns an infallible child task returning `(Task a)`.
defmacro spawn_ok [..body]
    `((. __scope spawn) (fn [] (~Ok (do ~..body))))

;; Evaluates body and guarantees cleanup runs shielded from cancellation on normal exit, Error, or cancellation.
defmacro ensure [cleanup ..body]
    `(~with_finally (fn [] ~cleanup) (fn [] ~..body))

;; Multiplexes channel receive, channel send, and timer arms (`recv`, `send`, `after`),
;; running the body of whichever arm becomes ready first.
defmacro select [..clauses]
    anno lower_clauses [(List Expr)] (List Expr)
    defn lower_clauses [cs]
        match cs
            (list)
                '()
            (list (list (list 'recv ch pat) ..body) ..rest)
                (lower_clauses rest).conj `(~on_recv ~ch (fn [~pat] ~..body))
            (list (list (list 'recv ch) ..body) ..rest)
                (lower_clauses rest).conj `(~on_recv ~ch (fn [_] ~..body))
            (list (list (list 'send ch val pat) ..body) ..rest)
                (lower_clauses rest).conj `(~on_send ~ch ~val (fn [~pat] ~..body))
            (list (list (list 'send ch val) ..body) ..rest)
                (lower_clauses rest).conj `(~on_send ~ch ~val (fn [_] ~..body))
            (list (list (list 'after ms) ..body) ..rest)
                (lower_clauses rest).conj `(~on_after ~ms (fn [] ~..body))
            (list other ..rest)
                (lower_clauses rest).conj other

    let lowered (lower_clauses clauses)
    `(~select_run ~..lowered)
