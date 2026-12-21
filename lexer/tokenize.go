package lexer

import "github.com/sero-lang/sero/tokens"

// Tokenize scans input with span tracking and FilePath enabled, returning all
// tokens (excluding the trailing EOF token) and any lexer errors encountered.
// On a lexer error it advances past the offending byte and continues scanning so
// editor tooling still receives tokens for the remainder of the file.
func Tokenize(input, filePath string) ([]*tokens.Token, []*LexerError) {
	return tokenize(input, filePath, false)
}

// TokenizeWithTrivia behaves like Tokenize and additionally emits COMMENT tokens
// for ordinary `;` comments and a SHEBANG token for a line-1 `#!...` shebang.
func TokenizeWithTrivia(input, filePath string) ([]*tokens.Token, []*LexerError) {
	return tokenize(input, filePath, true)
}

func tokenize(input, filePath string, emitTrivia bool) ([]*tokens.Token, []*LexerError) {
	l := newLexer(input, filePath, 1, true, emitTrivia)
	var out []*tokens.Token
	for {
		prevPos := l.position
		tok := l.NextToken()
		if tok == nil {
			if l.ch == 0 {
				break
			}
			if l.position == prevPos || l.ch == '\t' {
				l.readChar()
			}
			continue
		}
		if tok.Type == tokens.EOF {
			break
		}
		out = append(out, tok)
	}
	return out, l.Errors()
}
