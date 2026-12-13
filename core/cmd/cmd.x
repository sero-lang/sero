; External command execution module (stateless, argv-only, concurrent OS pipes).
; Backed by module-private Go primitives (__cmd_exec, __cmd_exec_stream) injected by evaluator/cmd.go.

import core [derive format Empty]

;; Standard input source for a Command stage.
derive [Eq ToStr]
    enum Stdin [c]
        ;; Inherit parent stdin in .exec ($); empty/null stdin in .run ($!).
        Default
        ;; Explicitly inherit the parent process's stdin.
        Inherit
        ;; Explicitly attach empty (/dev/null) stdin.
        Null
        ;; Feed raw immutable bytes to the command's stdin.
        FromBytes Bytes
        ;; Wire the upstream Command's stdout directly to this stage's stdin via an OS pipe.
        FromPipe c

;; Specification for an external command (or lazy OS pipeline via FromPipe) executed without a shell.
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
        ;; Standard input source (Default, Inherit, Null, FromBytes, or FromPipe upstream).
        :stdin (Stdin Command)
        ;; Optional execution timeout in milliseconds.
        :timeout_ms (Option Int)
        ;; When true, a non-zero exit status from this stage does not fail the command/pipeline.
        :allow_nonzero Bool
    }

;; Captured result of a completed command or pipeline execution.
derive [Eq ToStr]
    struct Output {
        ;; Process exit status code (0 indicates success).
        :code Int
        ;; Captured standard output bytes.
        :stdout Bytes
        ;; Captured standard error bytes (concatenated in stage order for pipelines).
        :stderr Bytes
    }

;; Exhaustive error type returned when a command or pipeline fails to start, times out, or exits non-zero.
derive [Eq ToStr]
    enum ExecError
        ;; Process ran and exited with a non-zero status code (stage program name + captured Output).
        Exit Str Output
        ;; Executable or working directory was not found.
        NotFound Str
        ;; Permission denied executing binary or accessing working directory.
        PermissionDenied Str
        ;; Command or pipeline exceeded :timeout_ms (carries partial captured Output).
        Timeout Output
        ;; Invalid command configuration (empty program, NUL byte, non-positive timeout, bad env/dir).
        Invalid Str
        ;; Other OS-level failure (pipe creation, fork, wait).
        OsError Str

impl Output
    ;; Returns true when the command exited with status code 0.
    anno ok? [Output] Bool
    defn ok? [{:code code}]
        = code 0

impl ExecError
    ;; Formats an ExecError into a concise human-readable error message.
    anno message [ExecError] Str
    defn message [e]
        match e
            (Exit prog {:code code :stderr stderr})
                let err_txt ((stderr.to_utf8_lossy).trim)
                if (err_txt.empty?)
                    format "command '{}' exited with status {}" prog code
                    format "command '{}' exited with status {}: {}" prog code err_txt
            (NotFound msg)
                format "command not found: {}" msg
            (PermissionDenied msg)
                format "permission denied: {}" msg
            (Timeout _)
                "command timed out"
            (Invalid msg)
                format "invalid command: {}" msg
            (OsError msg)
                format "os error: {}" msg

impl Command
    ;; Returns a new Command with argument a appended to :args.
    anno push_arg [Command Str] Command
    defn push_arg [c a]
        c :args ((c :args).conj a)

    ;; Returns a new Command with all arguments in extra appended to :args.
    anno push_args [Command (Vec Str)] Command
    defn push_args [c extra]
        c :args ((c :args).concat extra)

    ;; Returns a new Command with environment variable k=v appended to :env.
    anno push_env [Command Str Str] Command
    defn push_env [c k v]
        c :env ((c :env).conj [k v])

    ;; Returns a new Command piping upstream's stdout into downstream's leftmost stage stdin.
    anno pipe [Command Command] Command
    defn pipe [upstream downstream]
        match (downstream :stdin)
            (FromPipe prev)
                downstream :stdin (FromPipe (upstream.pipe prev))
            _
                downstream :stdin (FromPipe upstream)

    ;; Returns a new Command whose stdin is fed from raw Bytes.
    anno stdin_bytes [Command Bytes] Command
    defn stdin_bytes [c b]
        c :stdin (FromBytes b)

    ;; Returns a new Command whose stdin is fed from UTF-8 string bytes.
    anno stdin_str [Command Str] Command
    defn stdin_str [c s]
        c :stdin (FromBytes (s.to_bytes))

    ;; Executes the command or pipeline and captures stdout and stage-ordered stderr as Bytes.
    anno run [Command] (Result Output ExecError)
    defn run [c]
        anno flatten [Command] (Vec {:program Str :args (Vec Str) :dir (Option Str) :env (Vec [Str Str]) :clear_env Bool :stdin_mode Keyword :stdin_bytes Bytes :timeout_ms (Option Int) :allow_nonzero Bool})
        defn flatten [stage]
            let prev
                match (stage :stdin)
                    (FromPipe up)
                        flatten up
                    _
                        []
            let [mode data]
                match (stage :stdin)
                    Inherit
                        [:inherit ("".to_bytes)]
                    Null
                        [:null ("".to_bytes)]
                    (FromBytes b)
                        [:bytes b]
                    _
                        [:default ("".to_bytes)]
            prev.conj {
                :program (stage :program)
                :args (stage :args)
                :dir (stage :dir)
                :env (stage :env)
                :clear_env (stage :clear_env)
                :stdin_mode mode
                :stdin_bytes data
                :timeout_ms (stage :timeout_ms)
                :allow_nonzero (stage :allow_nonzero)
            }

        let res (__cmd_exec (flatten c))
        if (res :ok)
            Ok (Output {
                :code (res :code)
                :stdout (res :stdout)
                :stderr (res :stderr)
            })
            match (res :err_kind)
                :exit
                    Error (Exit (res :err_prog) (Output {
                        :code (res :code)
                        :stdout (res :stdout)
                        :stderr (res :stderr)
                    }))
                :not_found
                    Error (NotFound (res :err_msg))
                :permission_denied
                    Error (PermissionDenied (res :err_msg))
                :timeout
                    Error (Timeout (Output {
                        :code (res :code)
                        :stdout (res :stdout)
                        :stderr (res :stderr)
                    }))
                :invalid
                    Error (Invalid (res :err_msg))
                _
                    Error (OsError (res :err_msg))

    ;; Executes the command or pipeline streaming stdout and stderr live.
    anno exec [Command] (Result Nil ExecError)
    defn exec [c]
        anno flatten [Command] (Vec {:program Str :args (Vec Str) :dir (Option Str) :env (Vec [Str Str]) :clear_env Bool :stdin_mode Keyword :stdin_bytes Bytes :timeout_ms (Option Int) :allow_nonzero Bool})
        defn flatten [stage]
            let prev
                match (stage :stdin)
                    (FromPipe up)
                        flatten up
                    _
                        []
            let [mode data]
                match (stage :stdin)
                    Inherit
                        [:inherit ("".to_bytes)]
                    Null
                        [:null ("".to_bytes)]
                    (FromBytes b)
                        [:bytes b]
                    _
                        [:default ("".to_bytes)]
            prev.conj {
                :program (stage :program)
                :args (stage :args)
                :dir (stage :dir)
                :env (stage :env)
                :clear_env (stage :clear_env)
                :stdin_mode mode
                :stdin_bytes data
                :timeout_ms (stage :timeout_ms)
                :allow_nonzero (stage :allow_nonzero)
            }

        let res (__cmd_exec_stream (flatten c))
        if (res :ok)
            Ok Nil
            match (res :err_kind)
                :exit
                    Error (Exit (res :err_prog) (Output {
                        :code (res :code)
                        :stdout (res :stdout)
                        :stderr (res :stderr)
                    }))
                :not_found
                    Error (NotFound (res :err_msg))
                :permission_denied
                    Error (PermissionDenied (res :err_msg))
                :timeout
                    Error (Timeout (Output {
                        :code (res :code)
                        :stdout (res :stdout)
                        :stderr (res :stderr)
                    }))
                :invalid
                    Error (Invalid (res :err_msg))
                _
                    Error (OsError (res :err_msg))

;; Builds a Command for program with the given argument vector and default options.
anno command [Str (Vec Str)] Command
defn command [program cmd_args]
    Command {
        :program program
        :args cmd_args
        :dir None
        :stdin Default
        :timeout_ms None
        :allow_nonzero false
    }

;; Runs program with cmd_args and captures its Output.
anno run [Str (Vec Str)] (Result Output ExecError)
defn run [program cmd_args]
    (command program cmd_args).run

;; Runs program with cmd_args streaming output live.
anno exec [Str (Vec Str)] (Result Nil ExecError)
defn exec [program cmd_args]
    (command program cmd_args).exec
