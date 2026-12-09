import core [->]
import core/testing [describe test all eq is_none]

describe "Int messages"
    test "multiplication, abs, and neg"
        let mul Int.*
        let n12 (12.neg)
        let n3 (3.neg)
        let n9 (9.neg)
        let n5 (5.neg)
        let neg_abs
            -> n12
                .abs
                .neg
        all
            eq (6.* 7) 42
            eq (n3.* 4) n12
            eq (mul 5 8) 40
            eq (n9.abs) 9
            eq (9.abs) 9
            eq (0.abs) 0
            eq (5.neg) (0.- 5)
            eq (n5.neg) 5
            eq (0.neg) 0
            eq neg_abs n12

    test "quot truncates toward zero and returns None on divide-by-zero"
        let n7 (7.neg)
        let n2 (2.neg)
        let n3 (3.neg)
        all
            eq (7.quot 2) (Some 3)
            eq (n7.quot 2) (Some n3)
            eq (7.quot n2) (Some n3)
            eq (n7.quot n2) (Some 3)
            eq (6.quot 3) (Some 2)
            is_none (7.quot 0)

    test "rem keeps dividend sign and mod keeps divisor sign"
        let n7 (7.neg)
        let n6 (6.neg)
        let n3 (3.neg)
        let n2 (2.neg)
        let n1 (1.neg)
        all
            eq (7.rem 3) (Some 1)
            eq (n7.rem 3) (Some n1)
            eq (7.rem n3) (Some 1)
            eq (n7.rem n3) (Some n1)
            is_none (7.rem 0)
            eq (7.mod 3) (Some 1)
            eq (n7.mod 3) (Some 2)
            eq (7.mod n3) (Some n2)
            eq (n7.mod n3) (Some n1)
            eq (n6.mod 3) (Some 0)
            eq (6.mod n3) (Some 0)
            is_none (7.mod 0)
