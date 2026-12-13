; Pure functional testing module for lm.
; Assertions capture their call-site line/col via &form + source_loc and return a
; nominal Check (empty list = pass; non-empty = Failure records). Tests wrap lazy
; thunks in TestCase/Suite trees, and `run`/`report` execute suites in lm.

import core [derive format]
import core/io [println]

;; A single recorded assertion failure with call-site source coordinates.
derive [Eq ToStr]
    struct Failure {
        ;; Failure description message.
        :msg Str
        ;; 1-based source line of the failing assertion (0 if unknown).
        :line Int
        ;; 1-based source column of the failing assertion (0 if unknown).
        :col Int
    }

anno failure_messages [(List Failure)] (List Str)
defn failure_messages [fs]
    match (fs.first)
        None
            '()
        (Some head)
            (failure_messages (fs.rest)).conj (head :msg)

;; Outcome of one or more assertions (empty list means pass; non-empty holds Failures).
type Check (List Failure)

impl Check
    ;; Reports whether the check recorded zero failures.
    anno passed? [Check] Bool
    defn passed? [(Check fs)]
        = fs '()

    ;; Returns the list of Failures recorded by this check.
    anno failures [Check] (List Failure)
    defn failures [(Check fs)]
        fs

    ;; Returns the failure message strings recorded by this check.
    anno messages [Check] (List Str)
    defn messages [(Check fs)]
        failure_messages fs

;; A single named test case wrapping a lazy assertion thunk.
struct TestCase {
    ;; Display name of the test case.
    :name Str
    ;; Zero-argument function that runs assertions and returns a Check.
    :run (Fn [] Check)
}

;; A named group of nested TestCases and/or child Suites.
struct Suite {
    ;; Display name of the test suite.
    :name Str
    ;; Child tests and nested suites.
    :items (List (Union TestCase Suite))
}

;; Either a single TestCase or a nested Suite.
alias Test (Union TestCase Suite)

;; Execution result of a single TestCase.
struct CaseResult {
    ;; Full slash-joined name of the test case.
    :name Str
    ;; Failures recorded while running the test case (empty if passed).
    :failures (List Failure)
}

impl CaseResult
    ;; Reports whether this test case passed with no failures.
    anno passed? [CaseResult] Bool
    defn passed? [{:failures fs}]
        = fs '()

    ;; Returns the failure message strings for this test case.
    anno messages [CaseResult] (List Str)
    defn messages [{:failures fs}]
        failure_messages fs

;; Aggregated results from running a Test tree.
struct Summary {
    ;; Total number of passing test cases.
    :passed Int
    ;; Total number of failing test cases.
    :failed Int
    ;; Individual results for every executed test case.
    :results (List CaseResult)
}

impl Summary
    ;; Reports whether every test case in the summary passed.
    anno ok? [Summary] Bool
    defn ok? [{:failed n}]
        = n 0

; --- Assertions ---

;; Returns a passing Check with no failures.
anno pass [] Check
defn pass []
    Check '()

;; Returns a failing Check recording msg at explicit source coordinates (line, col).
anno fail_at [Str Int Int] Check
defn fail_at [msg line col]
    Check (list (Failure {:msg msg :line line :col col}))

;; Unconditionally fails a test with msg, capturing the call-site line and column.
defmacro fail [msg]
    let loc (source_loc &form)
    `(~fail_at ~msg ~(loc :line) ~(loc :col))

;; Asserts that actual equals expected, recording failure at (line, col) if they differ.
anno eq_at [a a Int Int] Check
    where (Eq a) (ToStr a)
defn eq_at [actual expected line col]
    if (= actual expected)
        Check '()
        Check (list (Failure {:msg (format "expected {}, got {}" expected actual) :line line :col col}))

;; Asserts that actual equals expected, capturing call-site source coordinates on failure.
defmacro eq [actual expected]
    let loc (source_loc &form)
    `(~eq_at ~actual ~expected ~(loc :line) ~(loc :col))

;; Asserts that actual does not equal unexpected, recording failure at (line, col) if equal.
anno neq_at [a a Int Int] Check
    where (Eq a) (ToStr a)
defn neq_at [actual unexpected line col]
    if (= actual unexpected)
        Check (list (Failure {:msg (format "expected value not equal to {}" unexpected) :line line :col col}))
        Check '()

;; Asserts that actual does not equal unexpected, capturing call-site source coordinates on failure.
defmacro neq [actual unexpected]
    let loc (source_loc &form)
    `(~neq_at ~actual ~unexpected ~(loc :line) ~(loc :col))

;; Asserts that cond is true, recording failure at (line, col) if false.
anno ok_at [Bool Int Int] Check
defn ok_at [cond line col]
    if cond
        Check '()
        Check (list (Failure {:msg "expected true, got false" :line line :col col}))

;; Asserts that cond is true, capturing call-site source coordinates on failure.
defmacro ok [cond]
    let loc (source_loc &form)
    `(~ok_at ~cond ~(loc :line) ~(loc :col))

;; Asserts that cond is false, recording failure at (line, col) if true.
anno is_false_at [Bool Int Int] Check
defn is_false_at [cond line col]
    if cond
        Check (list (Failure {:msg "expected false, got true" :line line :col col}))
        Check '()

;; Asserts that cond is false, capturing call-site source coordinates on failure.
defmacro is_false [cond]
    let loc (source_loc &form)
    `(~is_false_at ~cond ~(loc :line) ~(loc :col))

;; Asserts that an Option value is None, recording failure at (line, col) if Some.
anno is_none_at [(Option a) Int Int] Check
defn is_none_at [val line col]
    match val
        None
            Check '()
        (Some _)
            Check (list (Failure {:msg "expected None, got Some" :line line :col col}))

;; Asserts that an Option value is None, capturing call-site source coordinates on failure.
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

;; Combines multiple Checks into a single Check containing all recorded failures.
anno all [..Check] Check
defn all [..checks]
    Check (collect_checks checks)

anno prefix_all [Str (List Failure)] (List Failure)
defn prefix_all [prefix fs]
    match (fs.first)
        None
            '()
        (Some head)
            (prefix_all prefix (fs.rest)).conj (Failure {:msg (": ".join [prefix (head :msg)]) :line (head :line) :col (head :col)})

;; Prefixes every failure message in a Check with msg.
anno label [Str Check] Check
defn label [msg (Check fs)]
    Check (prefix_all msg fs)

; --- Test & Suite Constructors ---

;; Constructs a TestCase from a name and a zero-argument Check thunk.
anno test_case [Str (Fn [] Check)] TestCase
defn test_case [name run_fn]
    TestCase {:name name :run run_fn}

;; Defines a lazy named TestCase whose body expressions return a Check.
defmacro test [name first ..rest]
    `(~test_case ~name (fn [] ~first ~..rest))

;; Groups one or more Tests (TestCases or nested Suites) under a named Suite.
anno describe [Str ..Test] Suite
defn describe [name ..items]
    Suite {:name name :items items}

; --- Pure lm Runner ---

anno join_path [Str Str] Str
defn join_path [prefix name]
    if (= prefix "")
        name
        "/".join [prefix name]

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

;; Executes a Test tree and returns its aggregated Summary without printing.
anno run [Test] Summary
defn run [t]
    let results (run_prefixed "" t)
    Summary {:passed (count_passed results) :failed (count_failed results) :results results}

anno format_failure [Failure] Str
defn format_failure [{:msg msg :line line :col col}]
    if (= line 0)
        msg
        format "{}:{}: {}" line col msg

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

;; Executes a Test tree, prints per-case results and totals to stdout, and returns the Summary.
anno report [Test] Summary
defn report [t]
    let summary (run t)
    print_results (summary :results)
    println (format "{} ({} passed, {} failed)" (if (summary.ok?) "PASS" "FAIL") (summary :passed) (summary :failed))
    summary
