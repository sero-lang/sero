package repl

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/evaluator"
	"github.com/sero-lang/sero/parser"
	"github.com/sero-lang/sero/pkgmgr"
	"golang.org/x/term"
)

// Session holds the state of an interactive sero REPL session.
type Session struct {
	Env      *ast.Environment
	PkgGraph *pkgmgr.PackageGraph
	WorkDir  string
	nextLine int
}

// NextLine returns the 1-based line number for the next REPL input line.
func (s *Session) NextLine() int {
	if s.nextLine < 1 {
		return 1
	}
	return s.nextLine
}

// AdvanceLines advances the cumulative REPL line counter by n lines (when n > 0).
func (s *Session) AdvanceLines(n int) {
	if n <= 0 {
		return
	}
	if s.nextLine < 1 {
		s.nextLine = 1
	}
	s.nextLine += n
}

// PackageName returns the active pkg.xdn canonical package path, or "" if the
// session was started outside a package.
func (s *Session) PackageName() string {
	if s == nil || s.PkgGraph == nil || s.PkgGraph.Root == nil {
		return ""
	}
	return s.PkgGraph.Root.CanonicalPath
}

func countCodeLines(code string) int {
	return strings.Count(code, "\n") + 1
}

// NewSession initializes a sero REPL environment pre-loaded with core macros,
// core types, builtins, top-level redefinition, and the active project's offline
// package graph (including dev_deps when inside a pkg.xdn project).
func NewSession() (*Session, error) {
	wd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("cannot determine working directory: %w", err)
	}
	pkgGraph, _, err := evaluator.LoadProjectGraph(wd, true)
	if err != nil {
		return nil, err
	}

	coreMod, err := evaluator.LoadModule("core")
	if err != nil {
		return nil, fmt.Errorf("unable to load core module: %w", err)
	}

	env := ast.NewEnvironment()
	if _, err := evaluator.LoadBuiltins(env); err != nil {
		return nil, fmt.Errorf("failed to load builtins: %w", err)
	}
	evaluator.ImportCoreModulePresets(env, coreMod, evaluator.CorePreludeNames)

	return &Session{Env: env, PkgGraph: pkgGraph, WorkDir: wd, nextLine: 1}, nil
}

func printParserError(out io.Writer, errs []*parser.ParserError) {
	for _, err := range errs {
		io.WriteString(out, err.String())
	}
}

// EvalInput parses and evaluates a single- or multi-line sero snippet in the session
// starting at s.NextLine(), writing formatted output or diagnostics to out.
// Panics are recovered cleanly so interactive sessions never crash.
func (s *Session) EvalInput(code string, out io.Writer) {
	s.EvalInputAt(code, s.NextLine(), out)
}

// EvalInputAt parses and evaluates code with 1-based line numbering starting at startLine,
// advancing the session's cumulative line counter past the submitted lines even on error.
func (s *Session) EvalInputAt(code string, startLine int, out io.Writer) {
	if strings.TrimSpace(code) == "" {
		return
	}
	if startLine < 1 {
		startLine = 1
	}
	if next := startLine + countCodeLines(code); next > s.nextLine {
		s.nextLine = next
	}

	defer func() {
		if r := recover(); r != nil {
			if sig, ok := r.(evaluator.ExitSignal); ok {
				fmt.Fprintf(out, "Process exited with code %d\n", sig.Code)
				return
			}
			fmt.Fprintf(out, "Runtime panic: %v\n", r)
		}
	}()

	p := parser.NewParserWithStartLine(code, startLine)
	p.Parse()
	if len(p.Errors) != 0 {
		printParserError(out, p.Errors)
		return
	}
	// Comment-only input parses to an empty `(do)`; there is nothing to evaluate or print.
	if len(p.Program.Value) <= 1 {
		return
	}

	// Evaluate inside an isolated staged child frame so core evaluator/typechecker stay strict
	// and REPL definitions never mutate core.Exports.
	evaluated, staticType, err := s.evalStaged(p.Program)
	if err != nil {
		msg := err.Error()
		io.WriteString(out, msg)
		if !strings.HasSuffix(msg, "\n") {
			io.WriteString(out, "\n")
		}
		return
	}

	io.WriteString(out, FormatResult(evaluated, staticType))
	io.WriteString(out, "\n")
}

// runNonTTY reads single- and multi-line expressions from a non-interactive reader (e.g. pipe).
func runNonTTY(session *Session, in io.Reader, out io.Writer) {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var buf [][]rune
	inputLine := 0
	blockStartLine := 0
	for scanner.Scan() {
		inputLine++
		line := []rune(scanner.Text())
		if len(buf) == 0 && isBlankLine(line) {
			continue
		}
		if len(buf) == 0 {
			blockStartLine = inputLine
		}
		buf = append(buf, line)
		lastRow := len(buf) - 1
		if ShouldSubmit(buf, lastRow, len(line)) {
			code := trimLines(buf)
			buf = nil
			session.EvalInputAt(code, blockStartLine, out)
		}
	}
	if len(buf) > 0 {
		code := trimLines(buf)
		session.EvalInputAt(code, blockStartLine, out)
	}
}

func trimLines(lines [][]rune) string {
	end := len(lines)
	for end > 0 && isBlankLine(lines[end-1]) {
		end--
	}
	parts := make([]string, end)
	for i := 0; i < end; i++ {
		parts[i] = string(lines[i])
	}
	return strings.Join(parts, "\n")
}

func Start() {
	StartWithVersion("dev")
}

// StartWithVersion launches the REPL, printing a startup banner with version
// when running in an interactive TTY (skipped for piped/non-TTY stdin/stdout).
func StartWithVersion(version string) {
	session, err := NewSession()
	if err != nil {
		log.Fatal(err)
	}

	if !term.IsTerminal(int(os.Stdin.Fd())) {
		runNonTTY(session, os.Stdin, os.Stdout)
		return
	}

	if term.IsTerminal(int(os.Stdout.Fd())) {
		_, _ = io.WriteString(os.Stdout, FormatBanner(version, session.PackageName()))
	}

	history := NewHistory(DefaultHistoryPath())
	editor := NewEditor(os.Stdin, os.Stdout, history)

	for {
		code, drawnLines, err := editor.ReadExpression(session.NextLine())
		if err != nil {
			if errors.Is(err, ErrInterrupted) {
				session.AdvanceLines(drawnLines)
				continue
			}
			return
		}
		if strings.TrimSpace(code) == "" {
			session.AdvanceLines(drawnLines)
			continue
		}
		history.Add(code)
		session.EvalInput(code, os.Stdout)
	}
}
