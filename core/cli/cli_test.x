import core [Empty]
import core/cli [parse_args args flags kwargs Flags Kwargs ParsedArgs]
import core/testing [describe test all eq neq ok is_false is_nil]

describe "core/cli"
    describe "empty and default inputs"
        test "empty argv produces empty args, flags, and kwargs"
            let p (parse_args [])
            all
                eq (p :args) []
                ok ((p :flags).empty?)
                eq ((p :flags).all) []
                is_false ((p :flags).has? "v")
                eq ((p :flags).count "v") 0
                ok ((p :kwargs).empty?)
                is_nil ((p :kwargs).get "port")
                eq ((p :kwargs).get_all "port") []
                eq ((p :kwargs).keys) []
                eq ((p :kwargs).entries) []

        test "top-level args, flags, and kwargs default to empty in tests"
            all
                eq (args) []
                ok ((flags).empty?)
                ok ((kwargs).empty?)

    describe "positional arguments"
        test "plain words and bare key=val stay in args"
            let p (parse_args ["deploy" "prod" "env=staging" "https://example.com?a=1"])
            all
                eq (p :args) ["deploy" "prod" "env=staging" "https://example.com?a=1"]
                ok ((p :flags).empty?)
                ok ((p :kwargs).empty?)

        test "single dash and negative numbers stay in args when standalone"
            let p (parse_args ["-" "-5" "-3.14" "-0" "item"])
            all
                eq (p :args) ["-" "-5" "-3.14" "-0" "item"]
                ok ((p :flags).empty?)
                ok ((p :kwargs).empty?)

        test "empty-key flag tokens like --=foo and -=bar stay in args"
            let p (parse_args ["--=foo" "-=bar"])
            all
                eq (p :args) ["--=foo" "-=bar"]
                ok ((p :flags).empty?)
                ok ((p :kwargs).empty?)

    describe "long and short kwargs"
        test "parses --key val, --key=val, -k val, and -k=val"
            let p (parse_args ["--port" "8080" "--env=prod" "-h" "localhost" "-t=30"])
            let kw (p :kwargs)
            all
                eq (p :args) []
                ok ((p :flags).empty?)
                is_false (kw.empty?)
                eq (kw.get "port") "8080"
                eq (kw.get "env") "prod"
                eq (kw.get "h") "localhost"
                eq (kw.get "t") "30"
                is_nil (kw.get "missing")
                eq (kw.keys) ["port" "env" "h" "t"]

        test "preserves hyphenated names verbatim and keeps extra = in value"
            let p (parse_args ["--max-retries" "3" "--set=FOO=bar=baz"])
            let kw (p :kwargs)
            all
                eq (kw.get "max-retries") "3"
                is_nil (kw.get "max_retries")
                eq (kw.get "set") "FOO=bar=baz"

        test "explicit empty value --prefix=, -p=, and --port \"\" store empty string, not nil or flag"
            let p (parse_args ["--prefix=" "-p=" "--port" "" ""])
            let kw (p :kwargs)
            all
                eq (p :args) [""]
                ok ((p :flags).empty?)
                eq (kw.get "prefix") ""
                eq (kw.get "p") ""
                eq (kw.get "port") ""

        test "single-dash multi-char with = parses as kwarg"
            let p (parse_args ["-port=9000"])
            all
                ok ((p :flags).empty?)
                eq ((p :kwargs).get "port") "9000"

        test "negative numbers and single dash work as kwarg values"
            let p (parse_args ["--offset" "-5" "--rate" "-3.14" "--file" "-" "-n" "-1"])
            let kw (p :kwargs)
            all
                eq (p :args) []
                ok ((p :flags).empty?)
                eq (kw.get "offset") "-5"
                eq (kw.get "rate") "-3.14"
                eq (kw.get "file") "-"
                eq (kw.get "n") "-1"

        test "repeated kwargs use last-wins for get, preserve order in get_all/entries, and deduplicate keys"
            let p (parse_args ["--tag" "a" "--env" "dev" "--tag=b" "--env=prod" "--tag" "c"])
            let kw (p :kwargs)
            all
                eq (kw.get "tag") "c"
                eq (kw.get "env") "prod"
                eq (kw.get_all "tag") ["a" "b" "c"]
                eq (kw.get_all "env") ["dev" "prod"]
                eq (kw.get_all "missing") []
                eq (kw.keys) ["tag" "env"]
                eq (kw.entries) [["tag" "a"] ["env" "dev"] ["tag" "b"] ["env" "prod"] ["tag" "c"]]

    describe "bare flags and short clusters"
        test "bare long and short flags at end or before another flag"
            let p (parse_args ["--dry-run" "-v" "--port" "8080" "--verbose"])
            let fl (p :flags)
            let kw (p :kwargs)
            all
                eq (p :args) []
                is_false (fl.empty?)
                ok (fl.has? "dry-run")
                is_false (fl.has? "dry_run")
                ok (fl.has? "v")
                ok (fl.has? "verbose")
                is_false (fl.has? "port")
                eq (fl.all) ["dry-run" "v" "verbose"]
                eq (kw.get "port") "8080"
                is_nil (kw.get "verbose")

        test "short flag clusters expand into individual bare flags and do not consume following positional"
            let p (parse_args ["-la" "./src" "-vvv" "target"])
            let fl (p :flags)
            all
                eq (p :args) ["./src" "target"]
                ok ((p :kwargs).empty?)
                ok (fl.has? "l")
                ok (fl.has? "a")
                ok (fl.has? "v")
                eq (fl.count "l") 1
                eq (fl.count "v") 3
                eq (fl.count "missing") 0
                eq (fl.all) ["l" "a" "v" "v" "v"]

    describe "double-dash terminator"
        test "-- stops flag parsing and passes remaining tokens verbatim into args"
            let p (parse_args ["build" "--verbose" "--" "--not-a-flag" "-x" "--k=v" "--"])
            all
                eq (p :args) ["build" "--not-a-flag" "-x" "--k=v" "--"]
                ok ((p :flags).has? "verbose")
                eq ((p :flags).all) ["verbose"]
                ok ((p :kwargs).empty?)

        test "flag immediately before -- becomes a bare flag, not a kwarg"
            let p (parse_args ["--flag" "--" "positional"])
            all
                eq (p :args) ["positional"]
                ok ((p :flags).has? "flag")
                ok ((p :kwargs).empty?)

    describe "Eq protocol"
        test "ParsedArgs, Flags, and Kwargs support structural equality"
            let p1 (parse_args ["deploy" "--env=prod" "-vv"])
            let p2 (parse_args ["deploy" "--env" "prod" "-v" "-v"])
            let p3 (parse_args ["deploy" "--env=dev" "-vv"])
            all
                eq p1 p2
                neq p1 p3
                eq (p1 :flags) (Flags ["v" "v"])
                eq (p1 :kwargs) (Kwargs [["env" "prod"]])
