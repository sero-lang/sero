package repl

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/evaluator"
	"github.com/sero-lang/lm/parser"
	"golang.org/x/term"
)

// Session holds the state of an interactive lm REPL session.
type Session struct {
	Env      *ast.Environment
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

func countCodeLines(code string) int {
	return strings.Count(code, "\n") + 1
}

// NewSession initializes an lm REPL environment pre-loaded with core macros,
// core types, exec types, builtins, and top-level redefinition enabled.
func NewSession() (*Session, error) {
	coreMod, err := evaluator.LoadModule("core")
	if err != nil {
		return nil, fmt.Errorf("unable to load core module: %w", err)
	}

	typesModule, err := evaluator.LoadModule("core/types")
	if err != nil {
		return nil, fmt.Errorf("unable to load core/types module: %w", err)
	}

	env := ast.NewEnvironment()
	if cond, ok := coreMod.Exports["cond"]; ok {
		env.Set("cond", cond)
	}
	if dollar, ok := coreMod.Exports["$"]; ok {
		env.Set("$", dollar)
	}
	if maybe, ok := coreMod.Exports["Maybe"]; ok {
		env.Set("Maybe", maybe)
	}
	if result, ok := coreMod.Exports["Result"]; ok {
		env.Set("Result", result)
	}
	execTypes := []string{"ExecConfig", "ExecResult", "StdOut", "StdErr", "ExitCode", "ExecErr"}
	for _, typeName := range execTypes {
		if t, ok := typesModule.Exports[typeName]; ok {
			env.Set(typeName, t)
		}
	}
	if _, err := evaluator.LoadBuiltins(env); err != nil {
		return nil, fmt.Errorf("failed to load builtins: %w", err)
	}

	return &Session{Env: env, nextLine: 1}, nil
}

func printParserError(out io.Writer, errs []*parser.ParserError) {
	for _, err := range errs {
		io.WriteString(out, err.String())
	}
}

// EvalInput parses and evaluates a single- or multi-line lm snippet in the session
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
			fmt.Fprintf(out, "Runtime panic: %v\n", r)
		}
	}()

	p := parser.NewParserWithStartLine(code, startLine)
	p.Parse()
	if len(p.Errors) != 0 {
		printParserError(out, p.Errors)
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
	session, err := NewSession()
	if err != nil {
		log.Fatal(err)
	}

	if !term.IsTerminal(int(os.Stdin.Fd())) {
		runNonTTY(session, os.Stdin, os.Stdout)
		return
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
