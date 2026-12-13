package repl

import (
	"errors"
	"io"
	"os"

	"golang.org/x/term"
)

// ErrInterrupted is returned by Editor.ReadExpression when the user presses Ctrl+C.
var ErrInterrupted = errors.New("interrupted")

const (
	enableBracketedPaste  = "\x1b[?2004h"
	disableBracketedPaste = "\x1b[?2004l"
)

// Editor provides an interactive raw-terminal multi-line REPL editor with
// 4-space indentation, 2D arrow-key editing, and block-level history recall.
type Editor struct {
	in      *os.File
	out     io.Writer
	history *History
	buf     *Buffer
}

// NewEditor creates an interactive terminal Editor bound to in (a TTY *os.File) and out.
func NewEditor(in *os.File, out io.Writer, history *History) *Editor {
	return &Editor{
		in:      in,
		out:     out,
		history: history,
		buf:     NewBuffer(),
	}
}

// ReadExpression puts the terminal into raw mode, reads a single- or multi-line
// sero expression starting at 1-based startLine, and restores cooked terminal mode
// before returning so evaluation output (println, exec/$) works normally.
// It returns the submitted code, the number of lines visibly rendered on screen, and any error.
func (e *Editor) ReadExpression(startLine int) (string, int, error) {
	fd := int(e.in.Fd())
	oldState, err := term.MakeRaw(fd)
	if err != nil {
		return "", 0, err
	}
	defer func() {
		_, _ = e.out.Write([]byte(disableBracketedPaste))
		_ = term.Restore(fd, oldState)
	}()

	_, _ = e.out.Write([]byte(enableBracketedPaste))

	widthFn := func() int {
		w, _, err := term.GetSize(fd)
		if err != nil || w <= 0 {
			return 80
		}
		return w
	}

	keys := NewKeyReader(e.in)
	renderer := NewRenderer(e.out, widthFn, startLine)
	return e.readLoop(keys, renderer)
}

func (e *Editor) readLoop(keys *KeyReader, renderer *Renderer) (string, int, error) {
	e.buf.Reset()
	if e.history != nil {
		e.history.ResetNav()
	}
	renderer.Render(e.buf)

	for {
		ev, err := keys.ReadKey()
		if err != nil {
			drawn := e.buf.LineCount()
			renderer.Finish(e.buf)
			return "", drawn, err
		}

		switch ev.Kind {
		case KeyEnter:
			if ShouldSubmit(e.buf.Lines(), e.buf.Row(), e.buf.Col()) {
				e.buf.TrimTrailingBlankLines()
				text := e.buf.TrimmedText()
				drawn := e.buf.LineCount()
				renderer.Finish(e.buf)
				return text, drawn, nil
			}
			indent := indentLevel(e.buf.Lines()[e.buf.Row()])
			if e.buf.Col() == len(e.buf.Lines()[e.buf.Row()]) {
				indent = NextLineIndent(e.buf.Lines(), e.buf.Row())
			}
			e.buf.Newline(indent)

		case KeyAltEnter:
			indent := indentLevel(e.buf.Lines()[e.buf.Row()])
			if e.buf.Col() == len(e.buf.Lines()[e.buf.Row()]) {
				indent = NextLineIndent(e.buf.Lines(), e.buf.Row())
			}
			e.buf.Newline(indent)

		case KeyTab:
			e.buf.InsertTab()

		case KeyShiftTab:
			e.buf.DedentLine()

		case KeyBackspace:
			e.buf.Backspace()

		case KeyDelete:
			e.buf.Delete()

		case KeyLeft:
			e.buf.MoveLeft()

		case KeyRight:
			e.buf.MoveRight()

		case KeyUp:
			if !e.buf.MoveUp() && e.history != nil {
				if prev, ok := e.history.Prev(e.buf.Text()); ok {
					e.buf.SetText(prev)
				}
			}

		case KeyDown:
			if !e.buf.MoveDown() && e.history != nil {
				if next, ok := e.history.Next(); ok {
					e.buf.SetText(next)
				}
			}

		case KeyHome:
			e.buf.MoveHome()

		case KeyEnd:
			e.buf.MoveEnd()

		case KeyWordLeft:
			e.buf.MoveWordLeft()

		case KeyWordRight:
			e.buf.MoveWordRight()

		case KeyKillToEnd:
			e.buf.KillToEnd()

		case KeyKillToStart:
			e.buf.KillToStart()

		case KeyDeleteWord:
			e.buf.DeleteWordBefore()

		case KeyRune:
			e.buf.InsertRune(ev.Rune)

		case KeyPaste:
			e.buf.InsertString(ev.Text)

		case KeyCtrlC:
			drawn := e.buf.LineCount()
			renderer.Cancel(e.buf)
			return "", drawn, ErrInterrupted

		case KeyCtrlD:
			if e.buf.IsEmpty() {
				drawn := e.buf.LineCount()
				renderer.Finish(e.buf)
				return "", drawn, io.EOF
			}
			e.buf.Delete()
		}

		renderer.Render(e.buf)
	}
}
