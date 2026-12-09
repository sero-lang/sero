import core [Empty]
import core/testing [describe test all eq ok is_false]

anno check_empty [a] Bool
    where (Empty a)
defn check_empty [x]
    x.empty?

describe "core/struct"
    test "Struct.count reports field count and keeps :count field separate"
        let empty_s {}
        let one {:a 1}
        let two {:count 42 :name "alice"}
        all
            eq (empty_s.count) 0
            eq (one.count) 1
            eq (two.count) 2
            eq (two :count) 42
            eq (Struct.count two) 2

    test "Empty.empty? works on unnamed Struct directly and generically"
        let empty_s {}
        let full_s {:a 1}
        all
            ok (empty_s.empty?)
            is_false (full_s.empty?)
            ok (check_empty {})
            is_false (check_empty {:k "v"})
            ok (Empty.empty? empty_s)
            is_false (Struct.empty? full_s)
