import core [Err Ok Empty Result]
import core/cmd [$!]
import core/os [eprintln]
import task [deftask $]

let default_app "lisp-pic"

anno run_vet [] (Result Str Unit)
defn run_vet []
    $ go vet "./..."

anno run_go_tests [] (Result Str Unit)
defn run_go_tests []
    $ go test "./..."

anno run_lm_tests [(Vec Str)] (Result Str Unit)
defn run_lm_tests [paths]
    $ go run main.go test ~..paths

deftask build
    :doc "Build the executable"
    :default
    :kwarg out Str {:long "out" :short "o" :default default_app :desc "Output binary path"}
    $ go build -o ~out main.go

deftask run
    :doc "Start the interactive REPL"
    $ go run main.go

deftask test
    :doc "Run all Go tests"
    run_go_tests

deftask test_lm
    :doc "Run self-hosted lm test suites (*_test.x)"
    :arg paths (Vec Str) "Optional test files or directories"
    run_lm_tests paths

deftask fmt
    :doc "Format all Go files"
    $ go fmt "./..."

deftask vet
    :doc "Vet all Go packages"
    run_vet

deftask check
    :doc "Run formatting, vet, Go tests, and lm tests"
    match ($! gofmt -l ".")
        (Err e)
            Err (e :message)
        (Ok out)
            let unformatted ((out :stdout).trim)
            if (unformatted.empty?)
                match (run_vet)
                    (Err e)
                        Err e
                    (Ok _)
                        match (run_go_tests)
                            (Err e)
                                Err e
                            (Ok _)
                                run_lm_tests []
                do
                    eprintln "Unformatted files:\n" unformatted
                    Err "gofmt check failed"

deftask clean
    :doc "Remove built binary"
    :kwarg out Str {:long "out" :short "o" :default default_app :desc "Binary path to remove"}
    $ rm -f ~out
