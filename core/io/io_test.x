import core/io [print println eprint eprintln]
import core/testing [describe test all eq]

describe "core/io"
    test "print/println/eprint/eprintln return Nil and work as first-class (Fn [Str] Nil) callbacks"
        anno empty_lines [] (Vec Str)
        defn empty_lines []
            []
        all
            eq (print "") Nil
            eq (eprint "") Nil
            eq ((empty_lines).each println) Nil
            eq ((empty_lines).each eprintln) Nil
