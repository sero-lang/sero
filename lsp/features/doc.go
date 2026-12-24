// Package features implements all LSP 3.17 capability handlers over workspace
// FileIndex snapshots for `sero lsp`.
//
// File map:
//
//	doc.go              package overview and file map
//	diagnostics.go      lex/parse/macro/type/xdn diagnostics -> LSP Diagnostic
//	semantic_tokens.go  lexer trivia + semantic index -> LSP delta-encoded tokens
//	hover.go            inferred types, anno signatures, struct/enum previews, ;; Markdown docs
//	symbols.go          textDocument/documentSymbol hierarchical outline
//	highlight.go        textDocument/documentHighlight same-file read/write occurrences
//	inlay_hints.go      textDocument/inlayHint inferred types on def/let/fn/match bindings
//	definition.go       textDocument/definition across locals, modules, workspace, and core cache
//	completion.go       textDocument/completion with transient cursor splicing (., /, :, import, scope)
//	signature_help.go   textDocument/signatureHelp enclosing call target & active param index
//	references.go       textDocument/references lexical & workspace-wide references
//	rename.go           textDocument/prepareRename & textDocument/rename atomic workspace edits
//	features_test.go    unit & integration tests for every LSP capability
package features
