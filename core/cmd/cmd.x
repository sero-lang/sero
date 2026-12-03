; External command execution module (stateless, argv-only).
; Backed by a module-private Go primitive (__cmd_exec) injected by evaluator/cmd.go.

import core [Maybe Result Err]

struct Command {
    :program Str
    :args (Vec Str)
    :dir (Maybe Str)
    :env (Vec [Str Str])
    :clear_env Bool
    :stdin (Maybe Str)
    :timeout_ms (Maybe Int)
}

struct Output {
    :code Int
    :stdout Str
    :stderr Str
}

struct ExecError {
    :kind Keyword
    :message Str
    :code Int
    :stdout Str
    :stderr Str
}

impl Eq Command
    msg = [a b]
        let sa {
            :program (a :program)
            :args (a :args)
            :dir (a :dir)
            :env (a :env)
            :clear_env (a :clear_env)
            :stdin (a :stdin)
            :timeout_ms (a :timeout_ms)
        }
        let sb {
            :program (b :program)
            :args (b :args)
            :dir (b :dir)
            :env (b :env)
            :clear_env (b :clear_env)
            :stdin (b :stdin)
            :timeout_ms (b :timeout_ms)
        }
        = sa sb

impl Eq Output
    msg = [a b]
        let sa {:code (a :code) :stdout (a :stdout) :stderr (a :stderr)}
        let sb {:code (b :code) :stdout (b :stdout) :stderr (b :stderr)}
        = sa sb

impl Eq ExecError
    msg = [a b]
        let sa {:kind (a :kind) :message (a :message) :code (a :code) :stdout (a :stdout) :stderr (a :stderr)}
        let sb {:kind (b :kind) :message (b :message) :code (b :code) :stdout (b :stdout) :stderr (b :stderr)}
        = sa sb

impl Output
    anno ok? [Output] Bool
    msg ok? [o]
        = (o :code) 0

impl Command
    anno push_arg [Command Str] Command
    msg push_arg [c a]
        c :args ((c :args).push a)

    anno push_args [Command (Vec Str)] Command
    msg push_args [c extra]
        anno go [(Vec Str) Int] (Vec Str)
        defn go [acc i]
            match (extra.get i)
                Nil
                    acc
                item
                    go (acc.push item) (+ i 1)
        c :args (go (c :args) 0)

    anno push_env [Command Str Str] Command
    msg push_env [c k v]
        c :env ((c :env).push [k v])

    anno run [Command] (Result ExecError Output)
    msg run [c]
        let req {
            :program (c :program)
            :args (c :args)
            :dir (c :dir)
            :env (c :env)
            :clear_env (c :clear_env)
            :stdin (c :stdin)
            :timeout_ms (c :timeout_ms)
        }
        let res (__cmd_exec req)
        if (res :ok)
            Output {
                :code (res :code)
                :stdout (res :stdout)
                :stderr (res :stderr)
            }
            Err (ExecError {
                :kind (res :err_kind)
                :message (res :err_msg)
                :code (res :code)
                :stdout (res :stdout)
                :stderr (res :stderr)
            })

    anno exec [Command] (Result ExecError Int)
    msg exec [c]
        let req {
            :program (c :program)
            :args (c :args)
            :dir (c :dir)
            :env (c :env)
            :clear_env (c :clear_env)
            :stdin (c :stdin)
            :timeout_ms (c :timeout_ms)
        }
        let res (__cmd_exec_stream req)
        if (res :ok)
            res :code
            Err (ExecError {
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
    }

anno run [Str (Vec Str)] (Result ExecError Output)
defn run [program cmd_args]
    (command program cmd_args).run

anno exec [Str (Vec Str)] (Result ExecError Int)
defn exec [program cmd_args]
    (command program cmd_args).exec
