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
    anno arg [Command Str] Command
    msg arg [c a]
        Command {
            :program (c :program)
            :args ((c :args).push a)
            :dir (c :dir)
            :env (c :env)
            :clear_env (c :clear_env)
            :stdin (c :stdin)
            :timeout_ms (c :timeout_ms)
        }

    anno args [Command (Vec Str)] Command
    msg args [c extra]
        anno go [(Vec Str) Int] (Vec Str)
        defn go [acc i]
            match (extra.get i)
                Nil
                    acc
                item
                    go (acc.push item) (+ i 1)
        Command {
            :program (c :program)
            :args (go (c :args) 0)
            :dir (c :dir)
            :env (c :env)
            :clear_env (c :clear_env)
            :stdin (c :stdin)
            :timeout_ms (c :timeout_ms)
        }

    anno dir [Command Str] Command
    msg dir [c d]
        Command {
            :program (c :program)
            :args (c :args)
            :dir d
            :env (c :env)
            :clear_env (c :clear_env)
            :stdin (c :stdin)
            :timeout_ms (c :timeout_ms)
        }

    anno env [Command Str Str] Command
    msg env [c k v]
        Command {
            :program (c :program)
            :args (c :args)
            :dir (c :dir)
            :env ((c :env).push [k v])
            :clear_env (c :clear_env)
            :stdin (c :stdin)
            :timeout_ms (c :timeout_ms)
        }

    anno clear_env [Command Bool] Command
    msg clear_env [c flag]
        Command {
            :program (c :program)
            :args (c :args)
            :dir (c :dir)
            :env (c :env)
            :clear_env flag
            :stdin (c :stdin)
            :timeout_ms (c :timeout_ms)
        }

    anno stdin [Command Str] Command
    msg stdin [c input]
        Command {
            :program (c :program)
            :args (c :args)
            :dir (c :dir)
            :env (c :env)
            :clear_env (c :clear_env)
            :stdin input
            :timeout_ms (c :timeout_ms)
        }

    anno timeout_ms [Command Int] Command
    msg timeout_ms [c ms]
        Command {
            :program (c :program)
            :args (c :args)
            :dir (c :dir)
            :env (c :env)
            :clear_env (c :clear_env)
            :stdin (c :stdin)
            :timeout_ms ms
        }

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

anno command [Str (Vec Str)] Command
defn command [program cmd_args]
    Command {
        :program program
        :args cmd_args
    }

anno run [Str (Vec Str)] (Result ExecError Output)
defn run [program cmd_args]
    (command program cmd_args).run
