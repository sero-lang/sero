; Streaming command execution helpers for core/task.

import core/cmd [Command ExecError build_cmd_ast]
import core/os [eprintln]

anno format_cmd_token [Str] Str
defn format_cmd_token [s]
    if (or (s.empty?) (or (s.contains? " ") (or (s.contains? "\t") (s.contains? "\n"))))
        do
            let esc (((s.replace "\"" "\\\"").replace "\n" "\\n").replace "\t" "\\t")
            concat "\"" esc "\""
        s

anno format_cmd [Command] Str
defn format_cmd [c]
    let cmd_args (c :args)
    anno go [Int Str] Str
    defn go [i acc]
        match (cmd_args.get i)
            Nil
                acc
            a
                go (i.+ 1) (concat acc " " (format_cmd_token a))
    go 0 (concat "+ " (format_cmd_token (c :program)))

anno ok_exec [(Result ExecError Int)] (Result Str Nil)
defn ok_exec [res]
    match res
        (Err e)
            Err (e :message)
        code
            if (= code 0)
                nil
                Err (concat "command exited with status " (str code))

anno run_echoed [Command] (Result Str Nil)
defn run_echoed [c]
    eprintln (format_cmd c)
    match (c.exec)
        (Err e)
            Err (e :message)
        code
            if (= code 0)
                nil
                Err (concat "command \"" (c :program) "\" exited with status " (str code))

defmacro exec [..tokens]
    let cmd_ast (build_cmd_ast tokens)
    `(~run_echoed ~cmd_ast)
