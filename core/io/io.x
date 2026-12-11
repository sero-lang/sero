; Standard output and standard error string writers.
; Backed by module-private Go primitives injected by evaluator/io.go.

anno print [Str] Nil
defn print [s]
    __io_print s

anno println [Str] Nil
defn println [s]
    __io_println s

anno eprint [Str] Nil
defn eprint [s]
    __io_eprint s

anno eprintln [Str] Nil
defn eprintln [s]
    __io_eprintln s
