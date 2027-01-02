package testrunner

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/pprof"
	"strings"
	"time"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/evaluator"
	"github.com/sero-lang/sero/parser"
	"github.com/sero-lang/sero/pkgmgr"
)

const testingModuleName = "core/testing"

// Options controls test filtering and reporting behavior.
type Options struct {
	Verbose    bool
	RunPattern string
}

// Failure records a single failed assertion (or runtime error) within a test case.
type Failure struct {
	Message string
	Line    int
	Col     int
}

// CaseOutcome records the execution result of a single leaf TestCase.
type CaseOutcome struct {
	Name     string
	Line     int
	Col      int
	Failures []Failure
	Panic    string
	Duration time.Duration
}

// Passed reports whether the test case finished without failures or panics.
func (c CaseOutcome) Passed() bool {
	return len(c.Failures) == 0 && c.Panic == ""
}

// FileReport aggregates the outcomes for a single *_test.sr file.
type FileReport struct {
	Path        string
	Error       string
	Cases       []CaseOutcome
	Duration    time.Duration
	SourceLines []string
}

// PassedCount returns the number of passing leaf cases in this file.
func (r FileReport) PassedCount() int {
	n := 0
	for _, c := range r.Cases {
		if c.Passed() {
			n++
		}
	}
	return n
}

// FailedCount returns the number of failing or panicking leaf cases in this file.
func (r FileReport) FailedCount() int {
	n := 0
	for _, c := range r.Cases {
		if !c.Passed() {
			n++
		}
	}
	return n
}

// Passed reports whether the file loaded cleanly and every executed case passed.
func (r FileReport) Passed() bool {
	return r.Error == "" && r.FailedCount() == 0
}

// RunCLI implements the `sero test` CLI subcommand and returns the process exit code.
func RunCLI(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var opts Options
	var cpuProfile string
	var memProfile string
	fs.BoolVar(&opts.Verbose, "v", false, "verbose output: log every test case as it runs")
	fs.StringVar(&opts.RunPattern, "run", "", "run only tests whose full name matches the regular expression")
	fs.StringVar(&cpuProfile, "cpuprofile", "", "write CPU profile to file")
	fs.StringVar(&memProfile, "memprofile", "", "write memory heap profile to file")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: sero test [-v] [-run regexp] [-cpuprofile file] [-memprofile file] [paths...]")
		fmt.Fprintln(stderr, "")
		fmt.Fprintln(stderr, "Discover and run self-hosted sero test files (*_test.sr).")
		fmt.Fprintln(stderr, "Paths accept directories (core), recursive patterns (./..., core/...), or files.")
		fmt.Fprintln(stderr, "")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	var filter *regexp.Regexp
	if opts.RunPattern != "" {
		compiled, err := regexp.Compile(opts.RunPattern)
		if err != nil {
			fmt.Fprintf(stderr, "invalid -run regexp %q: %v\n", opts.RunPattern, err)
			return 2
		}
		filter = compiled
	}

	if cpuProfile != "" {
		f, err := os.Create(cpuProfile)
		if err != nil {
			fmt.Fprintf(stderr, "cannot create CPU profile %q: %v\n", cpuProfile, err)
			return 1
		}
		if err := pprof.StartCPUProfile(f); err != nil {
			_ = f.Close()
			fmt.Fprintf(stderr, "cannot start CPU profile: %v\n", err)
			return 1
		}
		defer func() {
			pprof.StopCPUProfile()
			if err := f.Close(); err != nil {
				fmt.Fprintf(stderr, "error closing CPU profile %q: %v\n", cpuProfile, err)
			}
		}()
	}
	if memProfile != "" {
		defer func() {
			f, err := os.Create(memProfile)
			if err != nil {
				fmt.Fprintf(stderr, "cannot create memory profile %q: %v\n", memProfile, err)
				return
			}
			runtime.GC()
			if err := pprof.WriteHeapProfile(f); err != nil {
				fmt.Fprintf(stderr, "cannot write memory profile %q: %v\n", memProfile, err)
			}
			if err := f.Close(); err != nil {
				fmt.Fprintf(stderr, "error closing memory profile %q: %v\n", memProfile, err)
			}
		}()
	}

	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(stderr, "cannot determine working directory: %v\n", err)
		return 1
	}

	files, err := Discover(cwd, fs.Args())
	if err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return 1
	}
	if len(files) == 0 {
		fmt.Fprintln(stderr, "no *_test.sr files found")
		return 1
	}

	allPassed := true
	for _, file := range files {
		display := DisplayPath(cwd, file)
		report := runFileWithFilter(file, display, filter)
		WriteFileReport(stdout, report, opts.Verbose)
		if !report.Passed() {
			allPassed = false
		}
	}

	if !allPassed {
		return 1
	}
	return 0
}

// RunFiles discovers and runs all matching *_test.sr files relative to baseDir.
func RunFiles(baseDir string, patterns []string, opts Options) ([]FileReport, error) {
	var filter *regexp.Regexp
	if opts.RunPattern != "" {
		compiled, err := regexp.Compile(opts.RunPattern)
		if err != nil {
			return nil, fmt.Errorf("invalid -run regexp %q: %w", opts.RunPattern, err)
		}
		filter = compiled
	}

	files, err := Discover(baseDir, patterns)
	if err != nil {
		return nil, err
	}

	reports := make([]FileReport, 0, len(files))
	for _, file := range files {
		display := DisplayPath(baseDir, file)
		reports = append(reports, runFileWithFilter(file, display, filter))
	}
	return reports, nil
}

// RunFile executes a single *_test.sr file in an isolated module environment.
func RunFile(filePath string, opts Options) FileReport {
	var filter *regexp.Regexp
	if opts.RunPattern != "" {
		compiled, err := regexp.Compile(opts.RunPattern)
		if err != nil {
			return FileReport{
				Path:  filePath,
				Error: fmt.Sprintf("invalid -run regexp %q: %v", opts.RunPattern, err),
			}
		}
		filter = compiled
	}
	return runFileWithFilter(filePath, filePath, filter)
}

func runFileWithFilter(filePath, displayPath string, filter *regexp.Regexp) FileReport {
	start := time.Now()
	report := FileReport{Path: displayPath}

	content, err := os.ReadFile(filePath)
	if err != nil {
		report.Error = fmt.Sprintf("cannot read file: %v", err)
		report.Duration = time.Since(start)
		return report
	}
	report.SourceLines = splitSourceLines(string(content))

	scriptDir := resolveTestScriptDir(filePath)
	var pkgGraph *pkgmgr.PackageGraph
	if !isCoreStdlibDir(scriptDir) {
		var err error
		pkgGraph, _, err = evaluator.LoadProjectGraph(scriptDir, true)
		if err != nil {
			report.Error = err.Error()
			report.Duration = time.Since(start)
			return report
		}
	}

	evaluator.WithIsolatedModules(func() {
		ctx := evaluator.ProcessContext{
			ScriptDir:    scriptDir,
			PackageGraph: pkgGraph,
		}
		evaluator.WithProcessContext(ctx, func() {
			env := ast.NewEnvironment()
			if _, err := evaluator.LoadBuiltins(env); err != nil {
				report.Error = fmt.Sprintf("failed to load builtins: %v", err)
				return
			}
			if err := evaluator.LoadCorePrelude(env); err != nil {
				report.Error = fmt.Sprintf("failed to load core prelude: %v", err)
				return
			}

			p := parser.NewParser(string(content))
			p.Parse()
			if len(p.Errors) > 0 {
				var msgs []string
				for _, pe := range p.Errors {
					msgs = append(msgs, strings.TrimSpace(pe.String()))
				}
				report.Error = strings.Join(msgs, "\n")
				return
			}

			evaluated, evalErr, panicVal := evalFileSafely(p.Program, env)
			if panicVal != "" {
				report.Error = fmt.Sprintf("panic: %s", panicVal)
				return
			}
			if evalErr != nil {
				report.Error = strings.TrimSpace(evalErr.Error())
				return
			}

			testingMod, err := evaluator.LoadModule(testingModuleName)
			if err != nil {
				report.Error = fmt.Sprintf("failed to load %s module: %v", testingModuleName, err)
				return
			}
			testCaseDef := extractNominalDef(testingMod.Exports["TestCase"])
			suiteDef := extractNominalDef(testingMod.Exports["Suite"])
			checkDef := extractNominalDef(testingMod.Exports["Check"])
			failureDef := extractNominalDef(testingMod.Exports["Failure"])
			if testCaseDef == nil || suiteDef == nil || checkDef == nil || failureDef == nil {
				report.Error = fmt.Sprintf("%s module is missing expected TestCase, Suite, Check, or Failure definitions", testingModuleName)
				return
			}

			if err := walkTestNode(evaluated, "", env, testCaseDef, suiteDef, checkDef, failureDef, filter, &report.Cases); err != nil {
				report.Error = err.Error()
				return
			}
		})
	})

	report.Duration = time.Since(start)
	return report
}

func resolveTestScriptDir(filePath string) string {
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		return filepath.Dir(filePath)
	}
	if resolved, err := filepath.EvalSymlinks(absPath); err == nil {
		return filepath.Dir(resolved)
	}
	return filepath.Dir(absPath)
}

func evalFileSafely(program *ast.List, env *ast.Environment) (val ast.Node, err error, panicMsg string) {
	defer func() {
		if r := recover(); r != nil {
			if sig, ok := r.(evaluator.ExitSignal); ok {
				panicMsg = fmt.Sprintf("process exited with code %d", sig.Code)
				return
			}
			panicMsg = fmt.Sprintf("%v", r)
		}
	}()
	val, err = evaluator.Eval(program, env, nil)
	return val, err, ""
}

func extractNominalDef(node ast.Node) *ast.NominalDef {
	switch n := node.(type) {
	case *ast.NominalDef:
		return n
	case *ast.NominalType:
		return n.Def
	default:
		return nil
	}
}

func walkTestNode(
	node ast.Node,
	prefix string,
	env *ast.Environment,
	testCaseDef, suiteDef, checkDef, failureDef *ast.NominalDef,
	filter *regexp.Regexp,
	out *[]CaseOutcome,
) error {
	nv, ok := node.(*ast.NominalValue)
	if !ok {
		return fmt.Errorf("expected file to evaluate to a %s Test (describe or test), got %s", testingModuleName, ast.DescribeValueType(node))
	}

	switch nv.Def {
	case testCaseDef:
		s, ok := nv.Value.(*ast.Struct)
		if !ok {
			return fmt.Errorf("malformed TestCase value: expected struct")
		}
		name, nameNode, err := structStringFieldWithNode(s, ":name")
		if err != nil {
			return fmt.Errorf("malformed TestCase: %w", err)
		}
		runField, exists := s.Entries[":run"]
		if !exists || runField == nil {
			return fmt.Errorf("malformed TestCase %q: missing :run field", name)
		}
		fullName := joinTestPath(prefix, name)
		if filter != nil && !filter.MatchString(fullName) {
			return nil
		}
		var caseLine, caseCol int
		if tok := nameNode.GetToken(); tok != nil {
			caseLine, caseCol = tok.Line, tok.Col
		}
		*out = append(*out, runSingleCase(fullName, caseLine, caseCol, runField.Value, env, checkDef, failureDef))
		return nil

	case suiteDef:
		s, ok := nv.Value.(*ast.Struct)
		if !ok {
			return fmt.Errorf("malformed Suite value: expected struct")
		}
		name, _, err := structStringFieldWithNode(s, ":name")
		if err != nil {
			return fmt.Errorf("malformed Suite: %w", err)
		}
		itemsField, exists := s.Entries[":items"]
		if !exists || itemsField == nil {
			return fmt.Errorf("malformed Suite %q: missing :items field", name)
		}
		items, ok := itemsField.Value.(*ast.List)
		if !ok {
			return fmt.Errorf("malformed Suite %q: :items must be a List", name)
		}
		nextPrefix := joinTestPath(prefix, name)
		for _, child := range items.Value {
			if err := walkTestNode(child, nextPrefix, env, testCaseDef, suiteDef, checkDef, failureDef, filter, out); err != nil {
				return err
			}
		}
		return nil

	default:
		return fmt.Errorf("expected file to evaluate to a %s Test (describe or test), got %s", testingModuleName, ast.DescribeValueType(node))
	}
}

func runSingleCase(name string, caseLine, caseCol int, runFn ast.Node, env *ast.Environment, checkDef, failureDef *ast.NominalDef) (outcome CaseOutcome) {
	start := time.Now()
	outcome.Name = name
	outcome.Line = caseLine
	outcome.Col = caseCol
	defer func() {
		if r := recover(); r != nil {
			if sig, ok := r.(evaluator.ExitSignal); ok {
				outcome.Panic = fmt.Sprintf("process exited with code %d", sig.Code)
			} else {
				outcome.Panic = fmt.Sprintf("%v", r)
			}
		}
		outcome.Duration = time.Since(start)
	}()

	res, err := evaluator.Apply(runFn, &ast.List{Type: ast.AListType}, env, nil)
	if err != nil {
		f := Failure{Message: strings.TrimSpace(err.Error())}
		var evalErr *evaluator.EvalError
		if errors.As(err, &evalErr) && evalErr.Token != nil && evalErr.Token.Line > 0 {
			f.Line = evalErr.Token.Line
			f.Col = evalErr.Token.Col
		}
		outcome.Failures = []Failure{f}
		return outcome
	}

	failures, err := extractCheckFailures(res, checkDef, failureDef)
	if err != nil {
		outcome.Failures = []Failure{{Message: err.Error()}}
		return outcome
	}
	outcome.Failures = failures
	return outcome
}

func extractCheckFailures(node ast.Node, checkDef, failureDef *ast.NominalDef) ([]Failure, error) {
	nv, ok := node.(*ast.NominalValue)
	if !ok || nv.Def != checkDef {
		return nil, fmt.Errorf("test case did not return a %s Check (got %s)", testingModuleName, ast.DescribeValueType(node))
	}
	list, ok := nv.Value.(*ast.List)
	if !ok {
		return nil, fmt.Errorf("malformed Check value: expected List of failures")
	}
	if len(list.Value) == 0 {
		return nil, nil
	}
	failures := make([]Failure, 0, len(list.Value))
	for _, elem := range list.Value {
		if fnv, isNV := elem.(*ast.NominalValue); isNV && fnv.Def == failureDef {
			if s, isStruct := fnv.Value.(*ast.Struct); isStruct {
				msg, _, err := structStringFieldWithNode(s, ":msg")
				if err != nil {
					return nil, fmt.Errorf("malformed Failure: %w", err)
				}
				line, err := structIntField(s, ":line")
				if err != nil {
					return nil, fmt.Errorf("malformed Failure: %w", err)
				}
				col, err := structIntField(s, ":col")
				if err != nil {
					return nil, fmt.Errorf("malformed Failure: %w", err)
				}
				failures = append(failures, Failure{Message: msg, Line: line, Col: col})
				continue
			}
		}
		if s, isStr := elem.(*ast.String); isStr {
			failures = append(failures, Failure{Message: s.Value})
		} else {
			failures = append(failures, Failure{Message: elem.String()})
		}
	}
	return failures, nil
}

func structStringFieldWithNode(s *ast.Struct, key string) (string, *ast.String, error) {
	field, ok := s.Entries[key]
	if !ok || field == nil {
		return "", nil, fmt.Errorf("missing %s field", key)
	}
	strVal, ok := field.Value.(*ast.String)
	if !ok {
		return "", nil, fmt.Errorf("field %s must be Str, got %s", key, ast.DescribeValueType(field.Value))
	}
	return strVal.Value, strVal, nil
}

func structIntField(s *ast.Struct, key string) (int, error) {
	field, ok := s.Entries[key]
	if !ok || field == nil {
		return 0, fmt.Errorf("missing %s field", key)
	}
	numVal, ok := field.Value.(*ast.Number)
	if !ok {
		return 0, fmt.Errorf("field %s must be Int, got %s", key, ast.DescribeValueType(field.Value))
	}
	return int(numVal.Value), nil
}

func splitSourceLines(src string) []string {
	normalized := strings.ReplaceAll(src, "\r\n", "\n")
	normalized = strings.TrimSuffix(normalized, "\n")
	if normalized == "" {
		return nil
	}
	return strings.Split(normalized, "\n")
}

func joinTestPath(prefix, name string) string {
	if prefix == "" {
		return name
	}
	if name == "" {
		return prefix
	}
	return prefix + "/" + name
}

// isCoreStdlibDir reports whether dir lies inside Sero's embedded core/ stdlib
// directory (identified by core/embed.go) so core/*_test.sr runs stay strictly
// offline even if the parent repo has a pkg.xdn with dev_deps.
func isCoreStdlibDir(dir string) bool {
	coreDir, err := pkgmgr.FindCoreDiskDir(dir)
	if err != nil || coreDir == "" {
		return false
	}
	return pkgmgr.IsPathWithinDir(dir, coreDir)
}
