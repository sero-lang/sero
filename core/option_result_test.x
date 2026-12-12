import core [-> derive]
import core/testing [describe test all eq ok is_false]

derive [Eq ToStr]
    enum WrappedErr
        Tag Str

anno map_list [(Fn [a] b) (List a)] (List b)
defn map_list [f xs]
    match (xs.first)
        None
            '()
        (Some head)
            (map_list f (xs.rest)).conj (f head)

anno check_int [Bool] (Result Int Str)
defn check_int [flag]
    if flag (Ok 42) (Error "bad")

describe "prelude Option and Result"
    test "Option inherent messages: some?, none?, unwrap_or (direct, wildcard, bound, unbound, pipeline)"
        let hit (Some 10)
        let miss None
        let bound_unwrap miss.unwrap_or
        let some_flags (map_list Option.some? (list (Some 1) None (Some 2)))
        let none_flags (map_list Option.none? (list (Some 1) None (Some 2)))
        all
            ok (hit.some?)
            is_false (hit.none?)
            is_false (miss.some?)
            ok (miss.none?)
            eq (hit.unwrap_or 99) 10
            eq (miss.unwrap_or 99) 99
            eq (bound_unwrap 7) 7
            eq (bound_unwrap "fallback") "fallback"
            eq (-> ((list 5 6).first) (.unwrap_or 0)) 5
            eq (-> (List.first '()) (.unwrap_or 0)) 0
            eq some_flags (list true false true)
            eq none_flags (list false true false)

    test "Result inherent messages: ok?, error?, unwrap_or (direct, wildcard, bound, unbound, pipeline)"
        let good (check_int true)
        let bad (check_int false)
        let wild_err (Error "oops")
        let ok_flags (map_list Result.ok? (list good bad))
        let err_flags (map_list Result.error? (list good bad))
        all
            ok (good.ok?)
            is_false (good.error?)
            is_false (bad.ok?)
            ok (bad.error?)
            ok (wild_err.error?)
            is_false (wild_err.ok?)
            eq (good.unwrap_or 0) 42
            eq (bad.unwrap_or 99) 99
            eq (wild_err.unwrap_or 7) 7
            eq (-> bad (.unwrap_or 12)) 12
            eq (good.map_err Tag) (Ok 42)
            eq (bad.map_err Tag) (Error (Tag "bad"))
            eq (bad.map_err (fn [e] ("err:".concat e))) (Error "err:bad")
            eq (-> bad (.map_err Tag)) (Error (Tag "bad"))
            eq (Result.map_err bad Tag) (Error (Tag "bad"))
            eq ok_flags (list true false)
            eq err_flags (list false true)

    test "Option.map, Option.and_then, and Option.ok_or"
        anno half_opt [Int] (Option Int)
        defn half_opt [n]
            if (= (n.rem 2) (Some 0)) (n.quot 2) None

        anno add5 [Int] Int
        defn add5 [x]
            + x 5

        let hit (Some 10)
        let miss None
        let typed_miss (if false (Some 1) None)
        all
            eq (hit.map (fn [x] (+ x 5))) (Some 15)
            eq (miss.map add5) None
            eq (typed_miss.map (fn [x] (+ x 5))) None
            eq (hit.and_then half_opt) (Some 5)
            eq ((Some 9).and_then half_opt) None
            eq (miss.and_then half_opt) None
            eq (hit.ok_or "missing") (Ok 10)
            eq (miss.ok_or "missing") (Error "missing")
            eq (-> (Some "20") (.and_then Str.parse_int) (.map (fn [x] (x.* 2))) (.ok_or "bad")) (Ok 40)
            eq (-> (Some "xx") (.and_then Str.parse_int) (.map (fn [x] (x.* 2))) (.ok_or "bad")) (Error "bad")

    test "Result.map and Result.and_then"
        anno check_pos [Int] (Result Int Str)
        defn check_pos [n]
            if (n.> 0) (Ok n) (Error "non-positive")

        let good (check_int true)
        let bad (check_int false)
        all
            eq (good.map (fn [x] (+ x 8))) (Ok 50)
            eq (bad.map (fn [x] (+ x 8))) (Error "bad")
            eq (good.and_then check_pos) (Ok 42)
            eq ((Ok (5.neg)).and_then check_pos) (Error "non-positive")
            eq (bad.and_then check_pos) (Error "bad")
            eq (-> ("21".parse_int) (.ok_or "not int") (.and_then check_pos) (.map (fn [n] (n.* 2)))) (Ok 42)
            eq (-> ("-3".parse_int) (.ok_or "not int") (.and_then check_pos) (.map (fn [n] (n.* 2)))) (Error "non-positive")
            eq (-> ("zz".parse_int) (.ok_or "not int") (.and_then check_pos) (.map (fn [n] (n.* 2)))) (Error "not int")
