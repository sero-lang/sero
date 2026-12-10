import core [-> Empty]
import core/testing [describe test all eq ok is_false is_none]

anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match (xs.first)
        None
            '()
        (Some head)
            (map f (xs.rest)).conj (f head)

anno is_empty_any [a] Bool
    where (Empty a)
defn is_empty_any [x]
    x.empty?

struct Box {:items (Vec Int)}

impl Empty Box
    msg empty? [b]
        (b :items).empty?

alias Ints (Vec Int)
alias FnVec (Vec (Fn [Int] Int))

describe "core/vec"
    describe "Empty.empty?"
        test "reports true for empty vec and false for non-empty vec"
            let empty_vec []
            let non_empty [10 20 30]
            all
                ok (empty_vec.empty?)
                ok ([].empty?)
                is_false (non_empty.empty?)
                is_false ([1].empty?)
        test "supports bound messages, bare 0-arg calls, and unbound selectors"
            let empty_vec []
            let orig [10 20 30]
            let empty_orig orig.empty?
            let bare_empty
                empty_vec.empty?
            let bare_bound
                empty_orig
            let via_proto (Empty.empty? empty_vec)
            let via_vec (Vec.empty? orig)
            all
                ok bare_empty
                is_false bare_bound
                ok via_proto
                is_false via_vec
        test "works in higher-order map and generic where (Empty a) functions"
            let b_empty (Box {:items []})
            let b_full (Box {:items [1 2]})
            all
                eq (map Empty.empty? (list [] [1] [2 3])) (list true false false)
                eq (map Vec.empty? (list [] [1])) (list true false)
                ok (is_empty_any [])
                is_false (is_empty_any [1])
                ok (is_empty_any b_empty)
                is_false (is_empty_any b_full)

    describe "Vec messages and immutability"
        test "count reports element count across empty, non-empty, and higher-order calls"
            let orig [10 20 30]
            let empty_vec []
            let count_orig orig.count
            let bare_count
                orig.count
            let bare_bound_count
                count_orig
            all
                eq (orig.count) 3
                eq (empty_vec.count) 0
                eq bare_count 3
                eq bare_bound_count 3
                eq (map Vec.count (list [1] [2 3] [])) (list 1 2 0)
        test "nth returns Some element in bounds and None when out of bounds or empty"
            let orig [10 20 30]
            let empty_vec []
            all
                eq (orig.nth 0) (Some 10)
                eq (orig.nth 1) (Some 20)
                eq (orig.nth 2) (Some 30)
                is_none (orig.nth 3)
                is_none (orig.nth 99)
                is_none (orig.nth (1.neg))
                is_none (empty_vec.nth 0)
        test "conj appends to a new vector without mutating or aliasing the original"
            let orig [10 20 30]
            let pushed1 (orig.conj 40)
            let pushed2 (orig.conj 99)
            let conj_orig orig.conj
            let pushed3 (conj_orig 50)
            all
                eq orig [10 20 30]
                eq pushed1 [10 20 30 40]
                eq pushed2 [10 20 30 99]
                eq pushed3 [10 20 30 50]
        test "assoc returns Some updated copy without mutating original, and None out of bounds"
            let orig [10 20 30]
            let updated
                match (orig.assoc 1 200)
                    None
                        []
                    (Some v)
                        v
            all
                eq orig [10 20 30]
                eq updated [10 200 30]
                is_none (orig.assoc 3 99)
                is_none (orig.assoc 10 99)
                is_none (orig.assoc (1.neg) 99)
                is_none ([].assoc 0 1)
        test "first, rest, last, peek, and pop follow Clojure vector semantics"
            let v [10 20 30]
            let single [42]
            let empty_vec []
            all
                eq (v.first) (Some 10)
                eq (single.first) (Some 42)
                is_none (empty_vec.first)
                eq (v.rest) [20 30]
                eq (single.rest) []
                eq (empty_vec.rest) []
                eq (v.last) (Some 30)
                eq (single.last) (Some 42)
                is_none (empty_vec.last)
                eq (v.peek) (Some 30)
                is_none (empty_vec.peek)
                eq (v.pop) (Some [10 20])
                eq (single.pop) (Some [])
                is_none (empty_vec.pop)
                eq v [10 20 30]
        test "concat, reverse, take, drop, subvec, and to_list"
            let v [1 2 3 4]
            all
                eq ([1 2].concat [3 4]) [1 2 3 4]
                eq ([].concat [1 2]) [1 2]
                eq ([1 2].concat []) [1 2]
                eq (v.reverse) [4 3 2 1]
                eq ([].reverse) []
                eq (v.take 2) [1 2]
                eq (v.take 0) []
                eq (v.take (2.neg)) []
                eq (v.take 10) [1 2 3 4]
                eq (v.drop 2) [3 4]
                eq (v.drop 0) [1 2 3 4]
                eq (v.drop (2.neg)) [1 2 3 4]
                eq (v.drop 10) []
                eq (v.subvec 1 3) (Some [2 3])
                eq (v.subvec 0 0) (Some [])
                eq (v.subvec 0 4) (Some [1 2 3 4])
                is_none (v.subvec (1.neg) 2)
                is_none (v.subvec 3 2)
                is_none (v.subvec 0 5)
                eq (v.to_list) (list 1 2 3 4)
                eq ([].to_list) '()
                eq v [1 2 3 4]
        test "chains cleanly in -> pipelines and through type aliases"
            let piped_count (-> [1 2] (Vec.conj 3) (Vec.conj 4) Vec.count)
            let piped_empty (-> [1 2] (Vec.conj 3) Vec.empty?)
            let xs (Ints [5 6])
            let xs2 (Ints.conj xs 7)
            all
                eq piped_count 4
                is_false piped_empty
                eq (Ints.count xs2) 3
                eq xs2 [5 6 7]
                is_false (Ints.empty? xs2)
        test "supports bidirectional anonymous fn inference in Vec.conj and Vec.assoc"
            anno id_int [Int] Int
            defn id_int [x] x
            let fs (FnVec [])
            let fs2 (fs.conj (fn [x] (+ x 1)))
            let fs3
                match (fs2.assoc 0 (fn [x] (+ x 10)))
                    None
                        fs2
                    (Some v)
                        v
            let f1
                match (fs2.nth 0)
                    None
                        id_int
                    (Some f)
                        f
            let f2
                match (fs3.nth 0)
                    None
                        id_int
                    (Some f)
                        f
            eq (+ (f1 5) (f2 5)) 21
        test "map, filter, reduce, and each"
            import core/conc [Chan]
            anno inc [Int] Int
            defn inc [x] (+ x 1)
            anno even? [Int] Bool
            defn even? [x]
                match (x.rem 2)
                    (Some r)
                        = r 0
                    None
                        false
            let xs [1 2 3 4]
            let piped
                -> [1 2 3 4 5]
                    .filter (fn [x] (x.> 1))
                    .map (fn [x] (x.* 10))
                    .reduce 0 +
            let ch ((Chan Int) 4)
            let each_res
                [10 20 30].each
                    fn [x]
                        let _ (ch.send x)
                        Nil
            let _ (ch.close)
            let seen [(ch.recv) (ch.recv) (ch.recv) (ch.recv)]
            all
                eq (xs.map (fn [x] (x.* 2))) [2 4 6 8]
                eq (xs.map (fn [x] (str x))) ["1" "2" "3" "4"]
                eq (xs.map 10.+) [11 12 13 14]
                eq (Vec.map [] inc) []
                eq (xs.filter even?) [2 4]
                eq (Vec.filter [] even?) []
                eq (xs.reduce 0 +) 10
                eq ([].reduce 42 +) 42
                eq (xs.reduce [] (fn [acc x] (acc.conj (+ x 10)))) [11 12 13 14]
                eq (xs.reduce None (fn [_ x] (Some x))) (Some 4)
                eq piped 140
                eq each_res Nil
                eq seen [(Some 10) (Some 20) (Some 30) None]
                eq xs [1 2 3 4]
