import core/parser [parse]
import core/testing [describe test all eq ok]

describe "core/parser"
    test "parse returns a top-level (do ...) AST list"
        match (parse "let x 1\n+ x 2\n")
            (Error msg)
                ok false
            (Ok prog)
                all
                    eq (prog.first) (Some 'do)
                    eq (prog.count) 3
                    match prog
                        (list 'do (list 'let 'x 1) (list '+ 'x 2))
                            ok true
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
