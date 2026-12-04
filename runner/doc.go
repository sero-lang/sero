// Package runner executes standalone lm source files (`lm run <file.x> [args...]`).
//
// RunCLI stops flag parsing at the first positional `<file.x>` argument so all
// trailing flags and arguments (including `--help` and `--`) are passed verbatim
// to the script via evaluator.ProcessContext (`core/os.args`).
//
// Scripts use explicit `import` declarations (consistent with modules and `lm test`),
// do not auto-print their final expression value, write diagnostics to stderr on
// parse/type/runtime errors (exit code 1), and honor `core/os.exit` cleanly via
// evaluator.ExitSignal.
//
// File map:
//
//	doc.go                      package overview
//	runner.go                   RunCLI, RunFile, symlink-aware script-dir resolution, usage output
//	runner_test.go              unit tests and end-to-end mini defcmd macro integration test
//	module_resolution_test.go   script-dir, symlink, cwd, and embedded core/ module resolution tests
package runner
