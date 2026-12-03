import core [Err Maybe]
import core/cmd [command $]
import core/task [deftask app dispatch format_help format_list format_task_help format_cmd ok_exec exec]
import core/testing [describe test all eq ok is_nil]

; --- Sample tasks defined with deftask ---

deftask greet
    :doc "Greet someone"
    :arg who Str "Name to greet"
    :kwarg times Int {:long "times" :short "n" :default 1 :desc "Repeat count"}
    :flag loud {:long "loud" :short "l" :desc "Shout greeting"}
    if (= who "bad")
        Err "refusing to greet bad"
        nil

deftask deploy
    :doc "Deploy a service"
    :arg env Str "Target environment"
    :arg extra (Vec Str) "Extra targets"
    :kwarg port Int {:long "port" :short "p" :default 8080 :desc "Port to bind"}
    :kwarg token Str {:long "token" :desc "API token"}
    :kwarg tag (Maybe Str) {:long "tag" :desc "Optional release tag"}
    :kwarg labels (Vec Str) {:long "label" :short "L" :desc "Labels"}
    :flag dry_run {:long "dry-run" :short "d" :desc "Dry run mode"}
    :flag verbose {:long "verbose" :short "v" :desc "Verbose logs"}
    if (env.empty?)
        Err "empty env"
        nil

deftask math_task
    :doc "Test Int args and defaults"
    :arg base Int {:default 10 :desc "Base integer"}
    :arg opt (Maybe Int) "Optional offset"
    :kwarg nums (Vec Int) {:long "num" :desc "Numbers to add"}
    nil

deftask fail_step
    :doc "Always fails"
    Err "step exploded"

deftask compose_ok
    :doc "Calls greet as a normal function"
    match (greet "world" 2 true)
        (Err e)
            Err e
        Nil
            nil

deftask compose_fail
    :doc "Propagates error from subtask"
    match (fail_step)
        (Err e)
            Err (concat "wrapped: " e)
        Nil
            nil

deftask verify_values
    :doc "Returns Err unless decoded values match expected values"
    :arg env Str "Env"
    :arg rest (Vec Str) "Rest"
    :kwarg port Int {:long "port" :short "p" :default 8080 :desc "Port"}
    :kwarg tag (Maybe Str) {:long "tag" :desc "Tag"}
    :kwarg nums (Vec Int) {:long "num" :short "N" :desc "Nums"}
    :flag dry_run {:long "dry-run" :short "d" :desc "Dry run"}
    let ok_env (= env "prod")
    let ok_rest (= rest ["api" "web"])
    let ok_port (= port 9000)
    let ok_tag (= tag "v2")
    let ok_nums (= nums [(0.- 1) 42])
    if ok_env
        if ok_rest
            if ok_port
                if ok_tag
                    if ok_nums
                        if dry_run
                            nil
                            Err "dry_run mismatch"
                        Err (concat "nums mismatch: " (str nums))
                    Err (concat "tag mismatch: " (str tag))
                Err (concat "port mismatch: " (str port))
            Err (concat "rest mismatch: " (str rest))
        Err (concat "env mismatch: " env)

let sample_app
    app {:name "mytool" :desc "Sample project tasks" :default "compose_ok"}
        , [greet deploy math_task fail_step compose_ok compose_fail verify_values]

let no_default_app
    app {:name "mytool" :desc "No default app"}
        , [greet]

describe "core/task"
    describe "deftask functions & composition"
        test "deftask creates normal typed callable functions"
            all
                is_nil (greet "alice" 3 false)
                eq (greet "bad" 1 false) (Err "refusing to greet bad")
                is_nil (deploy "prod" ["api" "web"] 9000 "secret" "v1" ["a" "b"] true false)
                is_nil (math_task 5 nil [1 2 3])
                is_nil (compose_ok)
                eq (compose_fail) (Err "wrapped: step exploded")

    describe "auto-documentation (--help, --list, help <task>, <task> --help)"
        test "--help and -h and bare help print app overview and task list"
            let r1 (dispatch sample_app ["--help"])
            let r2 (dispatch sample_app ["-h"])
            let r3 (dispatch sample_app ["help"])
            let expected (format_help sample_app)
            all
                eq (r1 :code) 0
                eq (r1 :stdout) expected
                eq (r1 :stderr) ""
                eq r2 r1
                eq r3 r1
                ok ((r1 :stdout).contains? "Sample project tasks")
                ok ((r1 :stdout).contains? "mytool <task> [args...] [options...]")
                ok ((r1 :stdout).contains? "Greet someone")
                ok ((r1 :stdout).contains? "Calls greet as a normal function (default)")

        test "--list and -l print aligned task list"
            let r1 (dispatch sample_app ["--list"])
            let r2 (dispatch sample_app ["-l"])
            all
                eq (r1 :code) 0
                eq (r1 :stdout) (format_list sample_app)
                eq r2 r1
                ok ((r1 :stdout).contains? "greet")
                ok ((r1 :stdout).contains? "deploy")

        test "help <task> and <task> --help document arg, kwarg, and flag types and defaults"
            let r1 (dispatch sample_app ["help" "deploy"])
            let r2 (dispatch sample_app ["deploy" "--help"])
            let r3 (dispatch sample_app ["deploy" "-h"])
            let out (r1 :stdout)
            all
                eq (r1 :code) 0
                eq (r1 :stderr) ""
                eq r2 r1
                eq r3 r1
                ok (out.contains? "deploy — Deploy a service")
                ok (out.contains? "mytool deploy <env: Str> [extra...: (Vec Str)] [options...]")
                ok (out.contains? "env")
                ok (out.contains? "Target environment (required)")
                ok (out.contains? "(Vec Str)")
                ok (out.contains? "-p, --port")
                ok (out.contains? "Int")
                ok (out.contains? "Port to bind (default: 8080)")
                ok (out.contains? "--token")
                ok (out.contains? "API token (required)")
                ok (out.contains? "(Maybe Str)")
                ok (out.contains? "-d, --dry-run")
                ok (out.contains? "Bool")
                ok (out.contains? "Dry run mode (default: false)")

        test "no-arg invocation runs :default when set, or prints help when unset"
            let r_def (dispatch sample_app [])
            let r_no_def (dispatch no_default_app [])
            all
                eq (r_def :code) 0
                eq (r_def :stdout) ""
                eq (r_def :stderr) ""
                eq (r_no_def :code) 0
                eq (r_no_def :stdout) (format_help no_default_app)

    describe "schema-aware CLI parsing"
        test "boolean flag before positional arg does not consume positional"
            let r1 (dispatch sample_app ["greet" "--loud" "alice"])
            let r2 (dispatch sample_app ["greet" "-l" "alice" "-n" "3"])
            let r3 (dispatch sample_app ["greet" "alice" "--times=4"])
            all
                eq (r1 :code) 0
                eq (r2 :code) 0
                eq (r3 :code) 0

        test "supports short flag clusters, repeatable kwargs, optional Maybes, variadics, and --"
            let r1 (dispatch sample_app ["deploy" "-dv" "--token" "tok" "--label" "a" "-L=b" "prod" "api" "web"])
            let r2 (dispatch sample_app ["deploy" "--token=tok" "--" "--not-a-flag"])
            let r3 (dispatch sample_app ["math_task" "-5" "42" "--num" "-1" "--num=9"])
            let r4 (dispatch sample_app ["math_task"])
            let r5 (dispatch sample_app ["verify_values" "-d" "--port" "1111" "-p" "9000" "--tag=v2" "--num" "-1" "-N=42" "prod" "api" "web"])
            all
                eq (r1 :code) 0
                eq (r2 :code) 0
                eq (r3 :code) 0
                eq (r4 :code) 0
                eq (r5 :code) 0
                eq (r5 :stderr) ""

    describe "strict validation & runtime error propagation"
        test "rejects unknown tasks, unknown options, bad types, missing args, and extra positionals with exit 2"
            let u_task (dispatch sample_app ["nope"])
            let u_global (dispatch sample_app ["--wat"])
            let u_opt (dispatch sample_app ["greet" "alice" "--unknown"])
            let fl_val (dispatch sample_app ["greet" "alice" "--loud=yes"])
            let kw_miss_val (dispatch sample_app ["greet" "alice" "--times"])
            let kw_cluster (dispatch sample_app ["deploy" "-dp" "9000" "--token" "t" "prod"])
            let miss_arg (dispatch sample_app ["greet"])
            let miss_kw (dispatch sample_app ["deploy" "prod"])
            let bad_int (dispatch sample_app ["greet" "alice" "--times" "abc"])
            let extra_arg (dispatch sample_app ["greet" "alice" "extra"])
            all
                eq (u_task :code) 2
                ok ((u_task :stderr).contains? "unknown task: nope")
                eq (u_global :code) 2
                ok ((u_global :stderr).contains? "unknown global option: --wat")
                eq (u_opt :code) 2
                ok ((u_opt :stderr).contains? "unknown option: --unknown")
                eq (fl_val :code) 2
                ok ((fl_val :stderr).contains? "does not take a value")
                eq (kw_miss_val :code) 2
                ok ((kw_miss_val :stderr).contains? "requires a value")
                eq (kw_cluster :code) 2
                ok ((kw_cluster :stderr).contains? "cannot be clustered")
                eq (miss_arg :code) 2
                ok ((miss_arg :stderr).contains? "missing required argument <who>")
                eq (miss_kw :code) 2
                ok ((miss_kw :stderr).contains? "missing required option --token")
                eq (bad_int :code) 2
                ok ((bad_int :stderr).contains? "invalid Int for --times")
                eq (extra_arg :code) 2
                ok ((extra_arg :stderr).contains? "unexpected argument: extra")

        test "runtime Err exits with code 1 without printing usage"
            let r1 (dispatch sample_app ["greet" "bad"])
            let r2 (dispatch sample_app ["compose_fail"])
            all
                eq (r1 :code) 1
                eq (r1 :stderr) "error: refusing to greet bad\n"
                eq (r2 :code) 1
                eq (r2 :stderr) "error: wrapped: step exploded\n"

    describe "command formatting & execution helpers"
        test "format_cmd quotes spaces and empty args"
            let c (command "go" ["build" "-ldflags" "-s -w" "" "main.go"])
            eq (format_cmd c) "+ go build -ldflags \"-s -w\" \"\" main.go"

        test "ok_exec and exec map exit 0 to nil and non-zero to Err"
            let ok1 (ok_exec ($ true))
            let err1 (ok_exec ($ false))
            let ok2 (exec true)
            let err2 (exec false)
            all
                is_nil ok1
                eq err1 (Err "command exited with status 1")
                is_nil ok2
                eq err2 (Err "command \"false\" exited with status 1")
