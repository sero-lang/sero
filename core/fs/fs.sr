; Minimal filesystem primitives: reading files and checking path existence.
; Backed by module-private Go primitives injected by evaluator/fs.go.

;; Reads the entire file at path as a UTF-8 string.
anno read_file [Str] (Result Str Str)
defn read_file [path]
    let res (__fs_read_file path)
    if (res :ok)
        Ok (res :content)
        Error (res :err)

;; Reports whether a file or directory exists at path.
anno exists? [Str] Bool
defn exists? [path]
    __fs_exists path
