import core/parser [parse]
import core/testing [describe test eq ok]

describe "core/parser"
    test "parse returns a top-level (do ...) AST list"
        match (parse "let x 1\n+ x 2\n")
            (Error msg)
                ok false
            (Ok prog)
                eq (prog.first) (Some 'do)
                match (eval prog)
                    (Int n)
                        eq n 3
                    _
                        ok false

    test "parse preserves exact source line numbers"
        match (parse "\n\nlet x 42\n")
            (Error msg)
                ok false
            (Ok prog)
                match ((prog.rest).first)
                    None
                        ok false
                    (Some form)
                        let loc (source_loc form)
                        eq (loc :line) 3

    test "parse returns Error on invalid syntax"
        match (parse "(+ 1 2")
            (Error msg)
                ok (msg.includes? "Parser error")
            (Ok _)
                ok false
