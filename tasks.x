#!/usr/bin/env lm

import core [Err Empty]
import core/cmd [$!]
import core/os [eprintln]
import core/task [deftask run_cli exec]

let default_app "lisp-pic"

deftask build
    :doc "Build the executable"
    :kwarg out Str {:long "out" :short "o" :default default_app :desc "Output binary path"}
    exec go build -o ~out main.go

deftask run
    :doc "Start the interactive REPL"
    exec go run main.go

deftask test
    :doc "Run all Go tests"
    exec go test "./..."

deftask test_lm
    :doc "Run self-hosted lm test suites (*_test.x)"
    :arg paths (Vec Str) "Optional test files or directories"
    exec go run main.go test ~..paths

deftask fmt
    :doc "Format all Go files"
    exec go fmt "./..."

deftask vet
    :doc "Vet all Go packages"
    exec go vet "./..."

deftask check
    :doc "Run formatting, vet, Go tests, and lm tests"
    match ($! gofmt -l ".")
        (Err e)
            Err (e :message)
        out
            let unformatted ((out :stdout).trim)
            if (unformatted.empty?)
                match (vet)
                    (Err e)
                        Err e
                    Nil
                        match (test)
                            (Err e)
                                Err e
                            Nil
                                test_lm []
                do
                    eprintln "Unformatted files:\n" unformatted
                    Err "gofmt check failed"

deftask clean
    :doc "Remove built binary"
    :kwarg out Str {:long "out" :short "o" :default default_app :desc "Binary path to remove"}
    exec rm -f ~out

run_cli {:name "./tasks.x" :desc "lm build, test, and verification tasks" :default "build"}
    , [build run test test_lm fmt vet check clean]
