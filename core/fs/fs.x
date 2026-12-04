; Minimal filesystem primitives: reading files and checking path existence.
; Backed by module-private Go primitives injected by evaluator/fs.go.

import core [Result Err]

anno read_file [Str] (Result Str Str)
defn read_file [path]
    let res (__fs_read_file path)
    if (res :ok)
        res :content
        Err (res :err)

anno exists? [Str] Bool
defn exists? [path]
    __fs_exists path
