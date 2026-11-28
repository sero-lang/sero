package repl

import (
	"bufio"
	"io"
	"strings"
)

// KeyKind identifies a decoded terminal key event.
type KeyKind int

const (
	KeyUnknown KeyKind = iota
	KeyRune
	KeyEnter
	KeyAltEnter
	KeyTab
	KeyShiftTab
	KeyBackspace
	KeyDelete
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyWordLeft
	KeyWordRight
	KeyKillToEnd
	KeyKillToStart
	KeyDeleteWord
	KeyCtrlC
	KeyCtrlD
	KeyPaste
)

// KeyEvent represents a single decoded key press or bracketed paste.
type KeyEvent struct {
	Kind KeyKind
	Rune rune
	Text string
}

// KeyReader decodes raw terminal input bytes into KeyEvents.
type KeyReader struct {
	r *bufio.Reader
}

// NewKeyReader wraps an io.Reader in a KeyReader.
func NewKeyReader(in io.Reader) *KeyReader {
	if br, ok := in.(*bufio.Reader); ok {
		return &KeyReader{r: br}
	}
	return &KeyReader{r: bufio.NewReader(in)}
}

// ReadKey reads and decodes the next KeyEvent.
func (k *KeyReader) ReadKey() (KeyEvent, error) {
	b, err := k.r.ReadByte()
	if err != nil {
		return KeyEvent{}, err
	}

	switch b {
	case '\r':
		return KeyEvent{Kind: KeyEnter}, nil
	case '\n':
		return KeyEvent{Kind: KeyEnter}, nil
	case '\t':
		return KeyEvent{Kind: KeyTab}, nil
	case 0x7f, 0x08:
		return KeyEvent{Kind: KeyBackspace}, nil
	case 0x01: // Ctrl+A
		return KeyEvent{Kind: KeyHome}, nil
	case 0x03: // Ctrl+C
		return KeyEvent{Kind: KeyCtrlC}, nil
	case 0x04: // Ctrl+D
		return KeyEvent{Kind: KeyCtrlD}, nil
	case 0x05: // Ctrl+E
		return KeyEvent{Kind: KeyEnd}, nil
	case 0x0b: // Ctrl+K
		return KeyEvent{Kind: KeyKillToEnd}, nil
	case 0x15: // Ctrl+U
		return KeyEvent{Kind: KeyKillToStart}, nil
	case 0x17: // Ctrl+W
		return KeyEvent{Kind: KeyDeleteWord}, nil
	case 0x1b: // ESC
		return k.readEscape()
	}

	if b < 0x20 {
		return KeyEvent{Kind: KeyUnknown}, nil
	}

	// Put byte back and decode full UTF-8 rune.
	_ = k.r.UnreadByte()
	r, _, err := k.r.ReadRune()
	if err != nil {
		return KeyEvent{}, err
	}
	return KeyEvent{Kind: KeyRune, Rune: r}, nil
}

func (k *KeyReader) readEscape() (KeyEvent, error) {
	b, err := k.r.ReadByte()
	if err != nil {
		return KeyEvent{Kind: KeyUnknown}, nil
	}
	switch b {
	case '\r', '\n':
		return KeyEvent{Kind: KeyAltEnter}, nil
	case 'b', 'B':
		return KeyEvent{Kind: KeyWordLeft}, nil
	case 'f', 'F':
		return KeyEvent{Kind: KeyWordRight}, nil
	case '[':
		return k.readCSI()
	case 'O':
		return k.readSS3()
	default:
		return KeyEvent{Kind: KeyUnknown}, nil
	}
}

func (k *KeyReader) readSS3() (KeyEvent, error) {
	b, err := k.r.ReadByte()
	if err != nil {
		return KeyEvent{Kind: KeyUnknown}, nil
	}
	switch b {
	case 'A':
		return KeyEvent{Kind: KeyUp}, nil
	case 'B':
		return KeyEvent{Kind: KeyDown}, nil
	case 'C':
		return KeyEvent{Kind: KeyRight}, nil
	case 'D':
		return KeyEvent{Kind: KeyLeft}, nil
	case 'H':
		return KeyEvent{Kind: KeyHome}, nil
	case 'F':
		return KeyEvent{Kind: KeyEnd}, nil
	default:
		return KeyEvent{Kind: KeyUnknown}, nil
	}
}

func (k *KeyReader) readCSI() (KeyEvent, error) {
	var params []byte
	for {
		b, err := k.r.ReadByte()
		if err != nil {
			return KeyEvent{Kind: KeyUnknown}, nil
		}
		if b >= 0x40 && b <= 0x7e {
			return k.decodeCSI(string(params), b)
		}
		params = append(params, b)
		if len(params) > 32 {
			return KeyEvent{Kind: KeyUnknown}, nil
		}
	}
}

func (k *KeyReader) decodeCSI(params string, final byte) (KeyEvent, error) {
	switch final {
	case 'A':
		return KeyEvent{Kind: KeyUp}, nil
	case 'B':
		return KeyEvent{Kind: KeyDown}, nil
	case 'C':
		if params == "1;5" || params == "1;3" || params == "5" {
			return KeyEvent{Kind: KeyWordRight}, nil
		}
		return KeyEvent{Kind: KeyRight}, nil
	case 'D':
		if params == "1;5" || params == "1;3" || params == "5" {
			return KeyEvent{Kind: KeyWordLeft}, nil
		}
		return KeyEvent{Kind: KeyLeft}, nil
	case 'H':
		return KeyEvent{Kind: KeyHome}, nil
	case 'F':
		return KeyEvent{Kind: KeyEnd}, nil
	case 'Z':
		return KeyEvent{Kind: KeyShiftTab}, nil
	case '~':
		switch params {
		case "1", "7":
			return KeyEvent{Kind: KeyHome}, nil
		case "3":
			return KeyEvent{Kind: KeyDelete}, nil
		case "4", "8":
			return KeyEvent{Kind: KeyEnd}, nil
		case "200":
			return k.readBracketedPaste()
		}
	case 'u':
		// Kitty/xterm CSI u: Shift+Enter (13;2u) or Alt+Enter (13;3u)
		if params == "13;2" || params == "13;3" {
			return KeyEvent{Kind: KeyAltEnter}, nil
		}
	}
	return KeyEvent{Kind: KeyUnknown}, nil
}

// readBracketedPaste reads until ESC [ 2 0 1 ~ and returns the pasted text verbatim.
func (k *KeyReader) readBracketedPaste() (KeyEvent, error) {
	const endSeq = "\x1b[201~"
	var sb strings.Builder
	for {
		b, err := k.r.ReadByte()
		if err != nil {
			return KeyEvent{Kind: KeyPaste, Text: sb.String()}, nil
		}
		sb.WriteByte(b)
		if strings.HasSuffix(sb.String(), endSeq) {
			s := sb.String()
			return KeyEvent{Kind: KeyPaste, Text: s[:len(s)-len(endSeq)]}, nil
		}
	}
}
