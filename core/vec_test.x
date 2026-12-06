import core [-> Empty]
import core/testing [describe test all eq ok is_false is_none]

anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match (car xs)
        None
            '()
        (Some head)
            cons (f head) (map f (cdr xs))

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
        test "len reports element count across empty, non-empty, and higher-order calls"
            let orig [10 20 30]
            let empty_vec []
            let len_orig orig.len
            let bare_len
                orig.len
            let bare_bound_len
                len_orig
            all
                eq (orig.len) 3
                eq (empty_vec.len) 0
                eq bare_len 3
                eq bare_bound_len 3
                eq (map Vec.len (list [1] [2 3] [])) (list 1 2 0)
        test "get returns Some element in bounds and None when out of bounds or empty"
            let orig [10 20 30]
            let empty_vec []
            all
                eq (orig.get 0) (Some 10)
                eq (orig.get 1) (Some 20)
                eq (orig.get 2) (Some 30)
                is_none (orig.get 3)
                is_none (orig.get 99)
                is_none (empty_vec.get 0)
        test "push returns a new vector without mutating or aliasing the original"
            let orig [10 20 30]
            let pushed1 (orig.push 40)
            let pushed2 (orig.push 99)
            let push_orig orig.push
            let pushed3 (push_orig 50)
            all
                eq orig [10 20 30]
                eq pushed1 [10 20 30 40]
                eq pushed2 [10 20 30 99]
                eq pushed3 [10 20 30 50]
        test "set returns Some updated copy without mutating original, and None out of bounds"
            let orig [10 20 30]
            let updated
                match (orig.set 1 200)
                    None
                        []
                    (Some v)
                        v
            all
                eq orig [10 20 30]
                eq updated [10 200 30]
                is_none (orig.set 3 99)
                is_none (orig.set 10 99)
                is_none ([].set 0 1)
        test "chains cleanly in -> pipelines and through type aliases"
            let piped_len (-> [1 2] (Vec.push 3) (Vec.push 4) Vec.len)
            let piped_empty (-> [1 2] (Vec.push 3) Vec.empty?)
            let xs (Ints [5 6])
            let xs2 (Ints.push xs 7)
            all
                eq piped_len 4
                is_false piped_empty
                eq (Ints.len xs2) 3
                eq xs2 [5 6 7]
                is_false (Ints.empty? xs2)
        test "supports bidirectional anonymous fn inference in Vec.push and Vec.set"
            anno id_int [Int] Int
            defn id_int [x] x
            let fs (FnVec [])
            let fs2 (fs.push (fn [x] (+ x 1)))
            let fs3
                match (fs2.set 0 (fn [x] (+ x 10)))
                    None
                        fs2
                    (Some v)
                        v
            let f1
                match (fs2.get 0)
                    None
                        id_int
                    (Some f)
                        f
            let f2
                match (fs3.get 0)
                    None
                        id_int
                    (Some f)
                        f
            eq (+ (f1 5) (f2 5)) 21
