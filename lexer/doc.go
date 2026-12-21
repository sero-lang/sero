// Package lexer turns sero source text into tokens.Token values. It is a byte-based
// lexer created with NewLexer, NewLexerWithStartLine (used by the REPL so
// diagnostics carry cumulative line numbers), or NewLexerWithFile (used by the
// LSP and file-aware parsers to populate FilePath, EndLine, and EndCol).
// Tokenize and TokenizeWithTrivia capture a full token stream with error recovery.
//
// # Indentation
//
// IndentWidth (4 spaces) is one indent level, and an indent may only grow by one
// level at a time. At the start of a line the lexer emits an INDENT token whose
// literal encodes the level; the parser turns each level into a nested list.
// Tabs outside string literals are rejected. Inside delimiters ( ) [ ] { },
// leading spaces are plain whitespace.
//
// # Commas
//
// Outside delimiters, ',' is purely formatting:
//   - A leading ',' (after any spaces) swallows the preceding newline/indent and
//     continues the innermost open list of the previous logical line without
//     emitting INDENT (lenient indentation). A leading ',' with no previous token
//     is an error: "Line continuation ',' has no previous line to continue.".
//   - A mid-line ',' is whitespace; a trailing ',' does not continue a line.
//   - A ',' directly between two digits is a digit-grouping separator and is
//     stripped (1,000 → 1000, [1,2,3] → [123]).
//
// # Numbers
//
// Decimal integers and IEEE 754 floats (with optional leading `-` directly before
// a digit, `,` digit grouping inside integer parts, required digits on both sides
// of `.`, and scientific notation like `1e5`, `-1.5E-3`) produce INT and FLOAT
// tokens. Bare `-` remains a valid symbol (e.g. `Int.-`), while `-<digit>` is
// reserved for negative numeric literals.
//
// # Comments & Doc Comments
//
// ';' starts a line comment outside string literals, running to end of line
// (closing delimiters included, so "(+ 1 2 ; add)" is an unclosed paren).
// Comments are dropped by skipComment; comment-only lines behave like blank lines
// and never emit INDENT. ';' also terminates a symbol. A leading '#!...' shebang
// line at byte 0 is likewise skipped while preserving line numbers.
//
// Line-leading exact `;;` (two semicolons, not `;;;`+) emits a DOC_COMMENT token
// when at column 1 or valid 4-space indent outside ()[]{}, and when line-leading
// inside `{...}` struct blocks. Consecutive `;;` lines at the same indent merge
// into one token (stripping `;;` and at most one leading space per line, joined
// with '\n'). Single `;`, `;;;`+, trailing `;;`, and `;;` inside `()` / `[]`
// remain ordinary ignored comments.
//
// Errors are collected (Errors()) rather than returned.
//
// File map:
//
//	lexer.go      lexer state, NextToken, indentation, continuation, comments, char classes
//	tokenize.go   Tokenize and TokenizeWithTrivia full-stream helpers with error recovery
package lexer
