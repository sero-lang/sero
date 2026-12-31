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
	"github.com/sero-lang/sero/pkgmgr"
)

func parseFlagValue(args []string, i int, flagName string) (val string, nextIdx int, ok bool, err error) {
	arg := args[i]
	single := "-" + flagName
	double := "--" + flagName
	if arg == single || arg == double {
		if i+1 >= len(args) {
			return "", i, true, fmt.Errorf("flag %s requires a value", arg)
		}
		return args[i+1], i + 2, true, nil
	}
	if strings.HasPrefix(arg, single+"=") {
		return strings.TrimPrefix(arg, single+"="), i + 1, true, nil
	}
	if strings.HasPrefix(arg, double+"=") {
		return strings.TrimPrefix(arg, double+"="), i + 1, true, nil
	}
	return "", i, false, nil
}

// RunCLI implements the `sero run [flags] [<file.sr>] [args...]` subcommand and returns the process exit code.
// When no file is passed (or `sero run -- [args...]`), runs the `main` entrypoint declared in pkg.xdn.
// Runner flag parsing stops at the first positional <file.sr> argument so all subsequent
// arguments (including --help, -p, and --) are passed verbatim to the script via core/os.args.
func RunCLI(args []string, stdout, stderr io.Writer) int {
	var filePath string
	var appDir string
	var scriptArgs []string
	var profCfg profileConfig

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
				if appDir != "" {
					scriptArgs = args[i:]
				} else if looksLikeExplicitFile(args[i]) {
					filePath = args[i]
					scriptArgs = args[i+1:]
				} else {
					scriptArgs = args[i:]
				}
			}
			break
		}
		if val, next, matched, err := parseFlagValue(args, i, "app"); matched {
			if err != nil {
				fmt.Fprintf(stderr, "%v\n\n", err)
				printUsage(stderr)
				return 2
			}
			appDir = val
			i = next
			continue
		}
		if val, next, matched, err := parseFlagValue(args, i, "cpuprofile"); matched {
			if err != nil {
				fmt.Fprintf(stderr, "%v\n\n", err)
				printUsage(stderr)
				return 2
			}
			profCfg.cpuProfile = val
			i = next
			continue
		}
		if val, next, matched, err := parseFlagValue(args, i, "memprofile"); matched {
			if err != nil {
				fmt.Fprintf(stderr, "%v\n\n", err)
				printUsage(stderr)
				return 2
			}
			profCfg.memProfile = val
			i = next
			continue
		}
		if val, next, matched, err := parseFlagValue(args, i, "pprof-addr"); matched {
			if err != nil {
				fmt.Fprintf(stderr, "%v\n\n", err)
				printUsage(stderr)
				return 2
			}
			profCfg.pprofAddr = val
			i = next
			continue
		}
		if strings.HasPrefix(arg, "-") {
			fmt.Fprintf(stderr, "Unknown flag: %s\n\n", arg)
			printUsage(stderr)
			return 2
		}
		if appDir != "" {
			scriptArgs = args[i:]
			break
		}
		filePath = arg
		scriptArgs = args[i+1:]
		break
	}

	if appDir != "" {
		stopProf, err := startProfiling(profCfg, stderr)
		if err != nil {
			fmt.Fprintf(stderr, "%v\n", err)
			return 1
		}
		defer stopProf()

		return RunInstalledApp(appDir, scriptArgs, stdout, stderr)
	}

	if filePath == "" {
		pkgRoot, err := pkgmgr.FindPackageRoot("")
		if err != nil {
			fmt.Fprintf(stderr, "cannot locate %s: %v\n", pkgmgr.ManifestFile, err)
			return 1
		}
		if pkgRoot == "" {
			fmt.Fprintln(stderr, "Missing source file argument.")
			fmt.Fprintln(stderr, "")
			printUsage(stderr)
			return 2
		}
		manifest, err := pkgmgr.LoadManifest(pkgRoot)
		if err != nil {
			fmt.Fprintf(stderr, "invalid %s: %v\n", pkgmgr.ManifestFile, err)
			return 1
		}
		if manifest.Main == "" {
			fmt.Fprintf(stderr, "%s in %s does not declare a `main` entrypoint.\n", pkgmgr.ManifestFile, pkgRoot)
			return 2
		}
		filePath = filepath.Join(pkgRoot, filepath.FromSlash(manifest.Main))
	}

	stopProf, err := startProfiling(profCfg, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return 1
	}
	defer stopProf()

	return RunFile(filePath, scriptArgs, stdout, stderr)
}

func looksLikeExplicitFile(arg string) bool {
	if strings.HasSuffix(arg, ".sr") {
		return true
	}
	info, err := os.Stat(arg)
	return err == nil && !info.IsDir()
}

// RunFile loads, typechecks, and executes filePath in an isolated environment with
// scriptArgs, stdout, stderr, and the project's offline PackageGraph wired into
// evaluator.ProcessContext.
func RunFile(filePath string, scriptArgs []string, stdout, stderr io.Writer) int {
	content, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Fprintf(stderr, "cannot read file %s: %v\n", filePath, err)
		return 1
	}
	return RunSource(string(content), resolveScriptDir(filePath), scriptArgs, stdout, stderr)
}

// RunInstalledApp loads, verifies strictly offline, and executes an installed
// Sero application bundle stored at appDir with scriptArgs passed via core/os.args.
func RunInstalledApp(appDir string, scriptArgs []string, stdout, stderr io.Writer) int {
	mainFile, pkgGraph, err := pkgmgr.LoadInstalledAppOffline(appDir, "")
	if err != nil {
		writeLine(stderr, err.Error())
		return 1
	}
	content, err := os.ReadFile(mainFile)
	if err != nil {
		fmt.Fprintf(stderr, "cannot read file %s: %v\n", mainFile, err)
		return 1
	}
	return runSourceWithGraph(string(content), resolveScriptDir(mainFile), pkgGraph, scriptArgs, stdout, stderr)
}

// RunSource parses, typechecks, and executes inline sero source code with scriptDir
// (used for relative imports and pkg.xdn discovery; defaults to cwd when empty),
// scriptArgs, stdout, and stderr wired into evaluator.ProcessContext.
func RunSource(source, scriptDir string, scriptArgs []string, stdout, stderr io.Writer) int {
	if scriptDir == "" {
		if wd, err := os.Getwd(); err == nil {
			scriptDir = wd
		}
	}
	pkgGraph, _, err := evaluator.LoadProjectGraph(scriptDir, false)
	if err != nil {
		writeLine(stderr, err.Error())
		return 1
	}
	return runSourceWithGraph(source, scriptDir, pkgGraph, scriptArgs, stdout, stderr)
}

func runSourceWithGraph(source, scriptDir string, pkgGraph *pkgmgr.PackageGraph, scriptArgs []string, stdout, stderr io.Writer) int {
	p := parser.NewParser(source)
	p.Parse()
	if len(p.Errors) > 0 {
		for _, pe := range p.Errors {
			writeLine(stderr, pe.String())
		}
		return 1
	}

	exitCode := 0
	evaluator.WithIsolatedModules(func() {
		ctx := evaluator.ProcessContext{
			Args:         scriptArgs,
			Stdout:       stdout,
			Stderr:       stderr,
			ScriptDir:    scriptDir,
			PackageGraph: pkgGraph,
		}
		evaluator.WithProcessContext(ctx, func() {
			env := ast.NewEnvironment()
			if _, err := evaluator.LoadBuiltins(env); err != nil {
				fmt.Fprintf(stderr, "failed to load builtins: %v\n", err)
				exitCode = 1
				return
			}
			if err := evaluator.LoadCorePrelude(env); err != nil {
				fmt.Fprintf(stderr, "failed to load core prelude: %v\n", err)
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

			if _, err := evaluator.EvalScript(p.Program, env); err != nil {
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
	fmt.Fprintln(w, "  sero run <file.sr> [args...]         Execute a sero source file")
	fmt.Fprintln(w, "  sero run [flags] <file.sr> [args...] Execute with profiling flags")
	fmt.Fprintln(w, "  sero run [-- args...]                Execute the `main` entrypoint declared in pkg.xdn")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Flags (must appear before <file.sr> or --):")
	fmt.Fprintln(w, "  --cpuprofile <file>   Write CPU profile to file")
	fmt.Fprintln(w, "  --memprofile <file>   Write memory heap profile to file")
	fmt.Fprintln(w, "  --pprof-addr <addr>   Serve live net/http/pprof on addr (e.g. 127.0.0.1:6060)")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "All arguments after <file.sr> (or --) are passed verbatim to the script via core/os.args.")
}
