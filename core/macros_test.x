import core [cond -> ->> and or derive format try]
import core/os [exit]
import core/testing [describe test all eq neq ok is_false is_none]

derive [Eq ToStr]
    struct Profile {:city Str}

derive [Eq ToStr]
    struct User {:name Str :age Int :profile Profile}

derive [Eq ToStr]
    struct Box [a] {:val a}

derive [Eq ToStr]
    type Tag [a] a

derive [Eq ToStr]
    enum Shape
        Point
        Circle Int
        Rect Int Int

impl User
    anno label [User] Str
    defn label [u]
        ":".join [(u :name) ((u :age).to_str)]

    anno greet [User Str] Str
    defn greet [u prefix]
        " ".join [prefix (u :name)]

protocol Printable [a]
    anno show [a] Str

impl Printable Int
    defn show [n]
        "#".concat (n.to_str)

anno cat [Str Str] Str
defn cat [a b]
    a.concat b

anno shout [Str] Str
defn shout [s]
    s.concat "!"

anno wrap [Str Str Str] Str
defn wrap [s left right]
    "".join [left s right]

anno classify [Int] Str
defn classify [n]
    cond
        (= n 0) "zero"
        (= n 1) "one"
        else "many"

anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match (xs.first)
        None
            '()
        (Some head)
            (map f (xs.rest)).conj (f head)

anno filter [(Fn [a] Bool) (List a)] (List a)
defn filter [pred xs]
    match (xs.first)
        None
            '()
        (Some head)
            if (pred head) ((filter pred (xs.rest)).conj head) (filter pred (xs.rest))

anno reduce [(Fn [b a] b) b (List a)] b
defn reduce [f acc xs]
    match (xs.first)
        None
            acc
        (Some head)
            reduce f (f acc head) (xs.rest)

anno not_two [Int] Bool
defn not_two [n]
    if (= n 2) false true

describe "core/macros"
    describe "cond"
        test "selects first matching branch and ignores later matches"
            let res
                cond
                    (= 1 2) "first"
                    (= 2 2) "second"
                    (= 3 3) "third"
                    else "none"
            eq res "second"
        test "falls through to Nil when no clause matches and no else is provided"
            let res
                cond
                    (= 1 2) Nil
                    false Nil
            eq res Nil
        test "supports else and true catch-all branches with clean non-Union return type"
            let r_else
                cond
                    (= 1 2) "nope"
                    else "fallback"
            let r_true
                cond
                    (= 1 2) "nope"
                    true "fallback-true"
            all
                eq r_else "fallback"
                eq r_true "fallback-true"
        test "works inside defn, anonymous fn, and nested cond"
            let tags
                map
                    fn [n]
                        cond
                            (= n 10)
                                cond
                                    (= 1 1) "ten"
                                    else "never"
                            else "other"
                    list 10 3
            all
                eq (classify 0) "zero"
                eq (classify 1) "one"
                eq (classify 9) "many"
                eq tags (list "ten" "other")

    describe "thread-first (->)"
        test "handles single value and inline arithmetic pipelines"
            all
                eq (-> 42) 42
                eq (-> 10 (+ 5) (+ 27)) 42
        test "threads through unbound messages, multi-arg calls, and bare functions"
            let u (User {:name "alice" :age 30 :profile (Profile {:city "Paris"})})
            let res
                -> u
                    User.greet "hello"
                    wrap "[" "]"
                    shout
            eq res "[hello alice]!"
        test "threads through inline and multiline anonymous fn steps"
            let u (User {:name "alice" :age 30 :profile (Profile {:city "Paris"})})
            let multiline
                -> u
                    User.label
                    (fn [s] ("label=".concat s))
            let inline (-> u User.label (fn [s] ("inline=".concat s)))
            all
                eq multiline "label=alice:30"
                eq inline "inline=alice:30"
        test "threads through keyword struct reads and immutable chained writes"
            let u (User {:name "alice" :age 30 :profile (Profile {:city "Paris"})})
            let city_inline (-> u :profile :city)
            let city_multiline
                -> u
                    :profile
                    :city
            let updated
                -> u
                    :age 31
                    :name "bob"
            all
                eq city_inline "Paris"
                eq city_multiline "Paris"
                eq (u.label) "alice:30"
                eq (updated.label) "bob:31"
        test "threads through Vec messages"
            let n (-> [1 2] (Vec.conj 3) (Vec.conj 4) Vec.count)
            eq n 4
        test "threads through leading .fn partial type function calls"
            let u (User {:name "alice" :age 30 :profile (Profile {:city "Paris"})})
            let ml
                -> u
                    .greet "hi"
                    shout
            let inl (-> u .label shout)
            let v_ml
                -> [1 2]
                    .conj 3
                    .conj 4
                    .count
            let v_inl (-> [1 2] (.conj 3) .count)
            let proto_res
                -> 9
                    .show
            all
                eq ml "hi alice!"
                eq inl "alice:30!"
                eq v_ml 4
                eq v_inl 3
                eq proto_res "#9"

    describe "thread-last (->>)"
        test "handles single value and inline pipelines"
            all
                eq (->> 99) 99
                eq (->> "c" (cat "b-") (cat "a-")) "a-b-c"
        test "threads list pipelines through filter, map, reduce, type messages, and protocol methods"
            let via_type
                ->> (list 1 2 3 4)
                    filter not_two
                    map Int.show
                    reduce cat ""
            let via_proto
                ->> (list 7 8)
                    map Printable.show
                    reduce cat ""
            let via_fn
                ->> (list 1 2 3)
                    map (fn [n] (+ n 10))
                    (fn [xs] (reduce + 0 xs))
            all
                eq via_type "#1#3#4"
                eq via_proto "#7#8"
                eq via_fn 36

    describe "and / or"
        test "handles 0, 1, and multiple operands"
            all
                ok (and)
                ok (and true)
                is_false (and false)
                ok (and true true true)
                is_false (and true false true)
                is_false (or)
                ok (or true)
                is_false (or false)
                ok (or false true false)
                is_false (or false false)

        test "short-circuits before evaluating later branches"
            anno boom [] Bool
            defn boom []
                exit 99
                true
            all
                is_false (and false (boom))
                ok (or true (boom))

    describe "derive [Eq], local, and destructuring"
        test "derive [Eq] works on concrete and parameterized structs, types, and enums"
            local [u1 (User {:name "alice" :age 30 :profile (Profile {:city "Paris"})})
                   u2 (User {:name "alice" :age 30 :profile (Profile {:city "Paris"})})
                   u3 (User {:name "bob" :age 30 :profile (Profile {:city "Paris"})})]
                all
                    eq u1 u2
                    neq u1 u3
                    eq (Box {:val 42}) (Box {:val 42})
                    neq (Box {:val 42}) (Box {:val 99})
                    eq (Tag "ok") (Tag "ok")
                    neq (Tag "ok") (Tag "no")
                    eq Point Point
                    neq Point (Circle 1)
                    eq (Rect 3 4) (Rect 3 4)
                    neq (Rect 3 4) (Rect 3 5)

        test "local scopes sequential bindings, shadows outer bindings, and supports destructuring"
            let outer 100
            let res
                local [outer 10
                       {:name n :profile {:city c}} (User {:name "ada" :age outer :profile (Profile {:city "London"})})
                       (Tag t) (Tag "v1")
                       [k v] ["env" "prod"]]
                    "".join [n "@" c ":" t ":" k "=" v ":" (outer.to_str)]
            all
                eq outer 100
                eq res "ada@London:v1:env=prod:10"

        test "match supports deep struct and nested tuple patterns"
            let u (User {:name "alice" :age 30 :profile (Profile {:city "Paris"})})
            let city_check
                match u
                    {:name "alice" :profile {:city c}}
                        "alice-in-".concat c
                    {:name n}
                        n
            eq city_check "alice-in-Paris"

        test "unwrap extracts unnamed struct from concrete and generic nominal structs"
            let u (User {:name "alice" :age 30 :profile (Profile {:city "Paris"})})
            let raw (unwrap u)
            let raw_box (unwrap (Box {:val 42}))
            all
                eq (raw :name) "alice"
                eq (raw :age) 30
                eq (raw_box :val) 42
                eq (User raw) u

        test "parameter destructuring works uniformly in defn, impl defn, and anonymous fn"
            anno user_summary [User] Str
            defn user_summary [{:name n :profile {:city c}}]
                "@".join [n c]

            anno swap_pair [[a b]] [b a]
            defn swap_pair [[a b]]
                [b a]

            anno tag_label [(Tag Str)] Str
            defn tag_label [(Tag s)]
                "#".concat s

            let u (User {:name "ada" :age 36 :profile (Profile {:city "London"})})
            let cities (map (fn [{:profile {:city c}}] c) (list u))
            let unwrapped_tags (map (fn [(Tag s)] s) (list (Tag "a") (Tag "b")))
            let piped (-> u (fn [{:name n :age a}] (":".join [n (a.to_str)])))
            all
                eq (user_summary u) "ada@London"
                eq (swap_pair ["k" 1]) [1 "k"]
                eq (tag_label (Tag "v1")) "#v1"
                eq cities (list "London")
                eq unwrapped_tags (list "a" "b")
                eq piped "ada:36"

    describe "derive [ToStr] and format"
        test "derive [ToStr] formats concrete and parameterized structs, types, and enums"
            let u (User {:name "alice" :age 30 :profile (Profile {:city "Paris"})})
            all
                eq (u.to_str) "(User {:age 30 :name alice :profile (Profile {:city Paris})})"
                eq ((Box {:val 42}).to_str) "(Box {:val 42})"
                eq ((Tag "ok").to_str) "(Tag ok)"
                eq (Point.to_str) "Point"
                eq ((Circle 5).to_str) "(Circle 5)"
                eq ((Rect 3 4).to_str) "(Rect 3 4)"

        test "format interpolates heterogeneous ToStr values and literal brace escapes"
            let u (User {:name "ada" :age 36 :profile (Profile {:city "London"})})
            all
                eq (format "") ""
                eq (format "hello") "hello"
                eq (format "{}" 42) "42"
                eq (format "user {} age {} active={}" (u :name) (u :age) true) "user ada age 36 active=true"
                eq (format "{{}} = {{{}}}" 7) "{} = {7}"
                eq (format "shape={}" (Rect 2 5)) "shape=(Rect 2 5)"
                eq (format "nums={}" ([1 2 3].map ToStr.to_str)) "nums=[ 1 2 3 ]"

    describe "try"
        test "unwraps sequential Results, supports destructuring, and short-circuits on first Error"
            anno step_parse [Str] (Result Int Str)
            defn step_parse [s]
                (s.parse_int).ok_or (format "bad int: {}" s)

            anno step_pair [Int] (Result [Int Int] Str)
            defn step_pair [n]
                if (n.> 0) (Ok [n (n.* 2)]) (Error "non-positive")

            anno run_steps [Str Str] (Result Str Str)
            defn run_steps [a b]
                try [x     (step_parse a)
                    ,[p q] (step_pair x)
                    ,y     (step_parse b)]
                    Ok (format "{}:{}:{}" p q y)

            let empty_try
                try []
                    Ok 99

            let multi_body
                try [x (step_parse "10")]
                    let doubled (x.* 2)
                    Ok (+ doubled 1)

            all
                eq (run_steps "5" "7") (Ok "5:10:7")
                eq (run_steps "nope" "7") (Error "bad int: nope")
                eq (run_steps "-2" "nope") (Error "non-positive")
                eq (run_steps "5" "bad") (Error "bad int: bad")
                eq empty_try (Ok 99)
                eq multi_body (Ok 21)
