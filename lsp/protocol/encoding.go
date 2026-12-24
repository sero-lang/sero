package protocol

import (
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/sero-lang/sero/tokens"
)

// LineIndex maps 1-based byte (Line, Col) token coordinates to 0-based UTF-16
// LSP Positions (and back) for a single source document.
type LineIndex struct {
	text        string
	lineOffsets []int // byte offset of the start of each 0-based line
}

// NewLineIndex builds a LineIndex for text.
func NewLineIndex(text string) *LineIndex {
	offsets := []int{0}
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			offsets = append(offsets, i+1)
		}
	}
	return &LineIndex{
		text:        text,
		lineOffsets: offsets,
	}
}

// Text returns the full underlying source text.
func (li *LineIndex) Text() string {
	if li == nil {
		return ""
	}
	return li.text
}

// LineCount returns the number of lines in the document.
func (li *LineIndex) LineCount() int {
	if li == nil {
		return 0
	}
	return len(li.lineOffsets)
}

// LineText returns the raw bytes of 0-based line (without trailing '\n' or '\r').
func (li *LineIndex) LineText(zeroLine int) string {
	if li == nil || zeroLine < 0 || zeroLine >= len(li.lineOffsets) {
		return ""
	}
	start := li.lineOffsets[zeroLine]
	end := len(li.text)
	if zeroLine+1 < len(li.lineOffsets) {
		end = li.lineOffsets[zeroLine+1] - 1 // exclude '\n'
	}
	if end > start && li.text[end-1] == '\r' {
		end--
	}
	return li.text[start:end]
}

// LineStartOffset returns the byte offset of the start of 0-based zeroLine.
func (li *LineIndex) LineStartOffset(zeroLine int) int {
	if li == nil || len(li.lineOffsets) == 0 {
		return 0
	}
	if zeroLine < 0 {
		return 0
	}
	if zeroLine >= len(li.lineOffsets) {
		return len(li.text)
	}
	return li.lineOffsets[zeroLine]
}

// PositionToOffset converts a 0-based UTF-16 Position into a clamped byte offset in li.text.
func (li *LineIndex) PositionToOffset(pos Position) int {
	if li == nil || len(li.lineOffsets) == 0 {
		return 0
	}
	if pos.Line < 0 {
		return 0
	}
	if pos.Line >= len(li.lineOffsets) {
		return len(li.text)
	}
	lineStart := li.lineOffsets[pos.Line]
	lineStr := li.LineText(pos.Line)
	return lineStart + UTF16ToByteOffset(lineStr, pos.Character)
}

// OffsetToPosition converts a byte offset in li.text into a 0-based UTF-16 Position.
func (li *LineIndex) OffsetToPosition(offset int) Position {
	if li == nil || len(li.lineOffsets) == 0 {
		return Position{}
	}
	if offset < 0 {
		offset = 0
	}
	if offset > len(li.text) {
		offset = len(li.text)
	}
	// Binary search for the largest lineOffsets[line] <= offset.
	lo, hi := 0, len(li.lineOffsets)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if li.lineOffsets[mid] <= offset {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	lineStr := li.LineText(lo)
	relByte := offset - li.lineOffsets[lo]
	if relByte > len(lineStr) {
		relByte = len(lineStr)
	}
	return Position{
		Line:      lo,
		Character: ByteOffsetToUTF16(lineStr, relByte),
	}
}

// BytePosToLSP converts a 1-based (line, byteCol) coordinate to a 0-based UTF-16 Position.
func (li *LineIndex) BytePosToLSP(line, col int) Position {
	if line < 1 {
		line = 1
	}
	if col < 1 {
		col = 1
	}
	zeroLine := line - 1
	if li == nil || zeroLine >= len(li.lineOffsets) {
		return Position{Line: zeroLine, Character: col - 1}
	}
	lineStr := li.LineText(zeroLine)
	byteOff := col - 1
	if byteOff > len(lineStr) {
		byteOff = len(lineStr)
	}
	return Position{
		Line:      zeroLine,
		Character: ByteOffsetToUTF16(lineStr, byteOff),
	}
}

// LSPToBytePos converts a 0-based UTF-16 Position to 1-based (line, byteCol).
func (li *LineIndex) LSPToBytePos(pos Position) (line, col int) {
	if pos.Line < 0 {
		return 1, 1
	}
	line = pos.Line + 1
	if li == nil || pos.Line >= len(li.lineOffsets) {
		c := pos.Character + 1
		if c < 1 {
			c = 1
		}
		return line, c
	}
	lineStr := li.LineText(pos.Line)
	byteOff := UTF16ToByteOffset(lineStr, pos.Character)
	return line, byteOff + 1
}

// TokenToRange converts a Sero token (1-based byte span) into an LSP UTF-16 Range.
func (li *LineIndex) TokenToRange(tok *tokens.Token) Range {
	if tok == nil || tok.Line <= 0 {
		return Range{}
	}
	startCol := tok.Col
	if startCol <= 0 {
		startCol = 1
	}
	start := li.BytePosToLSP(tok.Line, startCol)
	if tok.EndLine > 0 && tok.EndCol > 0 {
		end := li.BytePosToLSP(tok.EndLine, tok.EndCol)
		if end.Line < start.Line || (end.Line == start.Line && end.Character < start.Character) {
			end = start
		}
		return Range{Start: start, End: end}
	}
	// Fallback when EndLine/EndCol are unset: span len(tok.Literal) bytes on tok.Line.
	spanLen := len(tok.Literal)
	if spanLen < 1 {
		spanLen = 1
	}
	end := li.BytePosToLSP(tok.Line, startCol+spanLen)
	return Range{Start: start, End: end}
}

// ByteSpanToRange converts a 1-based (startLine, startCol) .. (endLine, endCol) byte span to an LSP Range.
func (li *LineIndex) ByteSpanToRange(startLine, startCol, endLine, endCol int) Range {
	start := li.BytePosToLSP(startLine, startCol)
	if endLine <= 0 || endCol <= 0 {
		return Range{Start: start, End: start}
	}
	end := li.BytePosToLSP(endLine, endCol)
	if end.Line < start.Line || (end.Line == start.Line && end.Character < start.Character) {
		end = start
	}
	return Range{Start: start, End: end}
}

func utf16RuneLen(r rune) int {
	if r >= 0x10000 && r <= 0x10FFFF {
		return 2
	}
	return 1
}

// ByteOffsetToUTF16 converts a 0-based byte offset within lineStr into a 0-based UTF-16 code-unit column.
func ByteOffsetToUTF16(lineStr string, byteOff int) int {
	if byteOff <= 0 {
		return 0
	}
	if byteOff > len(lineStr) {
		byteOff = len(lineStr)
	}
	u16 := 0
	i := 0
	for i < byteOff {
		r, size := utf8.DecodeRuneInString(lineStr[i:])
		if size == 0 {
			break
		}
		if i+size > byteOff {
			break
		}
		u16 += utf16RuneLen(r)
		i += size
	}
	return u16
}

// UTF16ToByteOffset converts a 0-based UTF-16 code-unit column within lineStr into a 0-based byte offset.
func UTF16ToByteOffset(lineStr string, u16Col int) int {
	if u16Col <= 0 {
		return 0
	}
	u16 := 0
	i := 0
	for i < len(lineStr) && u16 < u16Col {
		r, size := utf8.DecodeRuneInString(lineStr[i:])
		if size == 0 {
			break
		}
		u16 += utf16RuneLen(r)
		i += size
	}
	return i
}

// PathToURI converts a filesystem path into a canonical file:// URI.
func PathToURI(path string) DocumentURI {
	if path == "" {
		return ""
	}
	abs, err := filepath.Abs(path)
	if err == nil {
		path = abs
	}
	slashed := filepath.ToSlash(path)
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	u := url.URL{
		Scheme: "file",
		Path:   slashed,
	}
	return DocumentURI(u.String())
}

// URIToPath converts a file:// URI into a clean local filesystem path.
// Non-file URIs are returned unchanged as a best-effort fallback.
func URIToPath(uri DocumentURI) string {
	raw := string(uri)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "file" {
		return raw
	}
	p := u.Path
	if runtime.GOOS == "windows" && len(p) >= 3 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.Clean(filepath.FromSlash(p))
}
