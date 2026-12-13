package repl

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/sero-lang/sero/lexer"
)

const (
	IndentWidth = lexer.IndentWidth
)

// Renderer draws a multi-line Buffer onto an ANSI/VT100 terminal with
// flicker-free atomic writes and aligned [line] prompts.
type Renderer struct {
	out           io.Writer
	termWidthFn   func() int
	startLine     int
	prevCursorRow int
	rendered      bool
}

// NewRenderer constructs a Renderer writing to out starting at 1-based startLine.
// termWidthFn returns the current terminal width in columns (falls back to 80 if <= 0).
func NewRenderer(out io.Writer, termWidthFn func() int, startLine int) *Renderer {
	if startLine < 1 {
		startLine = 1
	}
	return &Renderer{
		out:         out,
		termWidthFn: termWidthFn,
		startLine:   startLine,
	}
}

func (r *Renderer) termWidth() int {
	if r.termWidthFn != nil {
		if w := r.termWidthFn(); w > 0 {
			return w
		}
	}
	return 80
}

func formatLinePrompt(lineNum, maxLineNum int) string {
	if lineNum < 1 {
		lineNum = 1
	}
	if maxLineNum < lineNum {
		maxLineNum = lineNum
	}
	width := len(strconv.Itoa(maxLineNum))
	return fmt.Sprintf("[%*d] ", width, lineNum)
}

func visualWidth(runes []rune) int {
	w := 0
	for _, ch := range runes {
		if ch == '\t' {
			w += IndentWidth
		} else {
			w++
		}
	}
	return w
}

func expandTabs(runes []rune) string {
	var sb strings.Builder
	sb.Grow(len(runes))
	for _, ch := range runes {
		if ch == '\t' {
			sb.WriteString(strings.Repeat(" ", IndentWidth))
		} else {
			sb.WriteRune(ch)
		}
	}
	return sb.String()
}

func wrappedRows(totalWidth, termWidth int) int {
	if termWidth <= 0 || totalWidth <= 0 {
		return 1
	}
	return (totalWidth-1)/termWidth + 1
}

// Render redraws the entire multi-line buffer and positions the terminal cursor at (buf.Row(), buf.Col()).
func (r *Renderer) Render(buf *Buffer) {
	termWidth := r.termWidth()
	lines := buf.Lines()

	var frame bytes.Buffer
	// Hide cursor during redraw to eliminate flicker.
	frame.WriteString("\x1b[?25l")
	// Move back to the first visual row of the current prompt block.
	if r.rendered && r.prevCursorRow > 0 {
		fmt.Fprintf(&frame, "\x1b[%dA", r.prevCursorRow)
	}
	frame.WriteString("\r\x1b[J")

	startLine := r.startLine
	if startLine < 1 {
		startLine = 1
	}
	maxLine := startLine + len(lines) - 1
	if maxLine < startLine {
		maxLine = startLine
	}

	totalVisRows := 0
	targetVisRow := 0
	targetVisCol := 0

	for i, line := range lines {
		prompt := formatLinePrompt(startLine+i, maxLine)
		promptW := len(prompt)
		lineW := promptW + visualWidth(line)
		lineRows := wrappedRows(lineW, termWidth)

		if i == buf.Row() {
			cursorW := promptW + visualWidth(line[:buf.Col()])
			rowOff := cursorW / termWidth
			colOff := cursorW % termWidth
			if rowOff >= lineRows {
				rowOff = lineRows - 1
				colOff = termWidth - 1
			}
			targetVisRow = totalVisRows + rowOff
			targetVisCol = colOff
		}

		frame.WriteString(prompt)
		frame.WriteString(expandTabs(line))
		if i < len(lines)-1 {
			frame.WriteString("\r\n")
		}
		totalVisRows += lineRows
	}

	// Move cursor from the bottom visual row up to targetVisRow and across to targetVisCol.
	bottomVisRow := totalVisRows - 1
	if up := bottomVisRow - targetVisRow; up > 0 {
		fmt.Fprintf(&frame, "\x1b[%dA", up)
	}
	frame.WriteByte('\r')
	if targetVisCol > 0 {
		fmt.Fprintf(&frame, "\x1b[%dC", targetVisCol)
	}
	frame.WriteString("\x1b[?25h")

	_, _ = r.out.Write(frame.Bytes())
	r.prevCursorRow = targetVisRow
	r.rendered = true
}

// Finish redraws the buffer cleanly with the cursor parked at the end of the last line
// and emits a trailing CRLF so output starts on the line below the submitted block.
func (r *Renderer) Finish(buf *Buffer) {
	lines := buf.Lines()
	if len(lines) > 0 {
		buf.row = len(lines) - 1
		buf.col = len(lines[buf.row])
	}
	r.Render(buf)
	_, _ = r.out.Write([]byte("\r\n"))
	r.prevCursorRow = 0
	r.rendered = false
}

// Cancel prints ^C below the current input block and resets renderer state.
func (r *Renderer) Cancel(buf *Buffer) {
	lines := buf.Lines()
	if len(lines) > 0 {
		buf.row = len(lines) - 1
		buf.col = len(lines[buf.row])
	}
	r.Render(buf)
	_, _ = r.out.Write([]byte("^C\r\n"))
	r.prevCursorRow = 0
	r.rendered = false
}
