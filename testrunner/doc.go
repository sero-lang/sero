// Package testrunner discovers and executes self-hosted sero test suites (*_test.sr)
// built with the core/testing module, powering the `sero test` CLI subcommand.
//
// Each discovered *_test.sr file runs in an isolated module registry
// (evaluator.WithIsolatedModules) through the full 3-phase sero pipeline. The file
// must evaluate to a core/testing Test (TestCase or Suite); testrunner walks the
// tree, filters cases with optional -run regexes, invokes each leaf :run thunk
// with per-case panic recovery, and renders Go-test-style PASS/FAIL output.
//
// File map:
//
//	discover.go    Discover: resolve Go-style path patterns (default ./..., dir, dir/..., file.sr)
//	runner.go      Options, Failure, CaseOutcome, FileReport, RunFile, RunFiles, RunCLI
//	format.go      Go-test-style summary, verbose (-v), failure locations, and source snippets
//	runner_test.go Go unit tests for discovery, execution, filtering, errors, and panic isolation
package testrunner
