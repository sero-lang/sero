package main

import (
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"

	"github.com/sero-lang/sero/lsp"
	"github.com/sero-lang/sero/pkgmgr"
	"github.com/sero-lang/sero/repl"
	"github.com/sero-lang/sero/runner"
	"github.com/sero-lang/sero/testrunner"
)

// Build metadata injected at link time via -ldflags (e.g. by GoReleaser).
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	if len(os.Args) > 1 {
		os.Exit(dispatchCLI(os.Args[1:], os.Stdout, os.Stderr))
	}
	ver, _, _ := resolveBuildInfo()
	repl.StartWithVersion(ver)
}

func dispatchCLI(args []string, stdout, stderr io.Writer) int {
	switch args[0] {
	case "run":
		return runner.RunCLI(args[1:], stdout, stderr)
	case "test":
		return testrunner.RunCLI(args[1:], stdout, stderr)
	case "pkg":
		return pkgmgr.RunCLI(args[1:], stdout, stderr)
	case "install":
		return pkgmgr.RunInstallCLI(args[1:], stdout, stderr)
	case "uninstall":
		return pkgmgr.RunUninstallCLI(args[1:], stdout, stderr)
	case "lsp":
		return lsp.RunCLI(args[1:], os.Stdin, stdout, stderr)
	case "version", "-v", "--version":
		printVersion(stdout)
		return 0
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

func resolveBuildInfo() (ver, rev, built string) {
	ver, rev, built = version, commit, date
	if info, ok := debug.ReadBuildInfo(); ok {
		if ver == "dev" && info.Main.Version != "" && info.Main.Version != "(devel)" {
			ver = strings.TrimPrefix(info.Main.Version, "v")
		}
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				if rev == "none" && s.Value != "" {
					if len(s.Value) > 7 {
						rev = s.Value[:7]
					} else {
						rev = s.Value
					}
				}
			case "vcs.time":
				if built == "unknown" && s.Value != "" {
					built = s.Value
				}
			}
		}
	}
	return ver, rev, built
}

func printVersion(w io.Writer) {
	ver, rev, built := resolveBuildInfo()
	var meta []string
	meta = append(meta, "alpha — unstable APIs")
	if rev != "" && rev != "none" {
		meta = append(meta, "commit "+rev)
	}
	if built != "" && built != "unknown" {
		meta = append(meta, "built "+built)
	}
	fmt.Fprintf(w, "sero %s (%s)\n", ver, strings.Join(meta, "; "))
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Sero (alpha — APIs are unstable and subject to breaking changes)")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  sero                         Start the interactive REPL")
	fmt.Fprintln(w, "  sero <file> [args...]        Execute a sero script directly (supports #! shebang)")
	fmt.Fprintln(w, "  sero run [file.sr|alias] [args...] Execute a sero file, pkg.xdn dep tool, or root main.sr")
	fmt.Fprintln(w, "  sero test [flags] [paths...] Run self-hosted sero test files (*_test.sr)")
	fmt.Fprintln(w, "  sero pkg <cmd> [args...]     Manage packages and dependencies (init/add/remove/sync/update/list)")
	fmt.Fprintln(w, "  sero install <target>        Install a sero package executable into ~/.local/bin")
	fmt.Fprintln(w, "  sero uninstall <name>        Remove a sero-installed executable from ~/.local/bin")
	fmt.Fprintln(w, "  sero lsp [--stdio]           Start the Language Server Protocol (LSP) server")
	fmt.Fprintln(w, "  sero version                 Print version and build information")
}
