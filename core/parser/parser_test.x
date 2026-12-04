import core [Err]
import core/parser [parse]
import core/testing [describe test eq ok]

describe "core/parser"
    test "parse returns a top-level (do ...) AST list"
        match (parse "let x 1\n+ x 2\n")
            (Err msg)
                ok false
            prog
                eq (car prog) 'do
                eq (str (eval prog)) "3"

    test "parse preserves exact source line numbers"
        match (parse "\n\nlet x 42\n")
            (Err msg)
                ok false
            prog
                let form (car (cdr prog))
                let loc (source_loc form)
                eq (loc :line) 3

    test "parse returns Err on invalid syntax"
        match (parse "(+ 1 2")
            (Err msg)
                ok (msg.contains? "Parser error")
            _
                ok false
