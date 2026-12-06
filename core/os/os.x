; Process arguments, environment variables, stderr output, and process exit.
; Backed by module-private Go primitives injected by evaluator/os.go.

import core [Maybe]

anno args [] (Vec Str)
defn args []
    (__os_args)

anno env [Str] (Maybe Str)
defn env [name]
    __os_env name

anno eprint [..Any] Unit
defn eprint [..vals]
    __os_eprint vals

anno eprintln [..Any] Unit
defn eprintln [..vals]
    __os_eprintln vals

anno exit [Int] Unit
defn exit [code]
    __os_exit code
