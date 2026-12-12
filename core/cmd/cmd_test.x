import core [-> try]
import core/cmd [$ $! Stdin Default Inherit Null FromBytes FromPipe Command Output ExecError Exit NotFound PermissionDenied Timeout Invalid OsError command run exec]
import core/testing [describe test all eq neq ok is_none]

describe "core/cmd"
    describe "Command builders, .pipe, & Eq"
        test "builds immutable Command values via ->, keyword fields, and leading .msg"
            let base (command "git" ["status"])
            let dir "."
            let c1
                -> base
                    :dir (Some dir)
                    .push_arg "--short"
                    .push_env "GIT_PAGER" "cat"
                    :timeout_ms (Some 5000)
            let c2
                -> base
                    .push_args ["-s" "-b"]
                    :clear_env true
                    .stdin_str "input"
                    :allow_nonzero true
            let c3
                -> c1
                    :dir None
                    :timeout_ms None
            let p_left (((command "a" []).pipe (command "b" [])).pipe (command "c" []))
            let p_right ((command "a" []).pipe ((command "b" []).pipe (command "c" [])))
            all
                eq (base :args) ["status"]
                is_none (base :dir)
                eq (base :env) []
                eq (base :stdin) Default
                eq (base :allow_nonzero) false
                eq (c1 :args) ["status" "--short"]
                eq (c1 :dir) (Some ".")
                eq (c1 :env) [["GIT_PAGER" "cat"]]
                eq (c1 :timeout_ms) (Some 5000)
                eq (c2 :args) ["status" "-s" "-b"]
                eq (c2 :clear_env) true
                eq (c2 :stdin) (FromBytes ("input".to_bytes))
                eq (c2 :allow_nonzero) true
                is_none (c3 :dir)
                is_none (c3 :timeout_ms)
                eq (c1 :dir) (Some ".")
                eq (c1 :timeout_ms) (Some 5000)
                eq p_left p_right

        test "supports Eq and message formatting on Command, Output, and ExecError"
            let o1 (Output {:code 0 :stdout ("ok".to_bytes) :stderr ("".to_bytes)})
            let o2 (Output {:code 0 :stdout ("ok".to_bytes) :stderr ("".to_bytes)})
            let o3 (Output {:code 1 :stdout ("".to_bytes) :stderr ("boom\n".to_bytes)})
            let e1 (Invalid "bad")
            let e2 (Invalid "bad")
            let e3 (Exit "grep" o3)
            all
                eq (command "echo" ["a"]) (command "echo" ["a"])
                eq o1 o2
                ok (o1.ok?)
                eq (o3.ok?) false
                eq e1 e2
                neq e1 e3
                eq (e1.message) "invalid command: bad"
                eq (e3.message) "command 'grep' exited with status 1: boom"

    describe "execution, fail-fast exit codes, & validation"
        test "runs direct argv commands and classifies Invalid, NotFound, and Exit errors"
            let out_str
                -> (run "printf" ["%s" "hello"])
                    .map (fn [out] ((out :stdout).to_utf8_lossy))
                    .map_err ExecError.message
            let empty_kind
                match (run "" [])
                    (Error (Invalid _))
                        :invalid
                    _
                        :unexpected
            let missing_kind
                match (run "lm_nonexistent_cmd_xyz_12345" [])
                    (Error (NotFound _))
                        :not_found
                    _
                        :unexpected
            let fail_exit
                match (run "false" [])
                    (Error (Exit prog {:code code}))
                        [prog code]
                    _
                        ["unexpected" 0]
            let allowed_exit
                -> (command "false" [])
                    :allow_nonzero true
                    .run
                    .map (fn [out] (out :code))
            all
                eq out_str (Ok "hello")
                eq empty_kind :invalid
                eq missing_kind :not_found
                eq fail_exit ["false" 1]
                eq allowed_exit (Ok 1)

    describe "$! and $ macros with inline OS pipes"
        test "$! captures output with literal words, dot-chains, quoted '|', ~expr, and ~..flags"
            let msg "world"
            let flags ["a" "b"]
            let res ($! printf "%s|%s|%s|%s|%s|%s|%s" hello ~msg ~(+ 1 2) main.go .gitignore ~..flags)
            let out_str
                -> res
                    .map (fn [out] ((out :stdout).to_utf8_lossy))
                    .map_err ExecError.message
            eq out_str (Ok "hello|world|3|main.go|.gitignore|a|b")

        test "$! supports inline bare | OS pipes and composes with try"
            let piped
                try [out (($! printf "alpha\nbeta\ngamma\n" | grep "b" | tr "a-z" "A-Z").map_err ExecError.message)
                    ,txt (((out :stdout).to_utf8).map_err Utf8Error.message)]
                    Ok (txt.trim)
            let prog_piped
                -> (command "printf" ["one\ntwo\nthree\n"])
                    .pipe (command "wc" ["-l"])
                    .run
                    .map (fn [out] (((out :stdout).to_utf8_lossy).trim))
                    .map_err ExecError.message
            all
                eq piped (Ok "BETA")
                eq prog_piped (Ok "3")

        test "$ streams output and fails fast on non-zero exit"
            let ok_res ($ true)
            let err_code
                match (exec "false" [])
                    (Error (Exit _ {:code code}))
                        code
                    _
                        0
            all
                eq ok_res (Ok Nil)
                eq err_code 1
