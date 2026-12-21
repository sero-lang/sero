// Package tokens defines the token type constants produced by the lexer and the
// Token struct (Type, Line, Col, EndLine, EndCol, Literal, FilePath) that every
// AST node keeps for source locations in error messages and editor tooling.
//
// EndLine (1-based inclusive) and EndCol (1-based exclusive) are populated when
// lexing with span tracking enabled (lexer.NewLexerWithFile / lexer.Tokenize)
// and are 0 when unset. COMMENT and SHEBANG trivia tokens are emitted only when
// requested via lexer.TokenizeWithTrivia.
//
// Only true, false and nil have dedicated literal token types. All type names
// (Int, Str, List, ...) and every other bare word lex as SYMBOL and are resolved
// uniformly from the environment.
package tokens
