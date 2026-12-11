; Pure functional testing module for lm.
; Assertions capture their call-site line/col via &form + source_loc and return a
; nominal Check (empty list = pass; non-empty = Failure records). Tests wrap lazy
; thunks in TestCase/Suite trees, and `run`/`report` execute suites in lm.

import core [derive format]
import core/io [println]

derive [Eq]
    struct Failure {
        :msg Str
        :line Int
        :col Int
    }

anno failure_messages [(List Failure)] (List Str)
defn failure_messages [fs]
    match (fs.first)
        None
            '()
        (Some head)
            (failure_messages (fs.rest)).conj (head :msg)

type Check (List Failure)

impl Check
    anno passed? [Check] Bool
    msg passed? [(Check fs)]
        = fs '()

    anno failures [Check] (List Failure)
    msg failures [(Check fs)]
        fs

    anno messages [Check] (List Str)
    msg messages [(Check fs)]
        failure_messages fs

struct TestCase {
    :name Str
    :run (Fn [] Check)
}

struct Suite {
    :name Str
    :items (List (Union TestCase Suite))
}

alias Test (Union TestCase Suite)

struct CaseResult {
    :name Str
    :failures (List Failure)
}

impl CaseResult
    anno passed? [CaseResult] Bool
    msg passed? [{:failures fs}]
        = fs '()

    anno messages [CaseResult] (List Str)
    msg messages [{:failures fs}]
        failure_messages fs

struct Summary {
    :passed Int
    :failed Int
    :results (List CaseResult)
}

impl Summary
    anno ok? [Summary] Bool
    msg ok? [{:failed n}]
        = n 0

; --- Assertions ---

anno pass [] Check
defn pass []
    Check '()

anno fail_at [Str Int Int] Check
defn fail_at [msg line col]
    Check (list (Failure {:msg msg :line line :col col}))

defmacro fail [msg]
    let loc (source_loc &form)
    `(~fail_at ~msg ~(loc :line) ~(loc :col))

anno eq_at [a a Int Int] Check
    where (Eq a)
defn eq_at [actual expected line col]
    if (= actual expected)
        Check '()
        Check (list (Failure {:msg (concat "expected " (str expected) ", got " (str actual)) :line line :col col}))

defmacro eq [actual expected]
    let loc (source_loc &form)
    `(~eq_at ~actual ~expected ~(loc :line) ~(loc :col))

anno neq_at [a a Int Int] Check
    where (Eq a)
defn neq_at [actual unexpected line col]
    if (= actual unexpected)
        Check (list (Failure {:msg (concat "expected value not equal to " (str unexpected)) :line line :col col}))
        Check '()

defmacro neq [actual unexpected]
    let loc (source_loc &form)
    `(~neq_at ~actual ~unexpected ~(loc :line) ~(loc :col))

anno ok_at [Bool Int Int] Check
defn ok_at [cond line col]
    if cond
        Check '()
        Check (list (Failure {:msg "expected true, got false" :line line :col col}))

defmacro ok [cond]
    let loc (source_loc &form)
    `(~ok_at ~cond ~(loc :line) ~(loc :col))

anno is_false_at [Bool Int Int] Check
defn is_false_at [cond line col]
    if cond
        Check (list (Failure {:msg "expected false, got true" :line line :col col}))
        Check '()

defmacro is_false [cond]
    let loc (source_loc &form)
    `(~is_false_at ~cond ~(loc :line) ~(loc :col))

anno is_none_at [(Option a) Int Int] Check
defn is_none_at [val line col]
    match val
        None
            Check '()
        (Some other)
            Check (list (Failure {:msg (concat "expected None, got (Some " (str other) ")") :line line :col col}))

defmacro is_none [val]
    let loc (source_loc &form)
    `(~is_none_at ~val ~(loc :line) ~(loc :col))

anno collect_checks [(List Check)] (List Failure)
defn collect_checks [checks]
    match (checks.first)
        None
            '()
        (Some head)
            (unwrap head).concat (collect_checks (checks.rest))

anno all [..Check] Check
defn all [..checks]
    Check (collect_checks checks)

anno prefix_all [Str (List Failure)] (List Failure)
defn prefix_all [prefix fs]
    match (fs.first)
        None
            '()
        (Some head)
            (prefix_all prefix (fs.rest)).conj (Failure {:msg (concat prefix ": " (head :msg)) :line (head :line) :col (head :col)})

anno label [Str Check] Check
defn label [msg (Check fs)]
    Check (prefix_all msg fs)

; --- Test & Suite Constructors ---

anno test_case [Str (Fn [] Check)] TestCase
defn test_case [name run_fn]
    TestCase {:name name :run run_fn}

defmacro test [name first ..rest]
    `(~test_case ~name (fn [] ~first ~..rest))

anno describe [Str ..Test] Suite
defn describe [name ..items]
    Suite {:name name :items items}

; --- Pure lm Runner ---

anno join_path [Str Str] Str
defn join_path [prefix name]
    if (= prefix "")
        name
        concat prefix "/" name

anno map_concat [(Fn [a] (List b)) (List a)] (List b)
defn map_concat [f xs]
    match (xs.first)
        None
            '()
        (Some head)
            (f head).concat (map_concat f (xs.rest))

anno run_prefixed [Str Test] (List CaseResult)
defn run_prefixed [prefix item]
    match item
        (TestCase {:name tc_name :run fn_run})
            list (CaseResult {:name (join_path prefix tc_name) :failures (unwrap (fn_run))})
        (Suite {:name s_name :items s_items})
            local [next_prefix (join_path prefix s_name)]
                map_concat (fn [child] (run_prefixed next_prefix child)) s_items

anno count_passed [(List CaseResult)] Int
defn count_passed [results]
    match (results.first)
        None
            0
        (Some head)
            + (if (head.passed?) 1 0) (count_passed (results.rest))

anno count_failed [(List CaseResult)] Int
defn count_failed [results]
    match (results.first)
        None
            0
        (Some head)
            + (if (head.passed?) 0 1) (count_failed (results.rest))

anno run [Test] Summary
defn run [t]
    let results (run_prefixed "" t)
    Summary {:passed (count_passed results) :failed (count_failed results) :results results}

anno format_failure [Failure] Str
defn format_failure [{:msg msg :line line :col col}]
    if (= line 0)
        msg
        concat (str line) ":" (str col) ": " msg

anno print_failures [(List Failure)] Nil
defn print_failures [fs]
    match (fs.first)
        None
            Nil
        (Some head)
            println (format "        {}" (format_failure head))
            print_failures (fs.rest)

anno print_results [(List CaseResult)] Nil
defn print_results [results]
    match (results.first)
        None
            Nil
        (Some head)
            if (head.passed?)
                println (format "    PASS: {}" (head :name))
                do
                    println (format "    FAIL: {}" (head :name))
                    print_failures (head :failures)
            print_results (results.rest)

anno report [Test] Summary
defn report [t]
    let summary (run t)
    print_results (summary :results)
    println (format "{} ({} passed, {} failed)" (if (summary.ok?) "PASS" "FAIL") (summary :passed) (summary :failed))
    summary
