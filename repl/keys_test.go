package repl

import (
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestKeyReaderDecodesControlArrowsPasteAndUTF8(t *testing.T) {
	stream := strings.Join([]string{
		"a",
		"λ",
		"\r",
		"\x1b\r", // Alt+Enter
		"\t",
		"\x1b[Z",    // Shift+Tab
		"\x7f",      // Backspace
		"\x1b[3~",   // Delete
		"\x1b[A",    // Up
		"\x1b[B",    // Down
		"\x1b[C",    // Right
		"\x1b[D",    // Left
		"\x1b[H",    // Home
		"\x1b[F",    // End
		"\x1b[1;5D", // Ctrl+Left
		"\x1b[1;5C", // Ctrl+Right
		"\x03",      // Ctrl+C
		"\x04",      // Ctrl+D
		"\x1b[200~defn f [x]\n\t+ x 1\x1b[201~",
		"\x1b[99;99Q", // unknown CSI drained cleanly
		"z",
	}, "")

	kr := NewKeyReader(strings.NewReader(stream))
	var events []KeyEvent
	for {
		ev, err := kr.ReadKey()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		events = append(events, ev)
	}

	expected := []KeyEvent{
		{Kind: KeyRune, Rune: 'a'},
		{Kind: KeyRune, Rune: 'λ'},
		{Kind: KeyEnter},
		{Kind: KeyAltEnter},
		{Kind: KeyTab},
		{Kind: KeyShiftTab},
		{Kind: KeyBackspace},
		{Kind: KeyDelete},
		{Kind: KeyUp},
		{Kind: KeyDown},
		{Kind: KeyRight},
		{Kind: KeyLeft},
		{Kind: KeyHome},
		{Kind: KeyEnd},
		{Kind: KeyWordLeft},
		{Kind: KeyWordRight},
		{Kind: KeyCtrlC},
		{Kind: KeyCtrlD},
		{Kind: KeyPaste, Text: "defn f [x]\n\t+ x 1"},
		{Kind: KeyUnknown},
		{Kind: KeyRune, Rune: 'z'},
	}
	assert.Equal(t, expected, events)
}
