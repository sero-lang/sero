import core [-> Empty]
import core/testing [describe test all eq ok is_false is_none]

describe "core/str & built-in messages"
    describe "Str messages & Empty"
        test "count and empty? handle ASCII and UTF-8 runes"
            all
                eq ("".count) 0
                ok ("".empty?)
                eq ("hello".count) 5
                is_false ("hello".empty?)
                eq ("café".count) 4
                eq ("🚀!".count) 2

        test "prefix, suffix, includes?, blank?, trim, and replace"
            let kw
                -> "--dry-run"
                    .trim_prefix "--"
                    .replace "-" "_"
                    Keyword
            all
                ok ("--port".starts_with? "--")
                is_false ("port".starts_with? "--")
                ok ("app.x".ends_with? ".x")
                ok ("a=b=c".includes? "=")
                is_false ("abc".includes? "z")
                ok ("".blank?)
                ok ("  \t\r\n ".blank?)
                is_false (" a ".blank?)
                eq ("  hi \t\n ".trim) "hi"
                eq ("--port".trim_prefix "--") "port"
                eq ("port".trim_prefix "--") "port"
                eq ("app.x".trim_suffix ".x") "app"
                eq kw :dry_run

        test "split, split_once, split_lines, subs, case, and parse_int"
            let pair ("--env=FOO=bar".split_once "=")
            let missing ("--verbose".split_once "=")
            all
                eq ("a,b,c".split ",") ["a" "b" "c"]
                eq pair (Some ["--env" "FOO=bar"])
                is_none missing
                eq ("".split_lines) [""]
                eq ("hello".split_lines) ["hello"]
                eq ("a\nb".split_lines) ["a" "b"]
                eq ("a\nb\n".split_lines) ["a" "b"]
                eq ("a\r\nb\r\n".split_lines) ["a" "b"]
                eq ("a\n\nb".split_lines) ["a" "" "b"]
                eq ("\n\n".split_lines) []
                eq ("hello".subs 1 4) (Some "ell")
                eq ("café".subs 2 4) (Some "fé")
                is_none ("hi".subs 0 5)
                is_none ("hi".subs 2 1)
                eq ("Deploy".lower_case) "deploy"
                eq ("deploy".upper_case) "DEPLOY"
                eq ("8080".parse_int) (Some 8080)
                eq ("-42".parse_int) (Some (0.- 42))
                is_none ("not-an-int".parse_int)
                is_none (" 42 ".parse_int)

        test "concat, index_of, join, and reverse"
            let chained
                -> "hello"
                    .concat " "
                    .concat "world"
                    .upper_case
            all
                eq ("foo".concat "bar") "foobar"
                eq chained "HELLO WORLD"
                eq ("hello".index_of "ll") (Some 2)
                eq ("café".index_of "é") (Some 3)
                eq ("🚀abc".index_of "b") (Some 2)
                eq ("".index_of "") (Some 0)
                is_none ("hello".index_of "z")
                eq ("".join ["a" "b" "c"]) "abc"
                eq ("".join []) ""
                eq (",".join ["a" "b" "c"]) "a,b,c"
                eq ("-".join []) ""
                eq ("-".join ["only"]) "only"
                eq ("hello".reverse) "olleh"
                eq ("café".reverse) "éfac"
                eq ("".reverse) ""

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
