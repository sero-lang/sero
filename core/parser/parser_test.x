import core [Err Ok]
import core/parser [parse]
import core/testing [describe test eq ok]

describe "core/parser"
    test "parse returns a top-level (do ...) AST list"
        match (parse "let x 1\n+ x 2\n")
            (Err msg)
                ok false
            (Ok prog)
                eq (car prog) (Some 'do)
                eq (str (eval prog)) "3"

    test "parse preserves exact source line numbers"
        match (parse "\n\nlet x 42\n")
            (Err msg)
                ok false
            (Ok prog)
                match (car (cdr prog))
                    None
                        ok false
                    (Some form)
                        let loc (source_loc form)
                        eq (loc :line) 3

    test "parse returns Err on invalid syntax"
        match (parse "(+ 1 2")
            (Err msg)
                ok (msg.contains? "Parser error")
            (Ok _)
                ok false
