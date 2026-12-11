; Process arguments, environment variables, and process exit.
; Backed by module-private Go primitives injected by evaluator/os.go.

;; Returns the command-line arguments passed to the script (excluding the script path).
anno args [] (Vec Str)
defn args []
    (__os_args)

;; Looks up the environment variable named name, returning Some value or None if unset.
anno env [Str] (Option Str)
defn env [name]
    __os_env name

;; Exits the current process immediately with the given numeric status code.
anno exit [Int] Nil
defn exit [code]
    __os_exit code
