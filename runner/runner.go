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

// RunCLI implements the `sero run [flags] [<file.sr>|<alias>] [args...]` subcommand and returns the process exit code.
// When no file or dependency alias is passed (or `sero run -- [args...]`), runs the root `main.sr` entrypoint of the nearest pkg.xdn.
// When a bare dependency alias (from pkg.xdn deps/dev_deps) is passed, runs that package's root `main.sr` within the project's PackageGraph.
// Runner flag parsing stops at the first positional argument so all subsequent
// arguments (including --help, -p, and --) are passed verbatim to the script via core/os.args.
func RunCLI(args []string, stdout, stderr io.Writer) int {
	var filePath string
	var toolAlias string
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
		if !looksLikeExplicitFilePath(arg) && matchesProjectToolAlias(arg) {
			toolAlias = arg
		} else {
			filePath = arg
		}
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

	if toolAlias != "" {
		stopProf, err := startProfiling(profCfg, stderr)
		if err != nil {
			fmt.Fprintf(stderr, "%v\n", err)
			return 1
		}
		defer stopProf()

		return runProjectTool(toolAlias, scriptArgs, stdout, stderr)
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
		mainPath := pkgmgr.PackageMainFile(pkgRoot)
		if info, statErr := os.Stat(mainPath); statErr != nil || info.IsDir() {
			fmt.Fprintf(stderr, "package %q in %s has no root %s entrypoint.\n", manifest.Name, pkgRoot, pkgmgr.MainFile)
			return 2
		}
		filePath = mainPath
	}

	stopProf, err := startProfiling(profCfg, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return 1
	}
	defer stopProf()

	return RunFile(filePath, scriptArgs, stdout, stderr)
}

func looksLikeExplicitFilePath(arg string) bool {
	return strings.HasSuffix(arg, ".sr") ||
		strings.ContainsRune(arg, '/') ||
		strings.ContainsRune(arg, os.PathSeparator) ||
		strings.HasPrefix(arg, ".")
}

func looksLikeExplicitFile(arg string) bool {
	if looksLikeExplicitFilePath(arg) {
		return true
	}
	info, err := os.Stat(arg)
	return err == nil && !info.IsDir()
}

func matchesProjectToolAlias(alias string) bool {
	pkgRoot, err := pkgmgr.FindPackageRoot("")
	if err != nil || pkgRoot == "" {
		return false
	}
	manifest, err := pkgmgr.LoadManifest(pkgRoot)
	if err != nil {
		return false
	}
	if alias == manifest.Name {
		return true
	}
	_, _, found := manifest.FindDep(alias, true)
	return found
}

func runProjectTool(alias string, scriptArgs []string, stdout, stderr io.Writer) int {
	pkgRoot, err := pkgmgr.FindPackageRoot("")
	if err != nil {
		fmt.Fprintf(stderr, "cannot locate %s: %v\n", pkgmgr.ManifestFile, err)
		return 1
	}
	if pkgRoot == "" {
		fmt.Fprintf(stderr, "cannot run package %q: no %s found\n", alias, pkgmgr.ManifestFile)
		return 1
	}
	manifest, err := pkgmgr.LoadManifest(pkgRoot)
	if err != nil {
		fmt.Fprintf(stderr, "invalid %s: %v\n", pkgmgr.ManifestFile, err)
		return 1
	}
	pkgGraph, _, err := evaluator.LoadProjectGraph(pkgRoot, true)
	if err != nil {
		writeLine(stderr, err.Error())
		return 1
	}

	var targetPkg *pkgmgr.ResolvedPackage
	if alias == manifest.Name {
		targetPkg = pkgGraph.Root
	} else if canon, ok := pkgGraph.Root.AliasToCanonical[alias]; ok {
		targetPkg = pkgGraph.Packages[canon]
	}
	if targetPkg == nil || targetPkg.Dir == "" {
		fmt.Fprintf(stderr, "package %q not found in %s\n", alias, pkgmgr.ManifestFile)
		return 1
	}

	mainPath := pkgmgr.PackageMainFile(targetPkg.Dir)
	if info, statErr := os.Stat(mainPath); statErr != nil || info.IsDir() {
		fmt.Fprintf(stderr, "package %q (%s) has no root %s entrypoint.\n", alias, targetPkg.CanonicalPath, pkgmgr.MainFile)
		return 2
	}
	content, err := os.ReadFile(mainPath)
	if err != nil {
		fmt.Fprintf(stderr, "cannot read file %s: %v\n", mainPath, err)
		return 1
	}

	scriptDir, err := os.Getwd()
	if err != nil || scriptDir == "" {
		scriptDir = pkgRoot
	}
	return runSourceWithContext(string(content), scriptDir, pkgGraph, targetPkg.CanonicalPath, scriptArgs, stdout, stderr)
}

// RunFile loads, typechecks, and executes filePath in an isolated environment with
// scriptArgs, stdout, stderr, and the project's offline PackageGraph wired into
// evaluator.ProcessContext. Dev files outside src/ (other than root main.sr) and
// *_test.sr files automatically receive dev_deps from the nearest pkg.xdn.
func RunFile(filePath string, scriptArgs []string, stdout, stderr io.Writer) int {
	content, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Fprintf(stderr, "cannot read file %s: %v\n", filePath, err)
		return 1
	}
	scriptDir := resolveScriptDir(filePath)
	includeDev := false
	if pkgRoot, err := pkgmgr.FindPackageRoot(scriptDir); err == nil && pkgRoot != "" {
		includeDev = pkgmgr.IsDevScopeFile(filePath, pkgRoot)
	}
	pkgGraph, _, err := evaluator.LoadProjectGraph(scriptDir, includeDev)
	if err != nil {
		writeLine(stderr, err.Error())
		return 1
	}
	return runSourceWithContext(string(content), scriptDir, pkgGraph, "", scriptArgs, stdout, stderr)
}

// RunInstalledApp loads, verifies strictly offline, and executes an installed
// Sero application bundle stored at appDir with scriptArgs passed via core/os.args.
// When cwd lies inside a pkg.xdn project that includes the same canonical package
// (in deps, dev_deps, or as the root package), execution delegates to the project's
// pinned version and PackageGraph (including dev_deps).
func RunInstalledApp(appDir string, scriptArgs []string, stdout, stderr io.Writer) int {
	if mainFile, pkgGraph, scriptDir, toolPkg, delegated, err := tryDelegateInstalledApp(appDir); delegated {
		if err != nil {
			writeLine(stderr, err.Error())
			return 1
		}
		content, readErr := os.ReadFile(mainFile)
		if readErr != nil {
			fmt.Fprintf(stderr, "cannot read file %s: %v\n", mainFile, readErr)
			return 1
		}
		return runSourceWithContext(string(content), scriptDir, pkgGraph, toolPkg, scriptArgs, stdout, stderr)
	}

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
	return runSourceWithContext(string(content), resolveScriptDir(mainFile), pkgGraph, "", scriptArgs, stdout, stderr)
}

func tryDelegateInstalledApp(appDir string) (mainFile string, pkgGraph *pkgmgr.PackageGraph, scriptDir string, toolPkg string, delegated bool, err error) {
	app, loadErr := pkgmgr.LoadAppManifest(appDir)
	if loadErr != nil || app == nil || app.CanonicalPath == "" {
		return "", nil, "", "", false, nil
	}
	wd, wdErr := os.Getwd()
	if wdErr != nil || wd == "" {
		return "", nil, "", "", false, nil
	}
	pkgRoot, rootErr := pkgmgr.FindPackageRoot(wd)
	if rootErr != nil || pkgRoot == "" {
		return "", nil, "", "", false, nil
	}
	manifest, manErr := pkgmgr.LoadManifest(pkgRoot)
	if manErr != nil || !manifestReferencesCanonical(manifest, pkgRoot, app.CanonicalPath) {
		return "", nil, "", "", false, nil
	}
	graph, _, graphErr := evaluator.LoadProjectGraph(pkgRoot, true)
	if graphErr != nil {
		return "", nil, "", "", true, graphErr
	}
	pkg, ok := graph.Packages[app.CanonicalPath]
	if !ok || pkg == nil || pkg.Dir == "" {
		return "", nil, "", "", false, nil
	}
	candMain := pkgmgr.PackageMainFile(pkg.Dir)
	if info, statErr := os.Stat(candMain); statErr != nil || info.IsDir() {
		return "", nil, "", "", false, nil
	}
	return candMain, graph, wd, pkg.CanonicalPath, true, nil
}

func manifestReferencesCanonical(m *pkgmgr.Manifest, pkgRoot, targetCanon string) bool {
	if m == nil || targetCanon == "" {
		return false
	}
	if m.CanonicalID() == targetCanon {
		return true
	}
	checkSpec := func(d pkgmgr.DepSpec) bool {
		switch d.Kind {
		case pkgmgr.DepGitVersion, pkgmgr.DepGitRev:
			if canon, err := pkgmgr.CanonicalPackagePath(d.Git); err == nil && canon == targetCanon {
				return true
			}
		case pkgmgr.DepPath:
			depDir := d.Path
			if !filepath.IsAbs(depDir) {
				depDir = filepath.Join(pkgRoot, filepath.FromSlash(depDir))
			}
			if depMan, err := pkgmgr.LoadManifest(depDir); err == nil && depMan.CanonicalID() == targetCanon {
				return true
			}
		}
		return false
	}
	for _, d := range m.Deps {
		if checkSpec(d) {
			return true
		}
	}
	for _, d := range m.DevDeps {
		if checkSpec(d) {
			return true
		}
	}
	for _, r := range m.Replace {
		if !r.KeyIsAlias {
			if canon, err := pkgmgr.CanonicalPackagePath(r.Key); err == nil && canon == targetCanon {
				return true
			}
		}
		if checkSpec(r.Target) {
			return true
		}
	}
	return false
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
	return runSourceWithContext(source, scriptDir, pkgGraph, "", scriptArgs, stdout, stderr)
}

func runSourceWithContext(source, scriptDir string, pkgGraph *pkgmgr.PackageGraph, toolPkg string, scriptArgs []string, stdout, stderr io.Writer) int {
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
			ToolPkg:      toolPkg,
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
	fmt.Fprintln(w, "  sero run <alias> [args...]           Execute a pkg.xdn dependency's root main.sr")
	fmt.Fprintln(w, "  sero run [flags] <target> [args...]  Execute with profiling flags")
	fmt.Fprintln(w, "  sero run [-- args...]                Execute the root main.sr of the nearest pkg.xdn")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Flags (must appear before <file.sr>, <alias>, or --):")
	fmt.Fprintln(w, "  --cpuprofile <file>   Write CPU profile to file")
	fmt.Fprintln(w, "  --memprofile <file>   Write memory heap profile to file")
	fmt.Fprintln(w, "  --pprof-addr <addr>   Serve live net/http/pprof on addr (e.g. 127.0.0.1:6060)")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "All arguments after <file.sr>, <alias>, or -- are passed verbatim to the script via core/os.args.")
}
