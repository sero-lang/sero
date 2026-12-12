import core [derive]
import core/cmd [$!]
import core/conc [
    Scope Task Chan SelectCase
    SendError ChannelClosed
    TimeoutError TimedOut Failed
    scope spawn try_spawn spawn_ok ensure select
    chan sleep
    settle all_or_errors first_ok race timeout retry pmap
]
import core/testing [describe test all eq ok is_false is_none]

derive [Eq ToStr]
    enum DashErr
        UserFailed Str
        OrdersFailed Int

anno fetch_user [Int] (Result Str Str)
defn fetch_user [id]
    sleep 10
    if (= id 0)
        Error "missing-user"
        Ok ("user:".concat (id.to_str))

anno fetch_orders [Int] (Result Int Int)
defn fetch_orders [id]
    sleep 10
    if (id.< 0)
        Error 500
        Ok (+ id 100)

anno load_dashboard [Int] (Result [Str Int] DashErr)
defn load_dashboard [id]
    scope
        let u (spawn ((fetch_user id).map_err UserFailed))
        let o (spawn ((fetch_orders id).map_err OrdersFailed))
        Ok [(u.await) (o.await)]

anno spin_forever [Int] (Result Nil Str)
defn spin_forever [n]
    spin_forever (+ n 1)

anno start_helper [(Scope Str) (Chan Str)] (Task Nil)
defn start_helper [s out]
    s.spawn
        fn []
            ensure (do (let _ (out.send "helper-cleaned")) Nil)
                sleep 5000
                Ok Nil

anno produce_nums [(Chan Int) Int Int] (Result Nil Str)
defn produce_nums [out cur limit]
    if (cur.> limit)
        Ok Nil
        do
            let _ (out.send cur)
            produce_nums out (+ cur 1) limit

anno transform_nums [(Chan Int) (Chan Int)] (Result Nil Str)
defn transform_nums [in out]
    match (in.recv)
        None
            Ok Nil
        (Some x)
            let _ (out.send (+ x x))
            transform_nums in out

anno sum_chan [(Chan Int) Int] (Result Int Str)
defn sum_chan [in acc]
    match (in.recv)
        None
            Ok acc
        (Some x)
            sum_chan in (+ acc x)

enum CounterMsg
    Inc Int
    Get (Chan Int)

anno counter_actor [(Chan CounterMsg) Int] (Result Nil Str)
defn counter_actor [inbox state]
    match (inbox.recv)
        None
            Ok Nil
        (Some msg)
            match msg
                (Inc delta)
                    counter_actor inbox (+ state delta)
                (Get reply)
                    let _ (reply.send state)
                    counter_actor inbox state

anno empty_tasks [] (Vec (Fn [] (Result Int Str)))
defn empty_tasks []
    []

anno empty_ints [] (Vec Int)
defn empty_ints []
    []

anno roundtrip_chan [(Chan Int) Int] (Option Int)
defn roundtrip_chan [ch v]
    let _ (ch.send v)
    ch.recv

describe "core/conc"
    describe "scope, spawn, try_spawn, spawn_ok, ensure"
        test "fan-out with tagged errors via Result.map_err"
            all
                eq (load_dashboard 7) (Ok ["user:7" 107])
                eq (load_dashboard 0) (Error (UserFailed "missing-user"))
                eq (load_dashboard (0.- 1)) (Error (OrdersFailed 500))

        test "explicit scope [s], passing Scope handle to helpers, and s.cancel"
            let log ((Chan Str) 4)
            let res
                scope [s]
                    let _ (start_helper s log)
                    let quick (spawn_ok (+ 20 22))
                    sleep 15
                    s.cancel
                    Ok (quick.await)
            log.close
            all
                eq res (Ok 42)
                eq (log.recv) (Some "helper-cleaned")

        test "try_spawn isolates non-fatal errors without cancelling siblings"
            let res
                scope
                    let maybe_user (try_spawn (fetch_user 0))
                    let ok_orders (spawn (fetch_orders 5))
                    let fallback ((maybe_user.await).unwrap_or "guest")
                    Ok [fallback (ok_orders.await)]
            eq res (Ok ["guest" 105])

        test "scope {:timeout_ms ...} cancels slow CPU/sleep tasks and runs ensure"
            let cleanups ((Chan Str) 2)
            let timed
                scope {:timeout_ms 30}
                    let _
                        spawn
                            ensure (do (let _ (cleanups.send "cpu-stopped")) Nil)
                                spin_forever 0
                    sleep 5000
                    Ok "never"
            cleanups.close
            let fast
                scope {:timeout_ms 500}
                    let t (spawn_ok (+ 1 2))
                    Ok (t.await)
            let err_before_timeout
                scope {:timeout_ms 500}
                    let _
                        spawn
                            sleep 10
                            Error "early-fail"
                    sleep 5000
                    Ok "never"
            all
                eq timed (Error TimedOut)
                eq (cleanups.recv) (Some "cpu-stopped")
                eq fast (Ok 3)
                eq err_before_timeout (Error (Failed "early-fail"))

        test "scope accepts [s] {:timeout_ms ...} in either order and cancels subprocesses"
            let a
                scope [s] {:timeout_ms 500}
                    let t (s.spawn (fn [] (Ok 10)))
                    Ok (t.await)
            let b
                scope {:timeout_ms 500} [s]
                    let t (s.spawn (fn [] (Ok 20)))
                    Ok (t.await)
            let cmd_timed
                scope {:timeout_ms 40}
                    let t (spawn ($! sleep 10))
                    Ok (t.await)
            all
                eq a (Ok 10)
                eq b (Ok 20)
                eq cmd_timed (Error TimedOut)

        test "nested scopes keep independent error types and propagate cancellation"
            let log ((Chan Str) 2)
            let res
                scope
                    let _
                        spawn
                            let _
                                scope
                                    let _
                                        spawn
                                            ensure (do (let _ (log.send "inner-cleaned")) Nil)
                                                sleep 5000
                                                Ok 1
                                    sleep 5000
                                    Ok 1
                            Ok Nil
                    let _
                        spawn
                            sleep 15
                            Error "outer-err"
                    sleep 5000
                    Ok Nil
            log.close
            all
                eq res (Error "outer-err")
                eq (log.recv) (Some "inner-cleaned")

    describe "channels, select, pipelines, and self-hosted actors"
        test "safe idempotent channel close, buffered drain, and bidirectional chan"
            let ch ((Chan Str) 2)
            let s1 (ch.send "first")
            let s2 (ch.send "second")
            ch.close
            ch.close
            let s3 (ch.send "third")
            let inferred (roundtrip_chan (chan 1) 77)
            all
                eq s1 (Ok Nil)
                eq s2 (Ok Nil)
                eq s3 (Error ChannelClosed)
                eq (ch.recv) (Some "first")
                eq (ch.recv) (Some "second")
                is_none (ch.recv)
                eq inferred (Some 77)

        test "multi-stage pipeline with back-pressure and ensure"
            let stage1 ((Chan Int) 4)
            let stage2 ((Chan Int) 4)
            let res
                scope
                    let _
                        spawn
                            ensure (stage1.close)
                                produce_nums stage1 1 50
                    let _
                        spawn
                            ensure (stage2.close)
                                transform_nums stage1 stage2
                    let total (spawn (sum_chan stage2 0))
                    Ok (total.await)
            eq res (Ok 2550)

        test "select macro multiplexes recv, send, and after"
            let rx ((Chan Str) 1)
            let tx ((Chan Int) 1)
            let idle ((Chan Int) 0)
            let _ (rx.send "ping")
            let got_rx
                select
                    (recv rx msg)
                        msg.unwrap_or "closed"
                    (after 500)
                        "timeout"
            let got_after
                select
                    (recv idle _)
                        "never"
                    (after 15)
                        "timer"
            let got_send
                select
                    (send tx 99 r)
                        match r
                            (Ok _)
                                "sent"
                            (Error ChannelClosed)
                                "closed"
                    (after 500)
                        "timeout"
            let rx2 ((Chan Int) 1)
            let _ (rx2.send 1)
            let ignored_recv
                select
                    (recv rx2)
                        "got-ignored"
                    (after 500)
                        "timeout"
            let ignored_send
                select
                    (send rx2 2)
                        "sent-ignored"
                    (after 500)
                        "timeout"
            all
                eq got_rx "ping"
                eq got_after "timer"
                eq got_send "sent"
                eq (tx.recv) (Some 99)
                eq ignored_recv "got-ignored"
                eq ignored_send "sent-ignored"
                eq (rx2.recv) (Some 2)

        test "self-hosted actor pattern over scope + Chan + TCO"
            let inbox ((Chan CounterMsg) 8)
            let res
                scope
                    let _ (spawn (counter_actor inbox 0))
                    let _ (inbox.send (Inc 10))
                    let _ (inbox.send (Inc 32))
                    let reply ((Chan Int) 1)
                    let _ (inbox.send (Get reply))
                    let current ((reply.recv).unwrap_or (0.- 1))
                    inbox.close
                    Ok current
            eq res (Ok 42)

    describe "combinators"
        test "settle collects all Ok and Error in input order"
            let tasks [
                (fn [] (do (sleep 20) (Ok 1)))
                (fn [] (do (sleep 5) (Error "bad")))
                (fn [] (do (sleep 10) (Ok 3)))
            ]
            all
                eq (settle tasks) [(Ok 1) (Error "bad") (Ok 3)]
                eq (settle (empty_tasks)) []

        test "all_or_errors succeeds only if all succeed, else collects all errors"
            let all_ok [
                (fn [] (do (sleep 15) (Ok 10)))
                (fn [] (do (sleep 5) (Ok 20)))
            ]
            let mixed [
                (fn [] (Error "e1"))
                (fn [] (Ok 1))
                (fn [] (Error "e2"))
            ]
            all
                eq (all_or_errors all_ok) (Ok [10 20])
                eq (all_or_errors mixed) (Error ["e1" "e2"])
                eq (all_or_errors (empty_tasks)) (Ok [])

        test "first_ok returns first Ok and cancels losers, or collects all errors"
            let cleaned ((Chan Str) 2)
            let slow_task
                fn []
                    ensure (do (let _ (cleaned.send "loser-cancelled")) Nil)
                        sleep 5000
                        Ok "slow"
            let fail_task
                fn []
                    sleep 5
                    Error "fail-fast"
            let fast_task
                fn []
                    sleep 15
                    Ok "fast-win"
            let winner (first_ok [slow_task fail_task fast_task])
            cleaned.close
            let all_fail
                first_ok [
                    (fn [] (Error "e1"))
                    (fn [] (Error "e2"))
                ]
            let all_fail_len
                match all_fail
                    (Ok _)
                        0.- 1
                    (Error es)
                        es.count
            all
                eq winner (Ok "fast-win")
                eq (cleaned.recv) (Some "loser-cancelled")
                eq all_fail_len 2
                eq (first_ok (empty_tasks)) (Error [])

        test "race returns first completed result (Ok or Error) and cancels losers"
            let cleaned ((Chan Str) 2)
            let slow_race
                fn []
                    ensure (do (let _ (cleaned.send "race-loser-cleaned")) Nil)
                        sleep 5000
                        Ok 1
            let fast_err
                fn []
                    sleep 10
                    Error "quick-err"
            let err_win (race [slow_race fast_err])
            cleaned.close
            all
                eq err_win (Some (Error "quick-err"))
                eq (cleaned.recv) (Some "race-loser-cleaned")
                is_none (race (empty_tasks))

        test "timeout wraps slow thunks with TimeoutError"
            let ok_res (timeout 500 (fn [] (do (sleep 5) (Ok 7))))
            let timed (timeout 25 (fn [] (do (sleep 5000) (Ok 7))))
            let failed (timeout 500 (fn [] (Error "nope")))
            all
                eq ok_res (Ok 7)
                eq timed (Error TimedOut)
                eq failed (Error (Failed "nope"))

        test "retry succeeds after transient failures or returns final error"
            let attempts ((Chan Int) 4)
            let _ (attempts.send 1)
            let _ (attempts.send 2)
            let _ (attempts.send 3)
            attempts.close
            let recovered
                retry 4 5
                    fn []
                        match (attempts.recv)
                            (Some 3)
                                Ok "recovered"
                            (Some n)
                                Error ("attempt-".concat (n.to_str))
                            None
                                Error "exhausted"
            let gave_up
                retry 2 5 (fn [] (Error "still-down"))
            all
                eq recovered (Ok "recovered")
                eq gave_up (Error "still-down")

        test "pmap runs bounded parallel map preserving exact order and fails fast"
            let nums [1 2 3 4 5 6 7 8]
            let doubled
                pmap 3 nums
                    fn [x]
                        sleep (if (= x 1) 20 5)
                        Ok (+ x x)
            let failed
                pmap 3 nums
                    fn [x]
                        if (= x 4)
                            Error "bad-four"
                            do
                                sleep 50
                                Ok x
            let empty_res
                pmap 4 (empty_ints)
                    fn [x]
                        if false
                            Error "never"
                            Ok x
            all
                eq doubled (Ok [2 4 6 8 10 12 14 16])
                eq failed (Error "bad-four")
                eq empty_res (Ok [])
