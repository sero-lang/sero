import core [-> Err Ok]
import core/cmd [$ $! Command Output ExecError command run exec]
import core/testing [describe test all eq ok is_none]

describe "core/cmd"
    describe "Command builders & Eq"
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
                    :stdin (Some "input")
            let c3
                -> c1
                    :dir None
                    :timeout_ms None
            all
                eq (base :args) ["status"]
                is_none (base :dir)
                eq (base :env) []
                eq (c1 :args) ["status" "--short"]
                eq (c1 :dir) (Some ".")
                eq (c1 :env) [["GIT_PAGER" "cat"]]
                eq (c1 :timeout_ms) (Some 5000)
                eq (c2 :args) ["status" "-s" "-b"]
                eq (c2 :clear_env) true
                eq (c2 :stdin) (Some "input")
                is_none (c3 :dir)
                is_none (c3 :timeout_ms)
                eq (c1 :dir) (Some ".")
                eq (c1 :timeout_ms) (Some 5000)

        test "supports Eq on Command, Output, and ExecError"
            let o1 (Output {:code 0 :stdout "ok" :stderr ""})
            let o2 (Output {:code 0 :stdout "ok" :stderr ""})
            let o3 (Output {:code 1 :stdout "ok" :stderr ""})
            let e1 (ExecError {:kind :invalid :message "bad" :code 1 :stdout "" :stderr ""})
            let e2 (ExecError {:kind :invalid :message "bad" :code 1 :stdout "" :stderr ""})
            all
                eq (command "echo" ["a"]) (command "echo" ["a"])
                eq o1 o2
                ok (o1.ok?)
                eq (o3.ok?) false
                eq e1 e2

    describe "execution & validation"
        test "runs direct argv commands and checks validation / not_found errors"
            let out_str
                match (run "printf" ["%s" "hello"])
                    (Err e)
                        concat "ERR:" (e :message)
                    (Ok out)
                        if (out.ok?) (out :stdout) "NOT_OK"
            let empty_kind
                match (run "" [])
                    (Err e)
                        e :kind
                    (Ok _)
                        :unexpected
            let missing_kind
                match (run "lm_nonexistent_cmd_xyz_12345" [])
                    (Err e)
                        e :kind
                    (Ok _)
                        :unexpected
            all
                eq out_str "hello"
                eq empty_kind :invalid
                eq missing_kind :not_found

    describe "$! and $ macros"
        test "$! captures output with literal words, dot-chains, ~expr, and ~..flags"
            let msg "world"
            let flags ["a" "b"]
            let res ($! printf "%s|%s|%s|%s|%s|%s|%s" hello ~msg ~(+ 1 2) main.go .gitignore ~..flags)
            let out_str
                match res
                    (Err e)
                        concat "ERR:" (e :message)
                    (Ok out)
                        out :stdout
            eq out_str "hello|world|3|main.go|.gitignore|a|b"

        test "$ streams output and returns exit code"
            let res ($ true)
            let code
                match res
                    (Err e)
                        0.- 1
                    (Ok c)
                        c
            let res_exec (exec "false" [])
            let false_code
                match res_exec
                    (Err e)
                        0.- 1
                    (Ok c)
                        c
            all
                eq code 0
                eq false_code 1
