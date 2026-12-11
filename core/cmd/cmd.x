; External command execution module (stateless, argv-only).
; Backed by a module-private Go primitive (__cmd_exec) injected by evaluator/cmd.go.

import core [derive]

derive [Eq ToStr]
    struct Command {
        :program Str
        :args (Vec Str)
        :dir (Option Str)
        :env (Vec [Str Str])
        :clear_env Bool
        :stdin (Option Str)
        :timeout_ms (Option Int)
    }

derive [Eq ToStr]
    struct Output {
        :code Int
        :stdout Str
        :stderr Str
    }

derive [Eq ToStr]
    struct ExecError {
        :kind Keyword
        :message Str
        :code Int
        :stdout Str
        :stderr Str
    }

impl Output
    anno ok? [Output] Bool
    msg ok? [{:code code}]
        = code 0

impl Command
    anno push_arg [Command Str] Command
    msg push_arg [c a]
        c :args ((c :args).conj a)

    anno push_args [Command (Vec Str)] Command
    msg push_args [c extra]
        c :args ((c :args).concat extra)

    anno push_env [Command Str Str] Command
    msg push_env [c k v]
        c :env ((c :env).conj [k v])

    anno run [Command] (Result Output ExecError)
    msg run [c]
        let res (__cmd_exec (unwrap c))
        if (res :ok)
            Ok (Output {
                :code (res :code)
                :stdout (res :stdout)
                :stderr (res :stderr)
            })
            Error (ExecError {
                :kind (res :err_kind)
                :message (res :err_msg)
                :code (res :code)
                :stdout (res :stdout)
                :stderr (res :stderr)
            })

    anno exec [Command] (Result Int ExecError)
    msg exec [c]
        let res (__cmd_exec_stream (unwrap c))
        if (res :ok)
            Ok (res :code)
            Error (ExecError {
                :kind (res :err_kind)
                :message (res :err_msg)
                :code (res :code)
                :stdout (res :stdout)
                :stderr (res :stderr)
            })

anno command [Str (Vec Str)] Command
defn command [program cmd_args]
    Command {
        :program program
        :args cmd_args
        :dir None
        :stdin None
        :timeout_ms None
    }

anno run [Str (Vec Str)] (Result Output ExecError)
defn run [program cmd_args]
    (command program cmd_args).run

anno exec [Str (Vec Str)] (Result Int ExecError)
defn exec [program cmd_args]
    (command program cmd_args).exec
