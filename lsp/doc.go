// Package lsp implements Sero's built-in Language Server Protocol (LSP 3.17)
// server (`sero lsp`), JSON-RPC 2.0 dispatch, debouncing, and grammar/editor
// integration tests.
//
// Subpackages:
//
//	lsp/protocol   stdlib-only JSON-RPC 2.0 Content-Length framing, LSP 3.17 structs, UTF-16 encoding
//	lsp/workspace  VFS overlays, pkg.xdn root/graph cache, read-only core/ materialization, pure sandbox analyzer, FileIndex
//	lsp/features   LSP capability handlers (diagnostics, semantic tokens, hover, definition, completion, symbols, signature help, references, rename, highlight, inlay hints)
//
// File map:
//
//	doc.go                package overview & file map
//	cli.go                `sero lsp [--stdio] [--log <file>]` CLI entrypoint
//	server.go             JSON-RPC 2.0 method dispatch, didChange debouncing, $/cancelRequest
//	server_test.go        end-to-end JSON-RPC stdio/pipe integration tests across all capabilities
//	grammar_sync_test.go  keeps editors/vscode TextMate grammars synced with ast.SpecialForms and evaluator.CorePreludeNames
package lsp
