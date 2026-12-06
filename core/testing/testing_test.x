import core [-> Maybe]
import core/testing [describe test test_case all eq neq ok is_false is_none pass fail label run Check Failure CaseResult Summary]

type Score Int

impl Eq Score
    msg = [a b]
        (unwrap a).= (unwrap b)

anno result_names [(List CaseResult)] (List Str)
defn result_names [xs]
    match (car xs)
        None
            '()
        (Some head)
            cons (head :name) (result_names (cdr xs))

anno result_statuses [(List CaseResult)] (List Bool)
defn result_statuses [xs]
    match (car xs)
        None
            '()
        (Some head)
            cons (head.passed?) (result_statuses (cdr xs))

describe "core/testing"
    describe "pass and fail"
        test "pass succeeds with empty failures"
            let c (pass)
            all
                ok (c.passed?)
                eq (c.failures) '()
                eq (c.messages) '()
        test "fail records failure message"
            let c (fail "something broke")
            all
                is_false (c.passed?)
                eq (c.messages) (list "something broke")

    describe "eq and neq"
        test "eq passes across primitives, collections, structs, Maybe, and custom Eq"
            let maybe_hit (car (list 10 20))
            let maybe_miss (car '())
            all
                eq 42 42
                eq "hello" "hello"
                eq true true
                eq unit unit
                eq (list 1 2 3) (list 1 2 3)
                eq [1 2 3] [1 2 3]
                eq {:x 1 :y "a"} {:x 1 :y "a"}
                eq maybe_hit (Some 10)
                eq maybe_miss None
                eq (Score 7) (Score 7)
        test "eq works naturally in -> pipelines"
            -> 10
                + 5
                eq 15
        test "eq reports expected and actual on mismatch"
            let c (eq 2 3)
            all
                is_false (c.passed?)
                eq (c.messages) (list "expected 3, got 2")
        test "neq passes on unequal values and fails on equal values"
            let bad (neq "same" "same")
            all
                neq 1 2
                neq [1 2] [1 3]
                neq (Score 1) (Score 2)
                is_false (bad.passed?)
                eq (bad.messages) (list "expected value not equal to same")

    describe "ok, is_false, and is_none"
        test "ok and is_false check booleans and format failure messages"
            let bad_ok (ok false)
            let bad_false (is_false true)
            all
                ok true
                is_false false
                is_false (bad_ok.passed?)
                eq (bad_ok.messages) (list "expected true, got false")
                is_false (bad_false.passed?)
                eq (bad_false.messages) (list "expected false, got true")
        test "is_none accepts None and rejects Some values"
            let bad_none (is_none (Some 99))
            all
                is_none None
                is_none (car '())
                is_false (bad_none.passed?)
                eq (bad_none.messages) (list "expected None, got (Some 99)")

    describe "all, label, and source locations"
        test "all with no checks or all passing checks passes"
            all
                ok ((all).passed?)
                ok ((all (eq 1 1) (ok true) (is_none None)).passed?)
        test "all collects every failure message in order"
            let combined
                all
                    eq 1 2
                    ok true
                    is_false true
                    fail "custom"
            all
                is_false (combined.passed?)
                eq (combined.messages) (list "expected 2, got 1" "expected false, got true" "custom")
        test "label leaves passing checks empty and prefixes failing checks"
            let ok_labeled (label "step 1" (eq 3 3))
            let err_labeled (label "step 2" (all (eq 1 2) (ok false)))
            all
                ok (ok_labeled.passed?)
                eq (ok_labeled.failures) '()
                is_false (err_labeled.passed?)
                eq (err_labeled.messages) (list "step 2: expected 2, got 1" "step 2: expected true, got false")
        test "captures per-assertion line and col including pipelines and label"
            let first_bad
                eq 1 2
            let second_bad (label "ctx" (ok false))
            let piped_bad
                -> 10
                    + 5
                    eq 99
            let f1
                match (car (first_bad.failures))
                    None
                        Failure {:msg "" :line 0 :col 0}
                    (Some f)
                        f
            let f2
                match (car (second_bad.failures))
                    None
                        Failure {:msg "" :line 0 :col 0}
                    (Some f)
                        f
            let f3
                match (car (piped_bad.failures))
                    None
                        Failure {:msg "" :line 0 :col 0}
                    (Some f)
                        f
            all
                eq (f1 :msg) "expected 2, got 1"
                neq (f1 :line) 0
                eq (f1 :col) 17
                eq (f2 :msg) "ctx: expected true, got false"
                eq (f2 :line) (+ (f1 :line) 1)
                eq (f2 :col) 41
                eq (f3 :msg) "expected 99, got 15"
                eq (f3 :line) (+ (f1 :line) 5)
                eq (f3 :col) 21
                eq f1 (Failure {:msg "expected 2, got 1" :line (f1 :line) :col 17})

    describe "suite runner"
        test "run executes nested suites, test_case, and computes Summary"
            let inner
                describe "outer"
                    describe "inner"
                        test "passes"
                            eq (+ 1 2) 3
                        test_case "plain fn fails"
                            fn []
                                eq 1 9
                    test "top leaf"
                        ok true
            let summary (run inner)
            all
                is_false (summary.ok?)
                eq (summary :passed) 2
                eq (summary :failed) 1
                eq (result_names (summary :results)) (list "outer/inner/passes" "outer/inner/plain fn fails" "outer/top leaf")
                eq (result_statuses (summary :results)) (list true false true)
        test "Summary.ok? is true when all cases pass"
            let summary
                run
                    describe "green"
                        test "a"
                            ok true
                        test "b"
                            eq "x" "x"
            all
                ok (summary.ok?)
                eq (summary :passed) 2
                eq (summary :failed) 0
