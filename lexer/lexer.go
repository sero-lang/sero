package lexer

import (
	"fmt"
	"regexp"

	"github.com/sero-lang/lm/tokens"
)

type Lexer interface {
	NextToken() *tokens.Token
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
	errors       []*LexerError
}

func NewLexer(input string) Lexer {
	normalizedInput := fmt.Sprintf("%s\n", input)

	re := regexp.MustCompile(`\t+\n`)
	normalizedInput = re.ReplaceAllString(normalizedInput, "\n")
	l := &lexer{
		input:        normalizedInput,
		line:         1,
		col:          0,
		position:     0,
		readPosition: 0,
		inputLength:  len(normalizedInput),
	}
	l.readChar()
	return l
}

func (l *lexer) addError(err string) {
	l.errors = append(l.errors, &LexerError{Line: l.line, Col: l.col, Error: err})
}

func (l *lexer) skipWhitespace() {
	for isWhitespace(l.ch) {
		l.readChar()
	}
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

func (l *lexer) NextToken() *tokens.Token {
	l.skipWhitespace()

	token := tokens.Token{
		Line: l.line,
		Col:  l.col,
	}

	if l.ch == '(' {
		token.Type = tokens.LPAREN
		token.Literal = tokens.LPAREN
	} else if l.ch == ')' {
		token.Type = tokens.RPAREN
		token.Literal = tokens.RPAREN
	} else if l.ch == '[' {
		token.Type = tokens.LBRACKET
		token.Literal = tokens.LBRACKET
	} else if l.ch == ']' {
		token.Type = tokens.RBRACKET
		token.Literal = tokens.RBRACKET
	} else if l.ch == '{' {
		token.Type = tokens.LBRACE
		token.Literal = tokens.LBRACE
	} else if l.ch == '}' {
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
		token.Literal = l.read(isDigit)
		return &token
	} else if l.ch == '.' {
		l.readChar()
		if l.ch != '.' {
			l.addError("Expected .")
			return nil
		}
		token.Type = tokens.SPREAD
		token.Literal = tokens.SPREAD
	} else if l.ch == '"' {
		l.readChar()
		token.Type = tokens.STRING
		token.Literal = l.read(notStringEnd)
		// even though we stoped at " and didn't capture it, we do want to move past it
	} else if l.ch == ':' {
		token.Type = tokens.KEYWORD
		token.Literal = l.read(isSymbol)
		return &token
	} else if l.ch == '\t' {
		if l.col != 1 {
			l.addError("Invalid indent. Indent must not mix with other constructs.")
			return nil
		}
		indents := l.read(isIndent)
		curIndentLevel := len(indents)
		indentLevelDiff := curIndentLevel - l.indentLevel
		if indentLevelDiff >= 0 {
			if indentLevelDiff > 1 {
				l.addError("Invalid increase in indent level. Should increase by 1.")
				return nil
			}
			if indentLevelDiff == 1 {
				l.indentLevel += 1
			}
		} else {
			l.indentLevel += indentLevelDiff
		}
		token.Type = tokens.INDENT
		token.Literal = indents
		return &token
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

		if l.ch == 'n' && len(l.input) >= l.position+3 && l.input[l.position:l.position+3] == "nil" && isKeywordEnd(l.position+3) {
			token.Type = tokens.NIL
			token.Literal = l.read(isSymbol)
		} else if l.ch == 't' && len(l.input) >= l.position+4 && l.input[l.position:l.position+4] == "true" && isKeywordEnd(l.position+4) {
			token.Type = tokens.TRUE
			token.Literal = l.read(isSymbol)
		} else if l.ch == 'f' && len(l.input) >= l.position+5 && l.input[l.position:l.position+5] == "false" && isKeywordEnd(l.position+5) {
			token.Type = tokens.FALSE
			token.Literal = l.read(isSymbol)
		} else if l.ch == 'I' && len(l.input) >= l.position+3 && l.input[l.position:l.position+3] == "Int" && isKeywordEnd(l.position+3) {
			token.Type = tokens.INT_TYPE
			token.Literal = l.read(isSymbol)
		} else if l.ch == 'S' && len(l.input) >= l.position+3 && l.input[l.position:l.position+3] == "Str" && isKeywordEnd(l.position+3) {
			token.Type = tokens.STRING_TYPE
			token.Literal = l.read(isSymbol)
		} else if l.ch == 'B' && len(l.input) >= l.position+4 && l.input[l.position:l.position+4] == "Bool" && isKeywordEnd(l.position+4) {
			token.Type = tokens.BOOL_TYPE
			token.Literal = l.read(isSymbol)
		} else if l.ch == 'N' && len(l.input) >= l.position+3 && l.input[l.position:l.position+3] == "Nil" && isKeywordEnd(l.position+3) {
			token.Type = tokens.NIL_TYPE
			token.Literal = l.read(isSymbol)
		} else {
			token.Type = tokens.SYMBOL
			token.Literal = l.read(isSymbol)
		}
		return &token
	}

	l.readChar()
	return &token
}

type Checker = func(byte) bool

func isWhitespace(ch byte) bool {
	return ch == ' ' || ch == ',' || ch == '\n'
}

func isSymbol(ch byte) bool {
	return !isWhitespace(ch) && ch != ')' && ch != ']' && ch != '}'
}

func notStringEnd(ch byte) bool {
	return ch != '"'
}

func isDigit(ch byte) bool {
	return ch >= '0' && ch <= '9'
}

func isIndent(ch byte) bool {
	return ch == '\t'
}
