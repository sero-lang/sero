package lexer

import (
	"fmt"
	"strings"

	"github.com/sero-lang/sero/tokens"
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
	input            string
	inputLength      int
	filePath         string
	trackSpans       bool
	emitTrivia       bool
	position         int
	readPosition     int
	line             int
	col              int
	prevLine         int
	prevCol          int
	ch               byte
	indentLevel      int
	delimStack       []byte
	sawToken         bool
	lineHasToken     bool
	afterIndent      bool
	lastIndentSpaces int
	pendingShebang   *tokens.Token
	errors           []*LexerError
}

// NewLexer creates a Lexer for input with 1-based line numbering starting at line 1.
func NewLexer(input string) Lexer {
	return NewLexerWithStartLine(input, 1)
}

// NewLexerWithStartLine creates a Lexer whose line numbers start at startLine
// (used by the REPL so diagnostics match cumulative `[line]` prompt numbers).
func NewLexerWithStartLine(input string, startLine int) Lexer {
	return newLexer(input, "", startLine, false, false)
}

// NewLexerWithFile creates a Lexer that stamps FilePath, EndLine, and EndCol on
// every emitted token (used by the LSP and file-aware parsers).
func NewLexerWithFile(input, filePath string, startLine int) Lexer {
	return newLexer(input, filePath, startLine, true, false)
}

func newLexer(input, filePath string, startLine int, trackSpans, emitTrivia bool) *lexer {
	if startLine < 1 {
		startLine = 1
	}
	normalizedInput := fmt.Sprintf("%s\n", input)
	l := &lexer{
		input:        normalizedInput,
		filePath:     filePath,
		trackSpans:   trackSpans,
		emitTrivia:   emitTrivia,
		line:         startLine,
		col:          0,
		position:     0,
		readPosition: 0,
		inputLength:  len(normalizedInput),
	}
	l.readChar()
	// Skip (or capture as SHEBANG trivia) an optional leading shebang line (#!...) at byte 0.
	if l.ch == '#' && l.readPosition < l.inputLength && l.input[l.readPosition] == '!' {
		if l.emitTrivia {
			shebangLine, shebangCol, shebangStart := l.line, l.col, l.position
			l.skipComment()
			l.pendingShebang = l.finishToken(&tokens.Token{
				Type:    tokens.SHEBANG,
				Line:    shebangLine,
				Col:     shebangCol,
				Literal: l.input[shebangStart:l.position],
			})
		} else {
			l.skipComment()
		}
	}
	return l
}

func (l *lexer) finishToken(tok *tokens.Token) *tokens.Token {
	if l.trackSpans {
		tok.FilePath = l.filePath
		if tok.Type == tokens.EOF {
			tok.EndLine = tok.Line
			tok.EndCol = tok.Col
		} else {
			tok.EndLine = l.prevLine
			tok.EndCol = l.prevCol + 1
		}
	}
	return tok
}

func (l *lexer) addErrorAt(line, col int, err string) {
	l.errors = append(l.errors, &LexerError{Line: line, Col: col, Error: err})
}

func (l *lexer) Errors() []*LexerError {
	return l.errors
}

func (l *lexer) readChar() {
	l.prevLine = l.line
	l.prevCol = l.col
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

func (l *lexer) inDelims() bool {
	return len(l.delimStack) > 0
}

func (l *lexer) topDelim() byte {
	if len(l.delimStack) == 0 {
		return 0
	}
	return l.delimStack[len(l.delimStack)-1]
}

func (l *lexer) pushDelim(ch byte) {
	l.delimStack = append(l.delimStack, ch)
}

func (l *lexer) popDelim() {
	if len(l.delimStack) > 0 {
		l.delimStack = l.delimStack[:len(l.delimStack)-1]
	}
}

// isDocCommentStart reports whether the lexer is positioned at an exact `;;`
// (two semicolons, not three or more `;;;`+).
func (l *lexer) isDocCommentStart() bool {
	return l.ch == ';' &&
		l.readPosition < l.inputLength && l.input[l.readPosition] == ';' &&
		(l.readPosition+1 >= l.inputLength || l.input[l.readPosition+1] != ';')
}

// NextToken scans and returns the next token from the input stream.
// At column 1 outside delimiters ()[]{}, handles 4-space INDENT emission, `;` line
// comments, line-leading `;;` doc comments, and leading-`,` line continuation.
// Inside `{...}`, line-leading `;;` also emits DOC_COMMENT for struct field docs.
// Lexer errors are recorded on the lexer (retrieve via Errors()) rather than returned.
func (l *lexer) NextToken() *tokens.Token {
	if l.pendingShebang != nil {
		tok := l.pendingShebang
		l.pendingShebang = nil
		return tok
	}
	for {
		// Skip newlines; inside delimiters ()[]{} or past column 1 also skip spaces and commas.
		for l.ch == '\n' || ((l.col > 1 || l.inDelims()) && (l.ch == ' ' || l.ch == ',')) {
			if l.ch == '\n' {
				l.lineHasToken = false
			} else if l.ch == ',' {
				l.lineHasToken = true
			}
			l.readChar()
		}
		// `;` starts a line comment, except line-leading exact `;;` outside ()/[] which is a doc comment.
		if l.ch == ';' {
			if !l.inDelims() && (l.col == 1 || l.afterIndent) && l.isDocCommentStart() {
				indentSpaces := 0
				if l.afterIndent {
					indentSpaces = l.lastIndentSpaces
					l.afterIndent = false
				} else {
					l.indentLevel = 0
				}
				return l.readDocComment(indentSpaces)
			}
			if l.topDelim() == '{' && !l.lineHasToken && l.isDocCommentStart() {
				return l.readDocComment(l.col - 1)
			}
			l.afterIndent = false
			if l.emitTrivia {
				return l.readComment()
			}
			l.skipComment()
			continue
		}
		// At column 1 outside delimiters, a leading comma continues the previous line.
		if l.col == 1 && !l.inDelims() && l.ch == ',' {
			l.afterIndent = false
			if !l.continueLine(l.line, l.col) {
				return nil
			}
			l.lineHasToken = true
			continue
		}
		// At column 1 outside delimiters, leading spaces are indentation (unless blank or ',').
		if l.col == 1 && !l.inDelims() && l.ch == ' ' {
			startLine, startCol := l.line, l.col
			spaces := l.read(isSpace)
			if l.ch == '\n' || l.ch == 0 {
				continue
			}
			// An indented ordinary comment-only line is treated as blank and never emits an INDENT.
			// Line-leading exact `;;` doc comments validate and emit INDENT like any other form.
			if l.ch == ';' && !l.isDocCommentStart() {
				if l.emitTrivia {
					return l.readComment()
				}
				l.skipComment()
				continue
			}
			if l.ch == ',' {
				if !l.continueLine(l.line, l.col) {
					return nil
				}
				l.lineHasToken = true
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
			l.afterIndent = true
			l.lastIndentSpaces = len(spaces)
			return l.finishToken(&tokens.Token{
				Type:    tokens.INDENT,
				Line:    startLine,
				Col:     startCol,
				Literal: spaces,
			})
		}
		break
	}
	l.afterIndent = false

	if l.col == 1 && !l.inDelims() && l.ch != 0 {
		l.indentLevel = 0
	}

	token := tokens.Token{
		Line: l.line,
		Col:  l.col,
	}

	if l.ch == '(' {
		l.pushDelim('(')
		token.Type = tokens.LPAREN
		token.Literal = tokens.LPAREN
	} else if l.ch == ')' {
		l.popDelim()
		token.Type = tokens.RPAREN
		token.Literal = tokens.RPAREN
	} else if l.ch == '[' {
		l.pushDelim('[')
		token.Type = tokens.LBRACKET
		token.Literal = tokens.LBRACKET
	} else if l.ch == ']' {
		l.popDelim()
		token.Type = tokens.RBRACKET
		token.Literal = tokens.RBRACKET
	} else if l.ch == '{' {
		l.pushDelim('{')
		token.Type = tokens.LBRACE
		token.Literal = tokens.LBRACE
	} else if l.ch == '}' {
		l.popDelim()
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
	} else if isDigit(l.ch) || (l.ch == '-' && l.readPosition < l.inputLength && isDigit(l.input[l.readPosition])) {
		lit, isFloat := l.readNumber()
		if isFloat {
			token.Type = tokens.FLOAT
		} else {
			token.Type = tokens.INT
		}
		token.Literal = lit
		l.sawToken = true
		l.lineHasToken = true
		return l.finishToken(&token)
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
		l.lineHasToken = true
		return l.finishToken(&token)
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

		if l.ch == 'N' && len(l.input) >= l.position+3 && l.input[l.position:l.position+3] == "Nil" && isKeywordEnd(l.position+3) {
			token.Type = tokens.NIL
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
		l.lineHasToken = true
		return l.finishToken(&token)
	}

	if token.Type != tokens.EOF {
		l.sawToken = true
		l.lineHasToken = true
	}
	l.readChar()
	return l.finishToken(&token)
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

// readNumber reads an integer or float literal (optional leading '-', digit
// grouping ',' directly between two digits, optional fractional '.<digits>',
// and optional scientific exponent '[eE][+-]?<digits>').
// Requires digits on both sides of '.' so `3.+`, `3.to_float`, and `.fn` remain unambiguous.
func (l *lexer) readNumber() (string, bool) {
	var buf []byte
	isFloat := false
	if l.ch == '-' {
		buf = append(buf, '-')
		l.readChar()
	}
	readDigits := func() {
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
	}
	readDigits()
	// Fractional part: '.' immediately followed by a digit (never `3.+` or `3.abs`).
	if l.ch == '.' && l.readPosition < l.inputLength && isDigit(l.input[l.readPosition]) {
		isFloat = true
		buf = append(buf, '.')
		l.readChar()
		readDigits()
	}
	// Scientific notation: [eE][+-]?<digit>+
	if l.ch == 'e' || l.ch == 'E' {
		expPos := l.readPosition
		if expPos < l.inputLength && (l.input[expPos] == '+' || l.input[expPos] == '-') {
			expPos++
		}
		if expPos < l.inputLength && isDigit(l.input[expPos]) {
			isFloat = true
			buf = append(buf, l.ch)
			l.readChar()
			if l.ch == '+' || l.ch == '-' {
				buf = append(buf, l.ch)
				l.readChar()
			}
			readDigits()
		}
	}
	return string(buf), isFloat
}

// skipComment advances past a `;` comment, stopping at (not consuming) the
// terminating newline or EOF so the regular newline handling still applies.
func (l *lexer) skipComment() {
	for l.ch != '\n' && l.ch != 0 {
		l.readChar()
	}
}

// readComment scans an ordinary `;` comment into a COMMENT trivia token,
// stopping before the terminating newline or EOF.
func (l *lexer) readComment() *tokens.Token {
	startLine, startCol, startPos := l.line, l.col, l.position
	l.skipComment()
	return l.finishToken(&tokens.Token{
		Type:    tokens.COMMENT,
		Line:    startLine,
		Col:     startCol,
		Literal: l.input[startPos:l.position],
	})
}

// readDocComment scans one or more consecutive line-leading exact `;;` lines at
// indentSpaces, stripping `;;` and at most one leading space per line, and joining
// them with '\n'. Stops at (not consuming) the terminating newline or EOF.
func (l *lexer) readDocComment(indentSpaces int) *tokens.Token {
	startLine, startCol := l.line, l.col
	var lines []string
	for {
		// Consume ";;"
		l.readChar()
		l.readChar()
		// Strip at most one leading space after ";;"
		if l.ch == ' ' {
			l.readChar()
		}
		textStart := l.position
		for l.ch != '\n' && l.ch != 0 {
			l.readChar()
		}
		lines = append(lines, l.input[textStart:l.position])

		if !l.nextLineContinuesDocComment(indentSpaces) {
			break
		}
		// Consume '\n' and the matching leading indent spaces.
		l.readChar()
		for i := 0; i < indentSpaces; i++ {
			l.readChar()
		}
	}
	l.sawToken = true
	l.lineHasToken = true
	return l.finishToken(&tokens.Token{
		Type:    tokens.DOC_COMMENT,
		Line:    startLine,
		Col:     startCol,
		Literal: strings.Join(lines, "\n"),
	})
}

func (l *lexer) nextLineContinuesDocComment(indentSpaces int) bool {
	if l.ch != '\n' {
		return false
	}
	p := l.readPosition
	if p+indentSpaces+2 > l.inputLength {
		return false
	}
	for i := 0; i < indentSpaces; i++ {
		if l.input[p+i] != ' ' {
			return false
		}
	}
	if l.input[p+indentSpaces] != ';' || l.input[p+indentSpaces+1] != ';' {
		return false
	}
	if p+indentSpaces+2 < l.inputLength && l.input[p+indentSpaces+2] == ';' {
		return false
	}
	return true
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

// IsValidSymbol reports whether s is a valid sero symbol name (matching the lexer's
// symbol rules: non-empty, not starting with a digit, not Nil/true/false, and all
// bytes allowed in symbols).
func IsValidSymbol(s string) bool {
	if len(s) == 0 || s == "Nil" || s == "true" || s == "false" || isDigit(s[0]) {
		return false
	}
	if s[0] == '-' && len(s) > 1 && isDigit(s[1]) {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isSymbol(s[i]) {
			return false
		}
	}
	return true
}

// IsValidKeywordName reports whether s (without the leading ':') is a valid sero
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
