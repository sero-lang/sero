package testrunner

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// WriteFileReport renders a FileReport in Go-test-style format.
// When verbose is true, every case is logged with === RUN and --- PASS/FAIL lines.
// Failing assertions and panics display file:line:col locations and a 3-line source
// snippet (1 line before, failing line with caret, 1 line after) when available.
func WriteFileReport(w io.Writer, report FileReport, verbose bool) {
	if report.Error != "" {
		fmt.Fprintf(w, "FAIL\t%s\t%s\n", report.Path, formatDuration(report.Duration))
		for _, line := range strings.Split(strings.TrimRight(report.Error, "\n"), "\n") {
			fmt.Fprintf(w, "    %s\n", line)
		}
		return
	}

	for _, c := range report.Cases {
		if verbose {
			fmt.Fprintf(w, "=== RUN   %s\n", c.Name)
		}
		if c.Passed() {
			if verbose {
				fmt.Fprintf(w, "--- PASS: %s (%s)\n", c.Name, formatDuration(c.Duration))
			}
			continue
		}
		fmt.Fprintf(w, "--- FAIL: %s (%s)\n", c.Name, formatDuration(c.Duration))
		if c.Panic != "" {
			fmt.Fprintf(w, "    %spanic: %s\n", formatLocation(report.Path, c.Line, c.Col), c.Panic)
			writeSnippet(w, report.SourceLines, c.Line, c.Col)
		}
		for _, f := range c.Failures {
			line, col := f.Line, f.Col
			if line <= 0 {
				line, col = c.Line, c.Col
			}
			fmt.Fprintf(w, "    %s%s\n", formatLocation(report.Path, line, col), f.Message)
			writeSnippet(w, report.SourceLines, line, col)
		}
	}

	passed := report.PassedCount()
	failed := report.FailedCount()
	if report.Passed() {
		fmt.Fprintf(w, "ok  \t%s\t%s\t(%d passed)\n", report.Path, formatDuration(report.Duration), passed)
		return
	}
	fmt.Fprintf(w, "FAIL\t%s\t%s\t(%d passed, %d failed)\n", report.Path, formatDuration(report.Duration), passed, failed)
}

func formatLocation(path string, line, col int) string {
	if line <= 0 {
		return ""
	}
	prefix := ""
	if path != "" {
		prefix = path + ":"
	}
	if col > 0 {
		return fmt.Sprintf("%s%d:%d: ", prefix, line, col)
	}
	return fmt.Sprintf("%s%d: ", prefix, line)
}

// writeSnippet renders 1 line before, the failing line (marked with '>'), a column
// caret line, and 1 line after the failing line, clamped to file bounds.
func writeSnippet(w io.Writer, sourceLines []string, line, col int) {
	if line < 1 || line > len(sourceLines) {
		return
	}
	startLine := line - 1
	if startLine < 1 {
		startLine = 1
	}
	endLine := line + 1
	if endLine > len(sourceLines) {
		endLine = len(sourceLines)
	}
	numWidth := len(strconv.Itoa(endLine))

	for ln := startLine; ln <= endLine; ln++ {
		text := sourceLines[ln-1]
		marker := "  "
		if ln == line {
			marker = "> "
		}
		fmt.Fprintf(w, "    %s%*d | %s\n", marker, numWidth, ln, text)
		if ln == line && col > 0 {
			caretPrefix := buildCaretPrefix(text, col)
			fmt.Fprintf(w, "      %*s | %s^\n", numWidth, "", caretPrefix)
		}
	}
}

func buildCaretPrefix(lineText string, col int) string {
	var b strings.Builder
	for i := 0; i < col-1; i++ {
		if i < len(lineText) && lineText[i] == '\t' {
			b.WriteByte('\t')
		} else {
			b.WriteByte(' ')
		}
	}
	return b.String()
}

func formatDuration(d time.Duration) string {
	return fmt.Sprintf("%.3fs", d.Seconds())
}
