package repl

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBufferInsertAndArrows(t *testing.T) {
	b := NewBuffer()
	for _, r := range "+ 1 2" {
		b.InsertRune(r)
	}
	assert.Equal(t, "+ 1 2", b.Text())
	assert.Equal(t, 0, b.Row())
	assert.Equal(t, 5, b.Col())

	// Move left to before '2' and edit to '3'
	b.MoveLeft()
	b.Delete()
	b.InsertRune('3')
	assert.Equal(t, "+ 1 3", b.Text())

	// Home / End
	b.MoveHome()
	assert.Equal(t, 0, b.Col())
	b.MoveEnd()
	assert.Equal(t, 5, b.Col())
}

func TestBufferSpaceIndentDedentAndBackspaceIntoPreviousLine(t *testing.T) {
	b := NewBuffer()
	b.SetText("impl Printable Int\n    defn show [n]\n        str n")
	b.Newline(2) // simulates Enter on `        str n`, creating 8 spaces on row 3

	assert.Equal(t, 3, b.Row())
	assert.Equal(t, 8, b.Col())
	assert.Equal(t, "        ", string(b.Lines()[3]))

	// 1st Backspace deletes one whole 4-space indent level
	b.Backspace()
	assert.Equal(t, 3, b.Row())
	assert.Equal(t, 4, b.Col())
	assert.Equal(t, "    ", string(b.Lines()[3]))

	// 2nd Backspace deletes the remaining 4-space indent level
	b.Backspace()
	assert.Equal(t, 3, b.Row())
	assert.Equal(t, 0, b.Col())
	assert.Equal(t, "", string(b.Lines()[3]))

	// 3rd Backspace removes the newline and lands at end of previous line (`        str n`)
	b.Backspace()
	assert.Equal(t, 2, b.Row())
	assert.Equal(t, len("        str n"), b.Col())
	assert.Equal(t, 3, b.LineCount())

	// 4th Backspace deletes into the previous line's content ('n')
	b.Backspace()
	assert.Equal(t, "        str ", string(b.Lines()[2]))
}

func TestBufferInsertTabOnlyInLeadingIndentOrString(t *testing.T) {
	b := NewBuffer()
	b.InsertTab()
	assert.Equal(t, "    ", b.Text())
	assert.Equal(t, 4, b.Col())

	for _, r := range "+ x y" {
		b.InsertRune(r)
	}
	// Mid-line tab outside string is ignored.
	b.InsertTab()
	assert.Equal(t, "    + x y", b.Text())

	// Shift+Tab (DedentLine) removes one 4-space indent level from anywhere on the line.
	b.DedentLine()
	assert.Equal(t, "+ x y", b.Text())
	assert.Equal(t, 5, b.Col())

	// Tab snaps partial leading spaces to the next 4-space boundary.
	b.Reset()
	b.InsertRune(' ')
	b.InsertRune(' ')
	b.InsertTab()
	assert.Equal(t, "    ", b.Text())
	assert.Equal(t, 4, b.Col())

	// Inside a string literal, Tab inserts a literal '\t'.
	b.Reset()
	for _, r := range `"a` {
		b.InsertRune(r)
	}
	b.InsertTab()
	b.InsertRune('b')
	b.InsertRune('"')
	assert.Equal(t, "\"a\tb\"", b.Text())
}

func TestBuffer2DNavigationAndWordEditing(t *testing.T) {
	b := NewBuffer()
	b.SetText("defn add [x y]\n    + x y")
	assert.Equal(t, 1, b.Row())
	assert.Equal(t, 9, b.Col())

	// MoveUp moves inside multi-line block and returns true; at row 0 returns false.
	assert.True(t, b.MoveUp())
	assert.Equal(t, 0, b.Row())
	assert.Equal(t, 9, b.Col())
	assert.False(t, b.MoveUp())

	// MoveDown moves back to row 1; at last row returns false.
	assert.True(t, b.MoveDown())
	assert.Equal(t, 1, b.Row())
	assert.False(t, b.MoveDown())

	// Word navigation & DeleteWordBefore
	b.MoveEnd()
	b.DeleteWordBefore()
	assert.Equal(t, "    + x ", string(b.Lines()[1]))

	// MoveLeft across line boundary
	b.MoveHome()
	b.MoveLeft()
	assert.Equal(t, 0, b.Row())
	assert.Equal(t, len("defn add [x y]"), b.Col())

	// MoveRight across line boundary
	b.MoveRight()
	assert.Equal(t, 1, b.Row())
	assert.Equal(t, 0, b.Col())
}

func TestBufferPasteMultiline(t *testing.T) {
	b := NewBuffer()
	b.InsertString("anno add [Int Int] Int\ndefn add [x y]\n    + x y")
	assert.Equal(t, 3, b.LineCount())
	assert.Equal(t, 2, b.Row())
	assert.Equal(t, 9, b.Col())
	assert.Equal(t, "anno add [Int Int] Int\ndefn add [x y]\n    + x y", b.Text())
}
