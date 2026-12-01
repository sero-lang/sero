// Package tokens defines the token type constants produced by the lexer and the
// Token struct (Type, Line, Col, Literal, FilePath) that every AST node keeps for
// source locations in error messages.
//
// Only true, false and nil have dedicated literal token types. All type names
// (Int, Str, List, ...) and every other bare word lex as SYMBOL and are resolved
// uniformly from the environment.
package tokens
