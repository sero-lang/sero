// Package parser turns lexer tokens into an AST. Parse wraps the whole program in
// a single (do ...) list stored in Parser.Program. Errors are collected in
// Parser.Errors (ParserError, printed as "Parser error at L:C: msg literal\n")
// rather than returned. Use NewParserWithFile to populate FilePath, EndLine, and
// EndCol on every AST token for editor tooling.
//
// Structure rules:
//   - A token at column 1 starts a new top-level list (the parser inserts a
//     phony empty INDENT token carrying that token's Line:Col).
//   - A deeper INDENT opens a nested list: every indent level is a list, so
//     "quote\n    1" parses as (quote (1)).
//   - ( ) is a classic list, [ ] an ast.Vector, { } an ast.Struct (keys must be
//     keywords).
//   - 'x becomes (' x) and `(...) becomes (` (...)). ~ is a plain symbol and ..
//     is ast.Spread.
//   - Postfix dots: x.y becomes the selector list (. x y) (parsePostfixDots).
//   - Doc comments: DOC_COMMENT outside `{ }` lowers to the plain list
//     `(doc "...")`; inside `{ }` it attaches to the following `:keyword` field
//     on ast.StructField.Doc.
//
// File map:
//
//	parser.go   Parser, ParserError, indent/classic lists, vectors, structs, dots
package parser
