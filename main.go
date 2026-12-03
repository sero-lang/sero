package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/sero-lang/lm/repl"
	"github.com/sero-lang/lm/runner"
	"github.com/sero-lang/lm/testrunner"
)

func main() {
	if len(os.Args) > 1 {
		os.Exit(dispatchCLI(os.Args[1:], os.Stdout, os.Stderr))
	}
	repl.Start()
}

func dispatchCLI(args []string, stdout, stderr io.Writer) int {
	switch args[0] {
	case "run":
		return runner.RunCLI(args[1:], stdout, stderr)
	case "test":
		return testrunner.RunCLI(args[1:], stdout, stderr)
	case "-h", "--help", "help":
		printUsage(stdout)
		return 0
	default:
		if looksLikeScript(args[0]) {
			return runner.RunFile(args[0], args[1:], stdout, stderr)
		}
		fmt.Fprintf(stderr, "Unknown command: %s\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func looksLikeScript(arg string) bool {
	if strings.HasPrefix(arg, "-") {
		return false
	}
	if strings.HasSuffix(arg, ".x") || strings.ContainsRune(arg, '/') || strings.ContainsRune(arg, os.PathSeparator) {
		return true
	}
	info, err := os.Stat(arg)
	return err == nil && !info.IsDir()
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  lm                         Start the interactive REPL")
	fmt.Fprintln(w, "  lm <file> [args...]        Execute an lm script directly (supports #! shebang)")
	fmt.Fprintln(w, "  lm run <file.x> [args...]  Execute an lm source file")
	fmt.Fprintln(w, "  lm test [flags] [paths...] Run self-hosted lm test files (*_test.x)")
}
