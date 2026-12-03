package main

import (
	"fmt"
	"io"
	"os"

	"github.com/sero-lang/lm/repl"
	"github.com/sero-lang/lm/runner"
	"github.com/sero-lang/lm/testrunner"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "run":
			os.Exit(runner.RunCLI(os.Args[2:], os.Stdout, os.Stderr))
		case "test":
			os.Exit(testrunner.RunCLI(os.Args[2:], os.Stdout, os.Stderr))
		case "-h", "--help", "help":
			printUsage(os.Stdout)
			return
		default:
			fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", os.Args[1])
			printUsage(os.Stderr)
			os.Exit(2)
		}
	}
	repl.Start()
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  lm                         Start the interactive REPL")
	fmt.Fprintln(w, "  lm run <file.x> [args...]  Execute an lm source file")
	fmt.Fprintln(w, "  lm test [flags] [paths...] Run self-hosted lm test files (*_test.x)")
}
