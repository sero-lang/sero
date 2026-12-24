// Package protocol implements stdlib-only JSON-RPC 2.0 Content-Length framing,
// typed LSP 3.17 protocol structures, file URI helpers, and 1-based byte column
// <-> 0-based UTF-16 LSP position conversion.
//
// File map:
//
//	doc.go           package overview and file map
//	encoding.go      LineIndex, byte-col <-> UTF-16 Position conversion, TokenToRange, PathToURI/URIToPath
//	types.go         JSON-RPC 2.0 and LSP 3.17 request/response/notification structs & constants
//	transport.go     Content-Length framed JSON-RPC 2.0 Conn reader/writer
//	protocol_test.go unit tests for framing, UTF-16/emoji positions, URI conversion, and types
package protocol
