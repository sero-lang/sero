import core [-> Empty]
import core/testing [describe test all eq ok is_false is_none]

anno is_empty_any [a] Bool
    where (Empty a)
defn is_empty_any [x]
    x.empty?

describe "core/list"
    describe "Empty.empty?"
        test "works on empty and non-empty lists directly, generically, and via List.empty?"
            let empty_l '()
            let xs (list 10 20)
            all
                ok (empty_l.empty?)
                ok ((list).empty?)
                is_false (xs.empty?)
                ok (is_empty_any '())
                is_false (is_empty_any xs)
                ok (Empty.empty? empty_l)
                is_false (List.empty? xs)

    describe "List core messages"
        test "count, nth, first, rest, and last"
            let xs (list 10 20 30)
            let single (list 42)
            let empty_l '()
            all
                eq (xs.count) 3
                eq (empty_l.count) 0
                eq (xs.nth 0) (Some 10)
                eq (xs.nth 2) (Some 30)
                is_none (xs.nth 3)
                is_none (xs.nth (1.neg))
                is_none (empty_l.nth 0)
                eq (xs.first) (Some 10)
                is_none (empty_l.first)
                eq (xs.rest) (list 20 30)
                eq (single.rest) '()
                eq (empty_l.rest) '()
                eq (xs.last) (Some 30)
                eq (single.last) (Some 42)
                is_none (empty_l.last)

        test "conj prepends, peek reads front, and pop removes front (Clojure PersistentList semantics)"
            let xs (list 20 30)
            let single (list 42)
            let empty_l '()
            let prepended (xs.conj 10)
            all
                eq prepended (list 10 20 30)
                eq xs (list 20 30)
                eq (empty_l.conj 1) (list 1)
                eq (prepended.peek) (Some 10)
                is_none (empty_l.peek)
                eq (prepended.pop) (Some (list 20 30))
                eq (single.pop) (Some '())
                is_none (empty_l.pop)

        test "concat, reverse, take, drop, to_vec, and -> pipelines"
            let xs (list 1 2 3 4)
            let piped
                -> (list 2 3)
                    .conj 1
                    .concat (list 4 5)
                    .reverse
                    .take 3
            all
                eq ((list 1 2).concat (list 3 4)) (list 1 2 3 4)
                eq ((list).concat (list 1 2)) (list 1 2)
                eq ((list 1 2).concat '()) (list 1 2)
                eq (xs.reverse) (list 4 3 2 1)
                eq ((list).reverse) '()
                eq (xs.take 2) (list 1 2)
                eq (xs.take 0) '()
                eq (xs.take (2.neg)) '()
                eq (xs.take 10) (list 1 2 3 4)
                eq (xs.drop 2) (list 3 4)
                eq (xs.drop 0) (list 1 2 3 4)
                eq (xs.drop (2.neg)) (list 1 2 3 4)
                eq (xs.drop 10) '()
                eq (xs.to_vec) [1 2 3 4]
                eq ((list).to_vec) []
                eq piped (list 5 4 3)
                eq xs (list 1 2 3 4)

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
            let xs (list 1 2 3 4)
            let piped
                -> (list 1 2 3 4 5)
                    .filter (fn [x] (x.> 1))
                    .map (fn [x] (x.* 10))
                    .reduce 0 +
            let ch ((Chan Int) 4)
            let each_res
                (list 10 20 30).each
                    fn [x]
                        let _ (ch.send x)
                        Nil
            let _ (ch.close)
            let seen [(ch.recv) (ch.recv) (ch.recv) (ch.recv)]
            let struct_keys (({:a 1 :b 2}.entries).map (fn [[k _]] (k.name)))
            all
                eq (xs.map (fn [x] (x.* 2))) (list 2 4 6 8)
                eq (xs.map (fn [x] (str x))) (list "1" "2" "3" "4")
                eq (xs.map 10.+) (list 11 12 13 14)
                eq (List.map '() inc) '()
                eq (xs.filter even?) (list 2 4)
                eq (List.filter '() even?) '()
                eq (xs.reduce 0 +) 10
                eq ((list).reduce 42 +) 42
                eq (xs.reduce '() (fn [acc x] (acc.conj (+ x 10)))) (list 14 13 12 11)
                eq (xs.reduce None (fn [_ x] (Some x))) (Some 4)
                eq piped 140
                eq each_res Nil
                eq seen [(Some 10) (Some 20) (Some 30) None]
                eq struct_keys (list "a" "b")
                eq xs (list 1 2 3 4)
