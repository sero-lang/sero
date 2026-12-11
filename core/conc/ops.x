; Self-hosted high-level concurrency combinators built on scope, spawn, Chan, and sleep.
;
;   settle        : [(Vec (Fn [] (Result a e)))] (Vec (Result a e))
;   all_or_errors : [(Vec (Fn [] (Result a e)))] (Result (Vec a) (Vec e))
;   first_ok      : [(Vec (Fn [] (Result a e)))] (Result a (Vec e))
;   race          : [(Vec (Fn [] (Result a e)))] (Option (Result a e))
;   timeout       : [Int (Fn [] (Result a e))] (Result a (TimeoutError e))
;   retry         : [Int Int (Fn [] (Result a e))] (Result a e)
;   pmap          : [Int (Vec a) (Fn [a] (Result b e))] (Result (Vec b) e)

anno __spawn_try_all [(Scope s_err) (Vec (Fn [] (Result a e))) Int (Vec (Task (Result a e)))] (Vec (Task (Result a e)))
defn __spawn_try_all [s thunks i acc]
    match (thunks.nth i)
        None
            acc
        (Some f)
            let t (s.spawn (fn [] (Ok (f))))
            __spawn_try_all s thunks (+ i 1) (acc.conj t)

anno __await_vec [(Vec (Task a)) Int (Vec a)] (Vec a)
defn __await_vec [tasks i acc]
    match (tasks.nth i)
        None
            acc
        (Some t)
            __await_vec tasks (+ i 1) (acc.conj (t.await))

;; Runs all thunks concurrently and returns every Result in input order without cancelling on individual errors.
anno settle [(Vec (Fn [] (Result a e)))] (Vec (Result a e))
defn settle [thunks]
    let res
        scope [s]
            let tasks (__spawn_try_all s thunks 0 [])
            Ok (__await_vec tasks 0 [])
    match res
        (Ok vals)
            vals
        (Error _)
            []

anno __partition_results [(Vec (Result a e)) Int (Vec a) (Vec e)] (Result (Vec a) (Vec e))
defn __partition_results [results i oks errs]
    match (results.nth i)
        None
            if (= (errs.count) 0)
                Ok oks
                Error errs
        (Some r)
            match r
                (Ok v)
                    __partition_results results (+ i 1) (oks.conj v) errs
                (Error e)
                    __partition_results results (+ i 1) oks (errs.conj e)

;; Runs all thunks concurrently, returning Ok values if all succeed or Error with all failures otherwise.
anno all_or_errors [(Vec (Fn [] (Result a e)))] (Result (Vec a) (Vec e))
defn all_or_errors [thunks]
    let settled (settle thunks)
    __partition_results settled 0 [] []

anno __spawn_to_chan [(Scope s_err) (Vec (Fn [] (Result a e))) (Chan (Result a e)) Int] Nil
defn __spawn_to_chan [s thunks out i]
    match (thunks.nth i)
        None
            Nil
        (Some f)
            let _
                s.spawn
                    fn []
                        let _ (out.send (f))
                        Ok Nil
            __spawn_to_chan s thunks out (+ i 1)

anno __collect_first_ok [(Scope s_err) (Chan (Result a e)) Int (Vec e)] (Result a (Vec e))
defn __collect_first_ok [s ch remaining errs]
    if (= remaining 0)
        Error errs
        match (ch.recv)
            None
                Error errs
            (Some r)
                match r
                    (Ok v)
                        s.cancel
                        Ok v
                    (Error e)
                        __collect_first_ok s ch (remaining.- 1) (errs.conj e)

;; Runs all thunks concurrently and returns the first Ok result (cancelling remaining tasks),
;; or Error with all errors if every thunk fails.
anno first_ok [(Vec (Fn [] (Result a e)))] (Result a (Vec e))
defn first_ok [thunks]
    let n (thunks.count)
    if (= n 0)
        Error []
        do
            let out ((Chan (Result a e)) n)
            let res
                scope [s]
                    __spawn_to_chan s thunks out 0
                    Ok (__collect_first_ok s out n [])
            match res
                (Ok inner)
                    inner
                (Error _)
                    Error []

;; Runs all thunks concurrently and returns Some result of the first one to finish (cancelling the rest),
;; or None when thunks is empty.
anno race [(Vec (Fn [] (Result a e)))] (Option (Result a e))
defn race [thunks]
    let n (thunks.count)
    if (= n 0)
        None
        do
            let out ((Chan (Result a e)) n)
            let res
                scope [s]
                    __spawn_to_chan s thunks out 0
                    let winner (out.recv)
                    s.cancel
                    Ok winner
            match res
                (Ok winner)
                    winner
                (Error _)
                    None

;; Runs thunk with a deadline of ms milliseconds, cancelling it and returning TimedOut if it does not finish in time.
anno timeout [Int (Fn [] (Result a e))] (Result a (TimeoutError e))
defn timeout [ms thunk]
    scope {:timeout_ms ms}
        let t (spawn (thunk))
        Ok (t.await)

anno __retry_loop [Int Int (Fn [] (Result a e))] (Result a e)
defn __retry_loop [left delay_ms thunk]
    match (thunk)
        (Ok v)
            Ok v
        (Error e)
            if (left.<= 1)
                Error e
                do
                    sleep delay_ms
                    __retry_loop (left.- 1) delay_ms thunk

;; Calls thunk up to max_attempts times, sleeping delay_ms milliseconds between failed attempts.
anno retry [Int Int (Fn [] (Result a e))] (Result a e)
defn retry [max_attempts delay_ms thunk]
    __retry_loop max_attempts delay_ms thunk

anno __feed_indexed [(Vec a) (Chan [Int a]) Int] Nil
defn __feed_indexed [items jobs i]
    match (items.nth i)
        None
            Nil
        (Some item)
            let _ (jobs.send [i item])
            __feed_indexed items jobs (+ i 1)

anno __pmap_worker [(Chan [Int a]) (Chan [Int b]) (Fn [a] (Result b e))] (Result Nil e)
defn __pmap_worker [jobs results f]
    match (jobs.recv)
        None
            Ok Nil
        (Some [idx item])
            match (f item)
                (Ok val)
                    let _ (results.send [idx val])
                    __pmap_worker jobs results f
                (Error e)
                    Error e

anno __spawn_pmap_workers [(Scope e) Int (Chan [Int a]) (Chan [Int b]) (Fn [a] (Result b e))] Nil
defn __spawn_pmap_workers [s remaining jobs results f]
    if (remaining.<= 0)
        Nil
        do
            let _ (s.spawn (fn [] (__pmap_worker jobs results f)))
            __spawn_pmap_workers s (remaining.- 1) jobs results f

anno __make_none_slots [(Chan [Int b]) Int (Vec (Option b))] (Vec (Option b))
defn __make_none_slots [results n acc]
    if (n.<= 0)
        acc
        __make_none_slots results (n.- 1) (acc.conj None)

anno __collect_slots [(Chan [Int b]) Int (Vec (Option b))] (Vec (Option b))
defn __collect_slots [results remaining slots]
    if (remaining.<= 0)
        slots
        match (results.recv)
            None
                slots
            (Some [idx val])
                let next ((slots.assoc idx (Some val)).unwrap_or slots)
                __collect_slots results (remaining.- 1) next

anno __unwrap_slots [(Vec (Option b)) Int (Vec b)] (Vec b)
defn __unwrap_slots [slots i acc]
    match (slots.nth i)
        None
            acc
        (Some opt)
            match opt
                None
                    __unwrap_slots slots (+ i 1) acc
                (Some v)
                    __unwrap_slots slots (+ i 1) (acc.conj v)

;; Applies fallible function f across items concurrently using up to workers goroutines,
;; preserving input order and failing fast on the first Error.
anno pmap [Int (Vec a) (Fn [a] (Result b e))] (Result (Vec b) e)
defn pmap [workers items f]
    let n (items.count)
    if (= n 0)
        Ok []
        do
            let clamped_low
                if (workers.< 1) 1 workers
            let worker_count
                if (clamped_low.> n) n clamped_low
            let jobs ((Chan [Int a]) worker_count)
            let results ((Chan [Int b]) n)
            scope [s]
                let _
                    s.spawn
                        fn []
                            ensure (jobs.close)
                                __feed_indexed items jobs 0
                                Ok Nil
                __spawn_pmap_workers s worker_count jobs results f
                let empty_slots (__make_none_slots results n [])
                let filled (__collect_slots results n empty_slots)
                Ok (__unwrap_slots filled 0 [])
