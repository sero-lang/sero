import core [-> Empty]
import core/testing [describe test all eq ok is_false is_none]

describe "core/str & built-in messages"
    describe "Str messages & Empty"
        test "len and empty? handle ASCII and UTF-8 runes"
            all
                eq ("".len) 0
                ok ("".empty?)
                eq ("hello".len) 5
                is_false ("hello".empty?)
                eq ("café".len) 4
                eq ("🚀!".len) 2

        test "prefix, suffix, contains, trim, and replace"
            let kw
                -> "--dry-run"
                    .trim_prefix "--"
                    .replace "-" "_"
                    Keyword
            all
                ok ("--port".starts_with? "--")
                is_false ("port".starts_with? "--")
                ok ("app.x".ends_with? ".x")
                ok ("a=b=c".contains? "=")
                eq ("  hi \t\n ".trim) "hi"
                eq ("--port".trim_prefix "--") "port"
                eq ("port".trim_prefix "--") "port"
                eq ("app.x".trim_suffix ".x") "app"
                eq kw :dry_run

        test "split, split_once, slice, case, and parse_int"
            let pair ("--env=FOO=bar".split_once "=")
            let missing ("--verbose".split_once "=")
            all
                eq ("a,b,c".split ",") ["a" "b" "c"]
                eq pair (Some ["--env" "FOO=bar"])
                is_none missing
                eq ("hello".slice 1 4) (Some "ell")
                eq ("café".slice 2 4) (Some "fé")
                is_none ("hi".slice 0 5)
                is_none ("hi".slice 2 1)
                eq ("Deploy".lower) "deploy"
                eq ("deploy".upper) "DEPLOY"
                eq ("8080".parse_int) (Some 8080)
                eq ("-42".parse_int) (Some (0.- 42))
                is_none ("not-an-int".parse_int)
                is_none (" 42 ".parse_int)

    describe "Int & Bool messages"
        test "Int arithmetic and comparisons"
            let n
                -> 10
                    .- 3
                    .+ 5
            all
                eq n 12
                eq ((0.- 7).+ 7) 0
                ok (1.< 2)
                is_false (2.< 2)
                ok (2.<= 2)
                ok (3.> 2)
                ok (2.>= 2)
                is_false (1.>= 2)

        test "Bool.not negates booleans and threads cleanly"
            let res
                -> ("hello".empty?)
                    .not
            all
                is_false (true.not)
                ok (false.not)
                ok res
