; Standard output and standard error string writers.
; Backed by module-private Go primitives injected by evaluator/io.go.

;; Writes s to standard output without a trailing newline.
anno print [Str] Nil
defn print [s]
    __io_print s

;; Writes s to standard output followed by a newline.
anno println [Str] Nil
defn println [s]
    __io_println s

;; Writes s to standard error without a trailing newline.
anno eprint [Str] Nil
defn eprint [s]
    __io_eprint s

;; Writes s to standard error followed by a newline.
anno eprintln [Str] Nil
defn eprintln [s]
    __io_eprintln s
