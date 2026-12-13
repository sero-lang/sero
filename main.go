package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/sero-lang/sero/pkgmgr"
	"github.com/sero-lang/sero/repl"
	"github.com/sero-lang/sero/runner"
	"github.com/sero-lang/sero/testrunner"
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
	case "pkg":
		return pkgmgr.RunCLI(args[1:], stdout, stderr)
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
	if strings.HasSuffix(arg, ".sr") || strings.ContainsRune(arg, '/') || strings.ContainsRune(arg, os.PathSeparator) {
		return true
	}
	info, err := os.Stat(arg)
	return err == nil && !info.IsDir()
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  sero                         Start the interactive REPL")
	fmt.Fprintln(w, "  sero <file> [args...]        Execute a sero script directly (supports #! shebang)")
	fmt.Fprintln(w, "  sero run [file.sr] [args...] Execute a sero file or pkg.xdn main entrypoint")
	fmt.Fprintln(w, "  sero test [flags] [paths...] Run self-hosted sero test files (*_test.sr)")
	fmt.Fprintln(w, "  sero pkg <cmd> [args...]     Manage packages and dependencies (init/add/remove/sync/update/list)")
}
