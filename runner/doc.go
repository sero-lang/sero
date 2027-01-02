// Package runner executes standalone sero source files (`sero run <file.sr> [args...]`).
//
// RunCLI stops flag parsing at the first positional `<file.sr>` argument so all
// trailing flags and arguments (including `--help` and `--`) are passed verbatim
// to the script via evaluator.ProcessContext (`core/os.args`).
//
// Scripts receive the universal `core` prelude (cond, ->, ->>, and, or, derive,
// format, try, Empty) plus explicit `import` declarations for submodules, do not
// auto-print their final expression value, write diagnostics to stderr on
// parse/type/runtime errors (exit code 1), and honor `core/os.exit` cleanly via
// evaluator.ExitSignal.
//
// File map:
//
//	doc.go                      package overview
//	profile.go                  --cpuprofile, --memprofile, and --pprof-addr runtime/pprof wiring
//	runner.go                   RunCLI, RunFile, RunInstalledApp (with pkg.xdn delegation), RunSource, project dep tool runner, root main.sr entrypoint, usage output
//	runner_test.go              unit tests and end-to-end mini defcmd macro integration test
//	module_resolution_test.go   script-dir, symlink, cwd, and embedded core/ module resolution tests
//	package_runner_test.go      root main.sr entrypoint, src/ dev_deps isolation, root dev scripts, sero run <alias>, and installed-app delegation tests
package runner
