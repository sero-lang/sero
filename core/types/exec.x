import core [Result]

type StdOut Str
type StdErr Str
type ExitCode Int
type ExecErr [ExitCode StdErr]
type ExecConfig {:dir Str :env (Vec Str)}

type ExecResult (Result ExecErr StdOut)

type Exec (Fn [Str ExecConfig] ExecResult)
