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
            eq (bad.map_err (fn [e] (concat "err:" e))) (Error "err:bad")
            eq (-> bad (.map_err Tag)) (Error (Tag "bad"))
            eq (Result.map_err bad Tag) (Error (Tag "bad"))
            eq ok_flags (list true false)
            eq err_flags (list false true)
