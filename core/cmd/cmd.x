; External command execution module (stateless, argv-only).
; Backed by a module-private Go primitive (__cmd_exec) injected by evaluator/cmd.go.

import core [derive]

;; Specification for an external command to execute without a shell.
derive [Eq ToStr]
    struct Command {
        ;; Executable name or path.
        :program Str
        ;; Command-line arguments passed directly to the executable.
        :args (Vec Str)
        ;; Optional working directory for the child process.
        :dir (Option Str)
        ;; Extra [key value] environment variable pairs.
        :env (Vec [Str Str])
        ;; When true, starts with an empty environment instead of inheriting the parent's.
        :clear_env Bool
        ;; Optional UTF-8 string piped to the process's standard input.
        :stdin (Option Str)
        ;; Optional execution timeout in milliseconds.
        :timeout_ms (Option Int)
    }

;; Captured result of a completed command execution.
derive [Eq ToStr]
    struct Output {
        ;; Process exit status code (0 indicates success).
        :code Int
        ;; Captured standard output.
        :stdout Str
        ;; Captured standard error.
        :stderr Str
    }

;; Structured error returned when a command fails to start, times out, or exits non-zero.
derive [Eq ToStr]
    struct ExecError {
        ;; Machine-readable error category keyword (e.g. :not_found, :timeout, :exit).
        :kind Keyword
        ;; Human-readable description of the failure.
        :message Str
        ;; Process exit status code, or -1 if the process did not exit normally.
        :code Int
        ;; Captured standard output prior to failure.
        :stdout Str
        ;; Captured standard error prior to failure.
        :stderr Str
    }

impl Output
    ;; Returns true when the command exited with status code 0.
    anno ok? [Output] Bool
    msg ok? [{:code code}]
        = code 0

impl Command
    ;; Returns a new Command with argument a appended to :args.
    anno push_arg [Command Str] Command
    msg push_arg [c a]
        c :args ((c :args).conj a)

    ;; Returns a new Command with all arguments in extra appended to :args.
    anno push_args [Command (Vec Str)] Command
    msg push_args [c extra]
        c :args ((c :args).concat extra)

    ;; Returns a new Command with environment variable k=v appended to :env.
    anno push_env [Command Str Str] Command
    msg push_env [c k v]
        c :env ((c :env).conj [k v])

    ;; Executes the command and captures stdout and stderr into an Output value.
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

    ;; Executes the command streaming stdout and stderr live, returning its exit code.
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

;; Builds a Command for program with the given argument vector and default options.
anno command [Str (Vec Str)] Command
defn command [program cmd_args]
    Command {
        :program program
        :args cmd_args
        :dir None
        :stdin None
        :timeout_ms None
    }

;; Runs program with cmd_args and captures its Output.
anno run [Str (Vec Str)] (Result Output ExecError)
defn run [program cmd_args]
    (command program cmd_args).run

;; Runs program with cmd_args streaming output live and returns its exit status code.
anno exec [Str (Vec Str)] (Result Int ExecError)
defn exec [program cmd_args]
    (command program cmd_args).exec
