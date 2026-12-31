package lsp

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/sero-lang/sero/lsp/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testLSPClient struct {
	t      *testing.T
	conn   *protocol.Conn
	nextID int
}

func (c *testLSPClient) notify(method string, params any) {
	c.t.Helper()
	require.NoError(c.t, c.conn.WriteNotification(method, params))
}

func (c *testLSPClient) call(method string, params any) (json.RawMessage, *protocol.ResponseError) {
	c.t.Helper()
	c.nextID++
	id := json.RawMessage(jsonInt(c.nextID))
	rawParams, err := json.Marshal(params)
	require.NoError(c.t, err)
	req := struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params,omitempty"`
	}{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  rawParams,
	}
	b, err := json.Marshal(req)
	require.NoError(c.t, err)
	require.NoError(c.t, c.conn.WriteRawFrame(b))

	for {
		msg, err := c.conn.ReadMessage()
		require.NoError(c.t, err)
		if msg.ID != nil && string(*msg.ID) == string(id) {
			return msg.Result, msg.Error
		}
	}
}

func (c *testLSPClient) waitForDiagnostics(uri protocol.DocumentURI) protocol.PublishDiagnosticsParams {
	c.t.Helper()
	for {
		msg, err := c.conn.ReadMessage()
		require.NoError(c.t, err)
		if msg.Method == "textDocument/publishDiagnostics" {
			var p protocol.PublishDiagnosticsParams
			require.NoError(c.t, json.Unmarshal(msg.Params, &p))
			if p.URI == uri {
				return p
			}
		}
	}
}

func jsonInt(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestServerEndToEndJSONRPC(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pkg.xdn"), []byte("name \"e2e\"\nuri \"https://example.com/e2e\"\n"), 0o644))

	clientToSrvR, clientToSrvW := io.Pipe()
	srvToClientR, srvToClientW := io.Pipe()

	srv := NewServer(clientToSrvR, srvToClientW, WithDebounce(0))
	exitCh := make(chan int, 1)
	go func() {
		exitCh <- srv.Serve(context.Background())
	}()

	client := &testLSPClient{
		t:    t,
		conn: protocol.NewConn(srvToClientR, clientToSrvW),
	}

	// 1. Initialize handshake.
	initRaw, initErr := client.call("initialize", protocol.InitializeParams{
		RootURI: protocol.PathToURI(dir),
	})
	require.Nil(t, initErr)
	var initRes protocol.InitializeResult
	require.NoError(t, json.Unmarshal(initRaw, &initRes))
	assert.Equal(t, "utf-16", initRes.Capabilities.PositionEncoding)
	assert.True(t, initRes.Capabilities.HoverProvider)
	assert.True(t, initRes.Capabilities.DefinitionProvider)
	assert.True(t, initRes.Capabilities.InlayHintProvider)
	assert.True(t, initRes.Capabilities.DocumentHighlightProvider)
	require.NotNil(t, initRes.Capabilities.SemanticTokensProvider)
	client.notify("initialized", map[string]any{})

	// 2. Open a file with a type error -> receives publishDiagnostics!
	filePath := filepath.Join(dir, "main.sr")
	fileURI := protocol.PathToURI(filePath)
	badCode := "anno inc [Int] Int\ndefn inc [x]\n    \"oops\"\n\ndef y (inc 1)\n"
	client.notify("textDocument/didOpen", protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        fileURI,
			LanguageID: "sero",
			Version:    1,
			Text:       badCode,
		},
	})
	diag1 := client.waitForDiagnostics(fileURI)
	require.Len(t, diag1.Diagnostics, 1)
	assert.Contains(t, diag1.Diagnostics[0].Message, "return type mismatch")

	// 3. Fix via didChange -> diagnostics clear!
	goodCode := ";; Adds one.\nanno inc [Int] Int\ndefn inc [x]\n    x.+ 1\n\ndef y (inc 1)\n"
	client.notify("textDocument/didChange", protocol.DidChangeTextDocumentParams{
		TextDocument: protocol.VersionedTextDocumentIdentifier{URI: fileURI, Version: 2},
		ContentChanges: []protocol.TextDocumentContentChangeEvent{
			{Text: goodCode},
		},
	})
	diag2 := client.waitForDiagnostics(fileURI)
	assert.Empty(t, diag2.Diagnostics)

	// 4. Hover on `inc` call on line 5 -> returns anno signature + ;; doc!
	hoverRaw, hoverErr := client.call("textDocument/hover", protocol.HoverParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: fileURI},
			Position:     protocol.Position{Line: 5, Character: 8},
		},
	})
	require.Nil(t, hoverErr)
	var hoverRes protocol.Hover
	require.NoError(t, json.Unmarshal(hoverRaw, &hoverRes))
	assert.Contains(t, hoverRes.Contents.Value, "anno inc [Int] Int")
	assert.Contains(t, hoverRes.Contents.Value, "Adds one.")

	// 5. Semantic tokens!
	tokRaw, tokErr := client.call("textDocument/semanticTokens/full", protocol.SemanticTokensParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: fileURI},
	})
	require.Nil(t, tokErr)
	var tokRes protocol.SemanticTokens
	require.NoError(t, json.Unmarshal(tokRaw, &tokRes))
	assert.NotEmpty(t, tokRes.Data)

	// 6. Inlay hints -> `y` gets `: Int`!
	hintRaw, hintErr := client.call("textDocument/inlayHint", protocol.InlayHintParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: fileURI},
		Range: protocol.Range{
			Start: protocol.Position{Line: 0, Character: 0},
			End:   protocol.Position{Line: 10, Character: 0},
		},
	})
	require.Nil(t, hintErr)
	var hints []protocol.InlayHint
	require.NoError(t, json.Unmarshal(hintRaw, &hints))
	require.Len(t, hints, 1)
	assert.Equal(t, ": Int", hints[0].Label)

	// 7. Clean shutdown + exit -> exit code 0!
	_, shutErr := client.call("shutdown", nil)
	require.Nil(t, shutErr)
	client.notify("exit", nil)
	_ = clientToSrvW.Close()

	code := <-exitCh
	assert.Equal(t, 0, code)
}

func TestServerSymlinkedWorkspaceDiagnostics(t *testing.T) {
	realDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(realDir, "pkg.xdn"), []byte("name \"sym_e2e\"\nuri \"https://example.com/sym_e2e\"\n"), 0o644))

	linkBase := t.TempDir()
	linkDir := filepath.Join(linkBase, "sym-root")
	require.NoError(t, os.Symlink(realDir, linkDir))

	clientToSrvR, clientToSrvW := io.Pipe()
	srvToClientR, srvToClientW := io.Pipe()

	srv := NewServer(clientToSrvR, srvToClientW, WithDebounce(0))
	exitCh := make(chan int, 1)
	go func() {
		exitCh <- srv.Serve(context.Background())
	}()

	client := &testLSPClient{
		t:    t,
		conn: protocol.NewConn(srvToClientR, clientToSrvW),
	}

	_, initErr := client.call("initialize", protocol.InitializeParams{
		RootURI: protocol.PathToURI(linkDir),
	})
	require.Nil(t, initErr)
	client.notify("initialized", map[string]any{})

	// Unsaved file opened through symlinked path must receive diagnostics on the exact client URI.
	filePath := filepath.Join(linkDir, "main.sr")
	fileURI := protocol.PathToURI(filePath)
	badCode := "anno inc [Int] Int\ndefn inc [x]\n    \"oops\"\n"
	client.notify("textDocument/didOpen", protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        fileURI,
			LanguageID: "sero",
			Version:    1,
			Text:       badCode,
		},
	})
	diag1 := client.waitForDiagnostics(fileURI)
	require.Len(t, diag1.Diagnostics, 1)
	assert.Contains(t, diag1.Diagnostics[0].Message, "return type mismatch")

	goodCode := "anno inc [Int] Int\ndefn inc [x]\n    x.+ 1\n"
	client.notify("textDocument/didChange", protocol.DidChangeTextDocumentParams{
		TextDocument: protocol.VersionedTextDocumentIdentifier{URI: fileURI, Version: 2},
		ContentChanges: []protocol.TextDocumentContentChangeEvent{
			{Text: goodCode},
		},
	})
	diag2 := client.waitForDiagnostics(fileURI)
	assert.Empty(t, diag2.Diagnostics)

	_, shutErr := client.call("shutdown", nil)
	require.Nil(t, shutErr)
	client.notify("exit", nil)
	_ = clientToSrvW.Close()
	assert.Equal(t, 0, <-exitCh)
}
