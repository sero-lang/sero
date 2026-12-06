package lexer

import (
	"fmt"

	"github.com/sero-lang/lm/tokens"
)

const IndentWidth = 4

type Lexer interface {
	NextToken() *tokens.Token
	Errors() []*LexerError
}

type LexerError struct {
	Line   int
	Col    int
	Error  string
	Offset int
}

type lexer struct {
	input        string
	inputLength  int
	position     int
	readPosition int
	line         int
	col          int
	ch           byte
	indentLevel  int
	parenDepth   int
	sawToken     bool
	errors       []*LexerError
}

// NewLexer creates a Lexer for input with 1-based line numbering starting at line 1.
func NewLexer(input string) Lexer {
	return NewLexerWithStartLine(input, 1)
}

// NewLexerWithStartLine creates a Lexer whose line numbers start at startLine
// (used by the REPL so diagnostics match cumulative `[line]` prompt numbers).
func NewLexerWithStartLine(input string, startLine int) Lexer {
	if startLine < 1 {
		startLine = 1
	}
	normalizedInput := fmt.Sprintf("%s\n", input)
	l := &lexer{
		input:        normalizedInput,
		line:         startLine,
		col:          0,
		position:     0,
		readPosition: 0,
		inputLength:  len(normalizedInput),
	}
	l.readChar()
	// Skip an optional leading shebang line (#!...) at byte 0 while preserving line numbers.
	if l.ch == '#' && l.readPosition < l.inputLength && l.input[l.readPosition] == '!' {
		l.skipComment()
	}
	return l
}

func (l *lexer) addErrorAt(line, col int, err string) {
	l.errors = append(l.errors, &LexerError{Line: line, Col: col, Error: err})
}

func (l *lexer) Errors() []*LexerError {
	return l.errors
}

func (l *lexer) readChar() {
	if l.readPosition >= l.inputLength {
		l.ch = 0
		return
	}
	l.ch = l.input[l.readPosition]
	if l.ch == '\n' {
		l.line += 1
		l.col = 0
	} else {
		l.col += 1
	}
	l.position = l.readPosition
	l.readPosition += 1
}

func (l *lexer) read(checker Checker) string {
	position := l.position
	for checker(l.ch) {
		l.readChar()
	}
	return l.input[position:l.position]
}

// NextToken scans and returns the next token from the input stream.
// At column 1 outside delimiters ()[]{}, handles 4-space INDENT emission, `;` line
// comments, and leading-`,` line continuation. Lexer errors are recorded on the
// lexer (retrieve via Errors()) rather than returned.
func (l *lexer) NextToken() *tokens.Token {
	for {
		// Skip newlines; inside delimiters ()[]{} or past column 1 also skip spaces and commas.
		for l.ch == '\n' || ((l.col > 1 || l.parenDepth > 0) && (l.ch == ' ' || l.ch == ',')) {
			l.readChar()
		}
		// `;` starts a comment that runs to the end of the line (outside string literals).
		// A comment-only line behaves like a blank line.
		if l.ch == ';' {
			l.skipComment()
			continue
		}
		// At column 1 outside delimiters, a leading comma continues the previous line.
		if l.col == 1 && l.parenDepth == 0 && l.ch == ',' {
			if !l.continueLine(l.line, l.col) {
				return nil
			}
			continue
		}
		// At column 1 outside delimiters, leading spaces are indentation (unless blank or ',').
		if l.col == 1 && l.parenDepth == 0 && l.ch == ' ' {
			startLine, startCol := l.line, l.col
			spaces := l.read(isSpace)
			if l.ch == '\n' || l.ch == 0 {
				continue
			}
			// An indented comment-only line is treated as blank and never emits an INDENT.
			if l.ch == ';' {
				l.skipComment()
				continue
			}
			if l.ch == ',' {
				if !l.continueLine(l.line, l.col) {
					return nil
				}
				continue
			}
			if l.ch == '\t' {
				l.addErrorAt(l.line, l.col, "Tabs are not allowed; use 4 spaces for indentation.")
				return nil
			}
			if len(spaces)%IndentWidth != 0 {
				l.addErrorAt(startLine, startCol, fmt.Sprintf("Invalid indent. Indentation must be a multiple of %d spaces, got %d.", IndentWidth, len(spaces)))
				return nil
			}
			curIndentLevel := len(spaces) / IndentWidth
			if curIndentLevel-l.indentLevel > 1 {
				l.addErrorAt(startLine, startCol, "Invalid increase in indent level. Should increase by 1.")
				return nil
			}
			l.indentLevel = curIndentLevel
			return &tokens.Token{
				Type:    tokens.INDENT,
				Line:    startLine,
				Col:     startCol,
				Literal: spaces,
			}
		}
		break
	}

	if l.col == 1 && l.parenDepth == 0 && l.ch != 0 {
		l.indentLevel = 0
	}

	token := tokens.Token{
		Line: l.line,
		Col:  l.col,
	}

	if l.ch == '(' {
		l.parenDepth++
		token.Type = tokens.LPAREN
		token.Literal = tokens.LPAREN
	} else if l.ch == ')' {
		if l.parenDepth > 0 {
			l.parenDepth--
		}
		token.Type = tokens.RPAREN
		token.Literal = tokens.RPAREN
	} else if l.ch == '[' {
		l.parenDepth++
		token.Type = tokens.LBRACKET
		token.Literal = tokens.LBRACKET
	} else if l.ch == ']' {
		if l.parenDepth > 0 {
			l.parenDepth--
		}
		token.Type = tokens.RBRACKET
		token.Literal = tokens.RBRACKET
	} else if l.ch == '{' {
		l.parenDepth++
		token.Type = tokens.LBRACE
		token.Literal = tokens.LBRACE
	} else if l.ch == '}' {
		if l.parenDepth > 0 {
			l.parenDepth--
		}
		token.Type = tokens.RBRACE
		token.Literal = tokens.RBRACE
	} else if l.ch == '\'' {
		token.Type = tokens.QUOTE
		token.Literal = tokens.QUOTE
	} else if l.ch == '`' {
		token.Type = tokens.BACKQUOTE
		token.Literal = tokens.BACKQUOTE
	} else if l.ch == '~' {
		token.Type = tokens.TILD
		token.Literal = tokens.TILD
	} else if isDigit(l.ch) {
		token.Type = tokens.INT
		token.Literal = l.readInt()
		l.sawToken = true
		return &token
	} else if l.ch == '.' {
		dotPos := l.position
		var nextCh byte
		if l.readPosition < l.inputLength {
			nextCh = l.input[l.readPosition]
		}
		if nextCh == '.' {
			l.readChar()
			token.Type = tokens.SPREAD
			token.Literal = tokens.SPREAD
		} else if dotPos > 0 && (l.input[dotPos-1] == '(' || l.input[dotPos-1] == '\'') && !isSymbol(nextCh) {
			token.Type = tokens.SYMBOL
			token.Literal = "."
		} else if isSymbol(nextCh) && !isDigit(nextCh) {
			hasPrev := dotPos > 0 && isDotReceiverEnd(l.input[dotPos-1])
			if hasPrev {
				token.Type = tokens.DOT
			} else {
				token.Type = tokens.PREFIX_DOT
			}
			token.Literal = tokens.DOT
		} else {
			l.addErrorAt(token.Line, token.Col, "Expected .")
			return nil
		}
	} else if l.ch == '"' {
		lit, ok := l.readString(token.Line, token.Col)
		if !ok {
			return nil
		}
		token.Type = tokens.STRING
		token.Literal = lit
	} else if l.ch == ':' {
		l.readChar()
		if !isSymbol(l.ch) {
			l.addErrorAt(token.Line, token.Col, "Expected keyword name after ':'")
			return nil
		}
		token.Type = tokens.KEYWORD
		token.Literal = ":" + l.read(isSymbol)
		l.sawToken = true
		return &token
	} else if l.ch == '\t' {
		l.addErrorAt(token.Line, token.Col, "Tabs are not allowed; use 4 spaces for indentation.")
		return nil
	} else if l.ch == 0 {
		token.Type = tokens.EOF
		token.Literal = tokens.EOF
	} else {
		// handle index out of bound, let x 'fn fails due to iindex issue
		// Helper to check if next char after keyword is a terminator
		isKeywordEnd := func(pos int) bool {
			if pos >= len(l.input) {
				return true
			}
			ch := l.input[pos]
			return !isSymbol(ch)
		}

		if l.ch == 'u' && len(l.input) >= l.position+4 && l.input[l.position:l.position+4] == "unit" && isKeywordEnd(l.position+4) {
			token.Type = tokens.UNIT
			token.Literal = l.read(isSymbol)
		} else if l.ch == 't' && len(l.input) >= l.position+4 && l.input[l.position:l.position+4] == "true" && isKeywordEnd(l.position+4) {
			token.Type = tokens.TRUE
			token.Literal = l.read(isSymbol)
		} else if l.ch == 'f' && len(l.input) >= l.position+5 && l.input[l.position:l.position+5] == "false" && isKeywordEnd(l.position+5) {
			token.Type = tokens.FALSE
			token.Literal = l.read(isSymbol)
		} else {
			token.Type = tokens.SYMBOL
			token.Literal = l.read(isSymbol)
		}
		l.sawToken = true
		return &token
	}

	if token.Type != tokens.EOF {
		l.sawToken = true
	}
	l.readChar()
	return &token
}

// continueLine handles a leading ',' that swallows preceding whitespace/newlines
// to continue the previous logical line.
func (l *lexer) continueLine(line, col int) bool {
	if !l.sawToken {
		l.addErrorAt(line, col, "Line continuation ',' has no previous line to continue.")
		return false
	}
	l.readChar()
	return true
}

// readInt reads an integer literal, stripping commas that appear directly
// between two digits (e.g. "1,000,000" -> "1000000").
func (l *lexer) readInt() string {
	var buf []byte
	for {
		if isDigit(l.ch) {
			buf = append(buf, l.ch)
			l.readChar()
		} else if l.ch == ',' && l.readPosition < l.inputLength && isDigit(l.input[l.readPosition]) {
			l.readChar()
		} else {
			break
		}
	}
	return string(buf)
}

// skipComment advances past a `;` comment, stopping at (not consuming) the
// terminating newline or EOF so the regular newline handling still applies.
func (l *lexer) skipComment() {
	for l.ch != '\n' && l.ch != 0 {
		l.readChar()
	}
}

type Checker = func(byte) bool

func isSpace(ch byte) bool {
	return ch == ' '
}

func isWhitespace(ch byte) bool {
	return ch == ' ' || ch == ',' || ch == '\n'
}

func isDotReceiverEnd(ch byte) bool {
	return !isWhitespace(ch) && ch != '\t' && ch != 0 &&
		ch != '(' && ch != '[' && ch != '{' &&
		ch != '\'' && ch != '`' && ch != '~' && ch != ':' && ch != '.'
}

func isSymbol(ch byte) bool {
	return !isWhitespace(ch) && ch != '\t' && ch != 0 &&
		ch != ')' && ch != ']' && ch != '}' &&
		ch != '(' && ch != '[' && ch != '{' &&
		ch != '"' && ch != '\'' && ch != '`' && ch != '~' &&
		ch != '.' && ch != ':' && ch != ';'
}

func notStringEnd(ch byte) bool {
	return ch != '"' && ch != 0
}

// readString scans a double-quoted string literal starting at the opening '"',
// decoding \n, \t, \r, \", and \\ escape sequences while preserving raw multi-line
// strings. Leaves l.ch positioned at the closing '"'.
func (l *lexer) readString(startLine, startCol int) (string, bool) {
	l.readChar() // move past opening '"'
	var buf []byte
	for l.ch != '"' && l.ch != 0 {
		if l.ch == '\\' {
			escLine, escCol := l.line, l.col
			l.readChar()
			if l.ch == 0 || (l.ch == '\n' && l.readPosition >= l.inputLength) {
				l.addErrorAt(startLine, startCol, "Unterminated string literal")
				return "", false
			}
			switch l.ch {
			case 'n':
				buf = append(buf, '\n')
			case 't':
				buf = append(buf, '\t')
			case 'r':
				buf = append(buf, '\r')
			case '"':
				buf = append(buf, '"')
			case '\\':
				buf = append(buf, '\\')
			default:
				l.addErrorAt(escLine, escCol, fmt.Sprintf("Invalid escape sequence '\\%c' in string literal", l.ch))
				return "", false
			}
			l.readChar()
			continue
		}
		buf = append(buf, l.ch)
		l.readChar()
	}
	if l.ch != '"' {
		l.addErrorAt(startLine, startCol, "Unterminated string literal")
		return "", false
	}
	return string(buf), true
}

// IsValidSymbol reports whether s is a valid lm symbol name (matching the lexer's
// symbol rules: non-empty, not starting with a digit, not nil/true/false, and all
// bytes allowed in symbols).
func IsValidSymbol(s string) bool {
	if len(s) == 0 || s == "nil" || s == "true" || s == "false" || isDigit(s[0]) {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isSymbol(s[i]) {
			return false
		}
	}
	return true
}

// IsValidKeywordName reports whether s (without the leading ':') is a valid lm
// keyword name matching the lexer's ':' scanning rules.
func IsValidKeywordName(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isSymbol(s[i]) {
			return false
		}
	}
	return true
}

func isDigit(ch byte) bool {
	return ch >= '0' && ch <= '9'
}
