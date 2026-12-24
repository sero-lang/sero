package protocol

import (
	"bytes"
	"encoding/json"
	"io"
	"path/filepath"
	"testing"

	"github.com/sero-lang/sero/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUTF16PositionConversion(t *testing.T) {
	// Line 0: ASCII
	// Line 1: 2-byte UTF-8 ('é' = 1 UTF-16 unit) + 4-byte emoji ('😀' = 2 UTF-16 units)
	src := "def x 1\ndef s \"é😀a\"\n"
	li := NewLineIndex(src)

	assert.Equal(t, 3, li.LineCount())
	assert.Equal(t, "def x 1", li.LineText(0))
	assert.Equal(t, "def s \"é😀a\"", li.LineText(1))

	// In line 1: `def s "` is 7 ASCII bytes (cols 1..7, byteOff 0..6, '"' at byteOff 6).
	// 'é' is bytes 7..9 (2 bytes, 1 UTF-16 unit -> UTF-16 col 7..8).
	// '😀' is bytes 9..13 (4 bytes, 2 UTF-16 units -> UTF-16 col 8..10).
	// 'a' is byte 13 (1 byte, 1 UTF-16 unit -> UTF-16 col 10..11).
	posA := li.BytePosToLSP(2, 14) // 1-based byte col 14 == byteOff 13 ('a')
	assert.Equal(t, Position{Line: 1, Character: 10}, posA)

	line, col := li.LSPToBytePos(posA)
	assert.Equal(t, 2, line)
	assert.Equal(t, 14, col)

	// Offset round-trip at 'a'.
	off := li.PositionToOffset(posA)
	assert.Equal(t, byte('a'), src[off])
	assert.Equal(t, posA, li.OffsetToPosition(off))

	// TokenToRange for the string literal `"é😀a"` spanning byte cols 7..16 (exclusive).
	tok := &tokens.Token{
		Type:    tokens.STRING,
		Line:    2,
		Col:     7,
		EndLine: 2,
		EndCol:  16,
		Literal: "é😀a",
	}
	rng := li.TokenToRange(tok)
	assert.Equal(t, Position{Line: 1, Character: 6}, rng.Start)
	assert.Equal(t, Position{Line: 1, Character: 12}, rng.End)
}

func TestURIPathRoundTrip(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "my dir", "hello.sr")
	uri := PathToURI(p)
	assert.Contains(t, string(uri), "file://")
	assert.Contains(t, string(uri), "my%20dir")
	assert.Equal(t, filepath.Clean(p), URIToPath(uri))
}

type chunkedReader struct {
	data []byte
	pos  int
	step int
}

func (c *chunkedReader) Read(p []byte) (int, error) {
	if c.pos >= len(c.data) {
		return 0, io.EOF
	}
	n := c.step
	if n > len(p) {
		n = len(p)
	}
	if c.pos+n > len(c.data) {
		n = len(c.data) - c.pos
	}
	copy(p, c.data[c.pos:c.pos+n])
	c.pos += n
	return n, nil
}

func TestTransportFramingAndPartialReads(t *testing.T) {
	var wire bytes.Buffer
	writerConn := NewConn(&bytes.Buffer{}, &wire)

	id := json.RawMessage(`1`)
	require.NoError(t, writerConn.WriteResponse(&id, map[string]any{"ok": true}))
	require.NoError(t, writerConn.WriteNotification("textDocument/publishDiagnostics", PublishDiagnosticsParams{
		URI:         "file:///a.sr",
		Diagnostics: []Diagnostic{},
	}))
	id2 := json.RawMessage(`"req-2"`)
	require.NoError(t, writerConn.WriteError(&id2, CodeRequestCancelled, "cancelled"))

	// Read back 3 bytes at a time to exercise partial reads.
	readerConn := NewConn(&chunkedReader{data: wire.Bytes(), step: 3}, &bytes.Buffer{})

	m1, err := readerConn.ReadMessage()
	require.NoError(t, err)
	assert.Equal(t, "2.0", m1.JSONRPC)
	require.NotNil(t, m1.ID)
	assert.Equal(t, "1", string(*m1.ID))
	assert.JSONEq(t, `{"ok":true}`, string(m1.Result))

	m2, err := readerConn.ReadMessage()
	require.NoError(t, err)
	assert.True(t, m2.IsNotification())
	assert.Equal(t, "textDocument/publishDiagnostics", m2.Method)

	m3, err := readerConn.ReadMessage()
	require.NoError(t, err)
	require.NotNil(t, m3.Error)
	assert.Equal(t, CodeRequestCancelled, m3.Error.Code)
	assert.Equal(t, "cancelled", m3.Error.Message)

	_, err = readerConn.ReadMessage()
	assert.Equal(t, io.EOF, err)
}
