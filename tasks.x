import core [Empty format]
import core/cmd [$!]
import core/io [eprintln]
import task [deftask $]

let default_app "lisp-pic"

anno run_vet [] (Result Nil Str)
defn run_vet []
    $ go vet "./..."

anno run_go_tests [] (Result Nil Str)
defn run_go_tests []
    $ go test "./..."

anno run_lm_tests [(Vec Str)] (Result Nil Str)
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
        (Error e)
            Error (e :message)
        (Ok out)
            let unformatted ((out :stdout).trim)
            if (unformatted.empty?)
                match (run_vet)
                    (Error e)
                        Error e
                    (Ok _)
                        match (run_go_tests)
                            (Error e)
                                Error e
                            (Ok _)
                                run_lm_tests []
                do
                    eprintln (format "Unformatted files:\n{}" unformatted)
                    Error "gofmt check failed"

deftask clean
    :doc "Remove built binary"
    :kwarg out Str {:long "out" :short "o" :default default_app :desc "Binary path to remove"}
    $ rm -f ~out
