package runner

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/evaluator"
	"github.com/sero-lang/sero/parser"
)

// RunCLI implements the `sero run <file.sr> [args...]` subcommand and returns the process exit code.
// Runner flag parsing stops at the first positional <file.sr> argument so all subsequent
// arguments (including --help, -p, and --) are passed verbatim to the script via core/os.args.
func RunCLI(args []string, stdout, stderr io.Writer) int {
	var filePath string
	var scriptArgs []string

	i := 0
	for i < len(args) {
		arg := args[i]
		if arg == "-h" || arg == "--help" {
			printUsage(stdout)
			return 0
		}
		if arg == "--" {
			i++
			if i < len(args) {
				filePath = args[i]
				scriptArgs = args[i+1:]
			}
			break
		}
		if strings.HasPrefix(arg, "-") {
			fmt.Fprintf(stderr, "Unknown flag: %s\n\n", arg)
			printUsage(stderr)
			return 2
		}
		filePath = arg
		scriptArgs = args[i+1:]
		break
	}

	if filePath == "" {
		fmt.Fprintln(stderr, "Missing source file argument.")
		fmt.Fprintln(stderr, "")
		printUsage(stderr)
		return 2
	}

	return RunFile(filePath, scriptArgs, stdout, stderr)
}

// RunFile loads, typechecks, and executes filePath in an isolated environment with
// scriptArgs, stdout, and stderr wired into evaluator.ProcessContext.
func RunFile(filePath string, scriptArgs []string, stdout, stderr io.Writer) int {
	content, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Fprintf(stderr, "cannot read file %s: %v\n", filePath, err)
		return 1
	}

	p := parser.NewParser(string(content))
	p.Parse()
	if len(p.Errors) > 0 {
		for _, pe := range p.Errors {
			writeLine(stderr, pe.String())
		}
		return 1
	}

	scriptDir := resolveScriptDir(filePath)

	exitCode := 0
	evaluator.WithIsolatedModules(func() {
		ctx := evaluator.ProcessContext{
			Args:      scriptArgs,
			Stdout:    stdout,
			Stderr:    stderr,
			ScriptDir: scriptDir,
		}
		evaluator.WithProcessContext(ctx, func() {
			env := ast.NewEnvironment()
			if _, err := evaluator.LoadBuiltins(env); err != nil {
				fmt.Fprintf(stderr, "failed to load builtins: %v\n", err)
				exitCode = 1
				return
			}

			defer func() {
				if r := recover(); r != nil {
					if sig, ok := r.(evaluator.ExitSignal); ok {
						exitCode = sig.Code
						return
					}
					fmt.Fprintf(stderr, "Runtime panic: %v\n", r)
					exitCode = 1
				}
			}()

			if _, err := evaluator.Eval(p.Program, env, nil); err != nil {
				writeLine(stderr, err.Error())
				exitCode = 1
				return
			}
		})
	})

	return exitCode
}

func resolveScriptDir(filePath string) string {
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		return filepath.Dir(filePath)
	}
	if resolved, err := filepath.EvalSymlinks(absPath); err == nil {
		return filepath.Dir(resolved)
	}
	return filepath.Dir(absPath)
}

func writeLine(w io.Writer, msg string) {
	io.WriteString(w, msg)
	if !strings.HasSuffix(msg, "\n") {
		io.WriteString(w, "\n")
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  sero run <file.sr> [args...]  Execute a sero source file")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "All arguments after <file.sr> are passed verbatim to the script via core/os.args.")
}
