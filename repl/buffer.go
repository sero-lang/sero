package repl

import (
	"strings"
	"unicode"
)

// Buffer holds a 2D rune grid for multi-line editing in the REPL.
// Indentation is stored as 4-space groups matching sero's lexer.
type Buffer struct {
	lines [][]rune
	row   int
	col   int
}

// NewBuffer creates an empty single-line Buffer.
func NewBuffer() *Buffer {
	return &Buffer{
		lines: [][]rune{{}},
	}
}

// Reset clears the buffer back to a single empty line.
func (b *Buffer) Reset() {
	b.lines = [][]rune{{}}
	b.row = 0
	b.col = 0
}

// Lines returns the underlying lines slice.
func (b *Buffer) Lines() [][]rune { return b.lines }

// Row returns the 0-based cursor row.
func (b *Buffer) Row() int { return b.row }

// Col returns the 0-based cursor column (rune index on the current line).
func (b *Buffer) Col() int { return b.col }

// LineCount returns the number of lines in the buffer.
func (b *Buffer) LineCount() int { return len(b.lines) }

// IsEmpty reports whether the buffer contains a single empty line.
func (b *Buffer) IsEmpty() bool {
	return len(b.lines) == 1 && len(b.lines[0]) == 0
}

// Text returns the full buffer contents joined with '\n'.
func (b *Buffer) Text() string {
	parts := make([]string, len(b.lines))
	for i, line := range b.lines {
		parts[i] = string(line)
	}
	return strings.Join(parts, "\n")
}

// TrimmedText returns the buffer text with trailing whitespace-only lines removed.
func (b *Buffer) TrimmedText() string {
	end := len(b.lines)
	for end > 0 && isBlankLine(b.lines[end-1]) {
		end--
	}
	if end == 0 {
		return ""
	}
	parts := make([]string, end)
	for i := 0; i < end; i++ {
		parts[i] = string(b.lines[i])
	}
	return strings.Join(parts, "\n")
}

// TrimTrailingBlankLines removes blank/tabs-only trailing lines while preserving at least one line.
func (b *Buffer) TrimTrailingBlankLines() {
	for len(b.lines) > 1 && isBlankLine(b.lines[len(b.lines)-1]) {
		b.lines = b.lines[:len(b.lines)-1]
	}
	if b.row >= len(b.lines) {
		b.row = len(b.lines) - 1
	}
	if b.col > len(b.lines[b.row]) {
		b.col = len(b.lines[b.row])
	}
}

// SetText replaces the buffer content with s and moves the cursor to the end of the last line.
func (b *Buffer) SetText(s string) {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	rawLines := strings.Split(s, "\n")
	b.lines = make([][]rune, len(rawLines))
	for i, l := range rawLines {
		b.lines[i] = []rune(l)
	}
	b.row = len(b.lines) - 1
	b.col = len(b.lines[b.row])
}

// InsertRune inserts r at the cursor position and advances the cursor.
func (b *Buffer) InsertRune(r rune) {
	line := b.lines[b.row]
	next := make([]rune, len(line)+1)
	copy(next[:b.col], line[:b.col])
	next[b.col] = r
	copy(next[b.col+1:], line[b.col:])
	b.lines[b.row] = next
	b.col++
}

// InsertString inserts a possibly multi-line string verbatim at the cursor (used for bracketed paste).
func (b *Buffer) InsertString(s string) {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	parts := strings.Split(s, "\n")
	if len(parts) == 1 {
		for _, r := range parts[0] {
			b.InsertRune(r)
		}
		return
	}

	curLine := b.lines[b.row]
	prefix := append([]rune(nil), curLine[:b.col]...)
	suffix := append([]rune(nil), curLine[b.col:]...)

	inserted := make([][]rune, len(parts))
	inserted[0] = append(prefix, []rune(parts[0])...)
	for i := 1; i < len(parts)-1; i++ {
		inserted[i] = []rune(parts[i])
	}
	lastPart := []rune(parts[len(parts)-1])
	newCol := len(lastPart)
	inserted[len(parts)-1] = append(lastPart, suffix...)

	newLines := make([][]rune, 0, len(b.lines)-1+len(inserted))
	newLines = append(newLines, b.lines[:b.row]...)
	newLines = append(newLines, inserted...)
	newLines = append(newLines, b.lines[b.row+1:]...)
	b.lines = newLines
	b.row += len(parts) - 1
	b.col = newCol
}

// InsertTab inserts spaces up to the next 4-space indent boundary when in leading
// indentation, or a literal '\t' when inside a string literal.
func (b *Buffer) InsertTab() {
	if b.cursorInsideString() {
		b.InsertRune('\t')
		return
	}
	if b.col <= countLeadingSpaces(b.lines[b.row]) {
		spaces := IndentWidth - (b.col % IndentWidth)
		for i := 0; i < spaces; i++ {
			b.InsertRune(' ')
		}
	}
}

// DedentLine removes leading spaces down to the previous 4-space indent boundary (Shift+Tab).
func (b *Buffer) DedentLine() {
	line := b.lines[b.row]
	leading := countLeadingSpaces(line)
	if leading == 0 {
		return
	}
	rem := leading % IndentWidth
	if rem == 0 {
		rem = IndentWidth
	}
	b.lines[b.row] = append([]rune(nil), line[rem:]...)
	if b.col > rem {
		b.col -= rem
	} else {
		b.col = 0
	}
}

// Newline splits the current line at the cursor and prepends indentLevels*IndentWidth spaces to the new line.
func (b *Buffer) Newline(indentLevels int) {
	if indentLevels < 0 {
		indentLevels = 0
	}
	spaces := indentLevels * IndentWidth
	cur := b.lines[b.row]
	left := append([]rune(nil), cur[:b.col]...)
	right := append([]rune(nil), cur[b.col:]...)

	nextLine := make([]rune, 0, spaces+len(right))
	for i := 0; i < spaces; i++ {
		nextLine = append(nextLine, ' ')
	}
	nextLine = append(nextLine, right...)

	newLines := make([][]rune, len(b.lines)+1)
	copy(newLines[:b.row], b.lines[:b.row])
	newLines[b.row] = left
	newLines[b.row+1] = nextLine
	copy(newLines[b.row+2:], b.lines[b.row+1:])
	b.lines = newLines
	b.row++
	b.col = spaces
}

// Backspace deletes back to the previous 4-space indent stop when inside leading
// indentation, otherwise deletes one rune before the cursor. When at col 0 on row > 0,
// it deletes the newline and joins the current line onto the previous line, allowing
// repeated Backspace presses on an indented new line to walk smoothly back into the
// previous line's content.
func (b *Buffer) Backspace() {
	if b.col > 0 {
		line := b.lines[b.row]
		del := 1
		if b.col <= countLeadingSpaces(line) {
			del = b.col % IndentWidth
			if del == 0 {
				del = IndentWidth
			}
		}
		next := make([]rune, len(line)-del)
		copy(next[:b.col-del], line[:b.col-del])
		copy(next[b.col-del:], line[b.col:])
		b.lines[b.row] = next
		b.col -= del
		return
	}
	if b.row == 0 {
		return
	}
	prev := b.lines[b.row-1]
	cur := b.lines[b.row]
	joinCol := len(prev)
	joined := make([]rune, len(prev)+len(cur))
	copy(joined, prev)
	copy(joined[len(prev):], cur)

	newLines := make([][]rune, len(b.lines)-1)
	copy(newLines[:b.row-1], b.lines[:b.row-1])
	newLines[b.row-1] = joined
	copy(newLines[b.row:], b.lines[b.row+1:])
	b.lines = newLines
	b.row--
	b.col = joinCol
}

// Delete removes the rune at the cursor, or joins the next line when at end-of-line.
func (b *Buffer) Delete() {
	line := b.lines[b.row]
	if b.col < len(line) {
		next := make([]rune, len(line)-1)
		copy(next[:b.col], line[:b.col])
		copy(next[b.col:], line[b.col+1:])
		b.lines[b.row] = next
		return
	}
	if b.row >= len(b.lines)-1 {
		return
	}
	nextLine := b.lines[b.row+1]
	joined := make([]rune, len(line)+len(nextLine))
	copy(joined, line)
	copy(joined[len(line):], nextLine)

	newLines := make([][]rune, len(b.lines)-1)
	copy(newLines[:b.row], b.lines[:b.row])
	newLines[b.row] = joined
	copy(newLines[b.row+1:], b.lines[b.row+2:])
	b.lines = newLines
}

// MoveLeft moves the cursor one rune left, wrapping to the end of the previous line.
func (b *Buffer) MoveLeft() {
	if b.col > 0 {
		b.col--
		return
	}
	if b.row > 0 {
		b.row--
		b.col = len(b.lines[b.row])
	}
}

// MoveRight moves the cursor one rune right, wrapping to the start of the next line.
func (b *Buffer) MoveRight() {
	if b.col < len(b.lines[b.row]) {
		b.col++
		return
	}
	if b.row < len(b.lines)-1 {
		b.row++
		b.col = 0
	}
}

// MoveUp moves the cursor up one line. Returns false if already on row 0.
func (b *Buffer) MoveUp() bool {
	if b.row == 0 {
		return false
	}
	b.row--
	if b.col > len(b.lines[b.row]) {
		b.col = len(b.lines[b.row])
	}
	return true
}

// MoveDown moves the cursor down one line. Returns false if already on the last row.
func (b *Buffer) MoveDown() bool {
	if b.row >= len(b.lines)-1 {
		return false
	}
	b.row++
	if b.col > len(b.lines[b.row]) {
		b.col = len(b.lines[b.row])
	}
	return true
}

// MoveHome moves the cursor to column 0 of the current line.
func (b *Buffer) MoveHome() { b.col = 0 }

// MoveEnd moves the cursor to the end of the current line.
func (b *Buffer) MoveEnd() { b.col = len(b.lines[b.row]) }

// MoveWordLeft moves left to the start of the previous word on the current line.
func (b *Buffer) MoveWordLeft() {
	line := b.lines[b.row]
	for b.col > 0 && isWordSep(line[b.col-1]) {
		b.col--
	}
	for b.col > 0 && !isWordSep(line[b.col-1]) {
		b.col--
	}
}

// MoveWordRight moves right past the next word on the current line.
func (b *Buffer) MoveWordRight() {
	line := b.lines[b.row]
	for b.col < len(line) && isWordSep(line[b.col]) {
		b.col++
	}
	for b.col < len(line) && !isWordSep(line[b.col]) {
		b.col++
	}
}

// KillToEnd deletes from the cursor to the end of the current line (Ctrl+K),
// or joins the next line if already at end-of-line.
func (b *Buffer) KillToEnd() {
	if b.col < len(b.lines[b.row]) {
		b.lines[b.row] = append([]rune(nil), b.lines[b.row][:b.col]...)
		return
	}
	b.Delete()
}

// KillToStart deletes from column 0 to the cursor on the current line (Ctrl+U).
func (b *Buffer) KillToStart() {
	if b.col == 0 {
		return
	}
	b.lines[b.row] = append([]rune(nil), b.lines[b.row][b.col:]...)
	b.col = 0
}

// DeleteWordBefore deletes the word immediately before the cursor on the current line (Ctrl+W).
func (b *Buffer) DeleteWordBefore() {
	if b.col == 0 {
		return
	}
	end := b.col
	b.MoveWordLeft()
	start := b.col
	line := b.lines[b.row]
	next := make([]rune, len(line)-(end-start))
	copy(next[:start], line[:start])
	copy(next[start:], line[end:])
	b.lines[b.row] = next
}

func (b *Buffer) cursorInsideString() bool {
	inStr := false
	for r := 0; r <= b.row; r++ {
		limit := len(b.lines[r])
		if r == b.row {
			limit = b.col
		}
		for c := 0; c < limit; c++ {
			if b.lines[r][c] == '"' {
				inStr = !inStr
			}
		}
	}
	return inStr
}

func isWordSep(r rune) bool {
	return unicode.IsSpace(r) || r == '(' || r == ')' || r == '[' || r == ']' || r == '{' || r == '}' || r == ','
}
