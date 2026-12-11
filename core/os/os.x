; Process arguments, environment variables, and process exit.
; Backed by module-private Go primitives injected by evaluator/os.go.

anno args [] (Vec Str)
defn args []
    (__os_args)

anno env [Str] (Option Str)
defn env [name]
    __os_env name

anno exit [Int] Nil
defn exit [code]
    __os_exit code
