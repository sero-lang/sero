package lexer

import (
	"errors"

	"github.com/sero-lang/lm/tokens"
)

var ErrEOF = errors.New("EOF")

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
	l := &lexer{
		input:       input,
		inputLength: len(input),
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

func (l *lexer) createToken(tokenType string, literal string) *tokens.Token {
	return &tokens.Token{
		Type:    tokenType,
		Line:    l.line,
		Col:     l.col,
		Literal: literal,
	}
}

func (l *lexer) read(checker Checker) string {
	position := l.position
	for checker(l.ch) {
		l.readChar()
	}
	return l.input[position:l.readPosition]
}

func (l *lexer) NextToken() *tokens.Token {
	l.skipWhitespace()

	if l.ch == '(' {
		return l.createToken(tokens.LPAREN, tokens.LPAREN)
	} else if l.ch == ')' {
		return l.createToken(tokens.RPAREN, tokens.RPAREN)
	} else if l.ch == '[' {
		return l.createToken(tokens.LBRACKET, tokens.LBRACKET)
	} else if l.ch == ']' {
		return l.createToken(tokens.RBRACKET, tokens.RBRACKET)
	} else if l.ch == '{' {
		return l.createToken(tokens.LBRACE, tokens.LBRACE)
	} else if l.ch == '}' {
		return l.createToken(tokens.RBRACE, tokens.RBRACE)
	} else if isDigit(l.ch) {
		return l.createToken(tokens.INT, l.read(isDigit))
	} else if l.ch == '"' {
		return l.createToken(tokens.STRING, l.read(notStringEnd))
	} else if l.ch == ':' {
		return l.createToken(tokens.KEYWORD, l.read(notWhitespace))
	} else if l.ch == 't' {
		if l.input[l.position:l.position+4] == "true" {
			return l.createToken(tokens.TRUE, l.read(notWhitespace))
		} else {
			return l.createToken(tokens.SYMBOL, l.read(notWhitespace))
		}
	} else if l.ch == 'f' {
		if l.input[l.position:l.position+5] == "false" {
			return l.createToken(tokens.FALSE, l.read(notWhitespace))
		} else {
			return l.createToken(tokens.SYMBOL, l.read(notWhitespace))
		}
	} else if l.ch == '\t' {
		if l.col != 0 {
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
		return l.createToken(tokens.INDENT, indents)
	} else if l.ch == '0' {
		return l.createToken(tokens.EOF, tokens.EOF)
	}

	return l.createToken(tokens.SYMBOL, l.read(notWhitespace))
}

type Checker = func(byte) bool

func isWhitespace(ch byte) bool {
	return ch == ' ' || ch == ',' || ch == '\n'
}

func notWhitespace(ch byte) bool {
	return !isWhitespace(ch)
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
