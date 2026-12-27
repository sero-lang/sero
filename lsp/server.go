package lsp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/sero-lang/sero/lsp/features"
	"github.com/sero-lang/sero/lsp/protocol"
	"github.com/sero-lang/sero/lsp/workspace"
)

// Server implements Sero's LSP 3.17 JSON-RPC 2.0 language server over stdio/pipes.
type Server struct {
	conn          *protocol.Conn
	ws            *workspace.Workspace
	logger        *log.Logger
	debounceDelay time.Duration

	mu          sync.Mutex
	initialized bool
	shutdown    bool
	inFlight    map[string]context.CancelFunc
	debounce    map[string]*time.Timer
	published   map[string]bool // paths that have active non-empty diagnostics
}

// ServerOption configures a Server instance.
type ServerOption func(*Server)

// WithLogger attaches a debug logger (must never write to LSP stdout).
func WithLogger(l *log.Logger) ServerOption {
	return func(s *Server) { s.logger = l }
}

// WithDebounce overrides the didChange diagnostic debounce window (default 150ms).
func WithDebounce(d time.Duration) ServerOption {
	return func(s *Server) { s.debounceDelay = d }
}

// NewServer constructs a Server wired to r/w.
func NewServer(r io.Reader, w io.Writer, opts ...ServerOption) *Server {
	s := &Server{
		conn:          protocol.NewConn(r, w),
		ws:            workspace.New(),
		debounceDelay: 150 * time.Millisecond,
		inFlight:      make(map[string]context.CancelFunc),
		debounce:      make(map[string]*time.Timer),
		published:     make(map[string]bool),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s
}

func (s *Server) logf(format string, args ...any) {
	if s.logger != nil {
		s.logger.Printf(format, args...)
	}
}

// Serve runs the JSON-RPC 2.0 message loop until `exit` or EOF.
// Returns exit code 0 on clean shutdown+exit, or 1 if `exit` arrives before `shutdown`.
func (s *Server) Serve(ctx context.Context) int {
	defer s.cancelAllTimers()

	for {
		msg, err := s.conn.ReadMessage()
		if err != nil {
			if err == io.EOF {
				return 0
			}
			s.logf("transport read error: %v", err)
			return 1
		}

		if msg.Method == "exit" {
			s.mu.Lock()
			clean := s.shutdown
			s.mu.Unlock()
			if clean {
				return 0
			}
			return 1
		}

		if msg.Method == "$/cancelRequest" {
			s.handleCancel(msg.Params)
			continue
		}

		if msg.IsNotification() {
			s.handleNotification(ctx, msg)
			continue
		}

		if msg.IsRequest() {
			s.handleRequest(ctx, msg)
		}
	}
}

func (s *Server) cancelAllTimers() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, t := range s.debounce {
		t.Stop()
		delete(s.debounce, k)
	}
	for k, cancel := range s.inFlight {
		cancel()
		delete(s.inFlight, k)
	}
}

func (s *Server) handleCancel(params json.RawMessage) {
	var cp protocol.CancelParams
	if err := json.Unmarshal(params, &cp); err != nil {
		return
	}
	key := strings.TrimSpace(string(cp.ID))
	s.mu.Lock()
	cancel, ok := s.inFlight[key]
	s.mu.Unlock()
	if ok {
		cancel()
	}
}

func (s *Server) handleNotification(ctx context.Context, msg *protocol.Message) {
	s.logf("<- notification %s", msg.Method)
	switch msg.Method {
	case "initialized":
		// Nothing required immediately; workspace files index lazily or on save.

	case "textDocument/didOpen":
		var p protocol.DidOpenTextDocumentParams
		if err := json.Unmarshal(msg.Params, &p); err != nil {
			return
		}
		path := protocol.URIToPath(p.TextDocument.URI)
		affected := s.ws.DidOpen(ctx, path, p.TextDocument.Version, p.TextDocument.Text)
		s.publishDiagnosticsForFiles(ctx, affected)

	case "textDocument/didChange":
		var p protocol.DidChangeTextDocumentParams
		if err := json.Unmarshal(msg.Params, &p); err != nil {
			return
		}
		path := protocol.URIToPath(p.TextDocument.URI)
		text, ok := s.applyContentChanges(path, p.ContentChanges)
		if !ok {
			return
		}
		s.ws.SetOverlay(path, p.TextDocument.Version, text)
		s.scheduleDebouncedDiagnostics(ctx, path)

	case "textDocument/didSave":
		var p protocol.DidSaveTextDocumentParams
		if err := json.Unmarshal(msg.Params, &p); err != nil {
			return
		}
		path := protocol.URIToPath(p.TextDocument.URI)
		s.stopDebounceTimer(path)
		affected := s.ws.DidSave(ctx, path, p.Text)
		s.publishDiagnosticsForFiles(ctx, affected)

	case "textDocument/didClose":
		var p protocol.DidCloseTextDocumentParams
		if err := json.Unmarshal(msg.Params, &p); err != nil {
			return
		}
		path := protocol.URIToPath(p.TextDocument.URI)
		s.stopDebounceTimer(path)
		affected := s.ws.DidClose(ctx, path)
		s.publishDiagnosticsForFiles(ctx, affected)

	case "workspace/didChangeWatchedFiles":
		var p protocol.DidChangeWatchedFilesParams
		if err := json.Unmarshal(msg.Params, &p); err != nil {
			return
		}
		paths := make([]string, 0, len(p.Changes))
		for _, ev := range p.Changes {
			paths = append(paths, protocol.URIToPath(ev.URI))
		}
		affected := s.ws.DidChangeWatchedFiles(ctx, paths)
		s.publishDiagnosticsForFiles(ctx, affected)
	}
}

func (s *Server) applyContentChanges(path string, changes []protocol.TextDocumentContentChangeEvent) (string, bool) {
	if len(changes) == 0 {
		return "", false
	}
	cur, _ := s.ws.DocumentContent(path)
	for _, ch := range changes {
		if ch.Range == nil {
			cur = ch.Text
			continue
		}
		li := protocol.NewLineIndex(cur)
		startOff := li.PositionToOffset(ch.Range.Start)
		endOff := li.PositionToOffset(ch.Range.End)
		if startOff > len(cur) {
			startOff = len(cur)
		}
		if endOff > len(cur) {
			endOff = len(cur)
		}
		if endOff < startOff {
			endOff = startOff
		}
		cur = cur[:startOff] + ch.Text + cur[endOff:]
	}
	return cur, true
}

func (s *Server) stopDebounceTimer(path string) {
	s.mu.Lock()
	if t, ok := s.debounce[path]; ok {
		t.Stop()
		delete(s.debounce, path)
	}
	s.mu.Unlock()
}

func (s *Server) scheduleDebouncedDiagnostics(ctx context.Context, path string) {
	if s.debounceDelay <= 0 {
		affected := s.ws.ReanalyzeChanged(ctx, path)
		s.publishDiagnosticsForFiles(ctx, affected)
		return
	}
	s.mu.Lock()
	if old, ok := s.debounce[path]; ok {
		old.Stop()
	}
	s.debounce[path] = time.AfterFunc(s.debounceDelay, func() {
		if ctx.Err() != nil {
			return
		}
		affected := s.ws.ReanalyzeChanged(ctx, path)
		s.publishDiagnosticsForFiles(ctx, affected)
	})
	s.mu.Unlock()
}

func (s *Server) publishDiagnosticsForFiles(ctx context.Context, paths []string) {
	for _, p := range paths {
		fi := s.ws.FileIndex(ctx, p)
		diags := features.Diagnostics(fi)
		uri := protocol.PathToURI(s.ws.ClientPath(p))

		// Avoid emitting empty diagnostics for untouched closed files that never had diagnostics.
		s.mu.Lock()
		hadPrev := s.published[p]
		isOpen := s.ws.IsOpen(p)
		if len(diags) > 0 {
			s.published[p] = true
		} else {
			delete(s.published, p)
		}
		s.mu.Unlock()

		if len(diags) == 0 && !hadPrev && !isOpen {
			continue
		}

		params := protocol.PublishDiagnosticsParams{
			URI:         uri,
			Diagnostics: diags,
		}
		if ver, ok := s.ws.Version(p); ok {
			v := ver
			params.Version = &v
		}
		if err := s.conn.WriteNotification("textDocument/publishDiagnostics", params); err != nil {
			s.logf("publishDiagnostics error: %v", err)
		}
	}
}

func (s *Server) handleRequest(parentCtx context.Context, msg *protocol.Message) {
	s.logf("<- request %s (id=%s)", msg.Method, string(*msg.ID))

	idKey := strings.TrimSpace(string(*msg.ID))
	reqCtx, cancel := context.WithCancel(parentCtx)
	s.mu.Lock()
	s.inFlight[idKey] = cancel
	s.mu.Unlock()
	defer func() {
		cancel()
		s.mu.Lock()
		delete(s.inFlight, idKey)
		s.mu.Unlock()
	}()

	result, respErr := s.dispatchRequest(reqCtx, msg.Method, msg.Params)
	if reqCtx.Err() != nil {
		_ = s.conn.WriteError(msg.ID, protocol.CodeRequestCancelled, "request cancelled")
		return
	}
	if respErr != nil {
		_ = s.conn.WriteError(msg.ID, respErr.Code, respErr.Message)
		return
	}
	if err := s.conn.WriteResponse(msg.ID, result); err != nil {
		s.logf("write response error for %s: %v", msg.Method, err)
	}
}

func (s *Server) dispatchRequest(ctx context.Context, method string, params json.RawMessage) (any, *protocol.ResponseError) {
	switch method {
	case "initialize":
		var p protocol.InitializeParams
		if len(params) > 0 {
			if err := json.Unmarshal(params, &p); err != nil {
				return nil, &protocol.ResponseError{Code: protocol.CodeInvalidParams, Message: err.Error()}
			}
		}
		var roots []string
		for _, f := range p.WorkspaceFolders {
			if f.URI != "" {
				roots = append(roots, protocol.URIToPath(f.URI))
			}
		}
		if len(roots) == 0 && p.RootURI != "" {
			roots = append(roots, protocol.URIToPath(p.RootURI))
		}
		if len(roots) == 0 && p.RootPath != "" {
			roots = append(roots, p.RootPath)
		}
		s.ws.SetRoots(roots)
		s.mu.Lock()
		s.initialized = true
		s.mu.Unlock()
		return protocol.InitializeResult{
			Capabilities: protocol.ServerCapabilities{
				PositionEncoding: "utf-16",
				TextDocumentSync: &protocol.TextDocumentSyncOptions{
					OpenClose: true,
					Change:    protocol.SyncFull,
					Save:      &protocol.SaveOptions{IncludeText: true},
				},
				HoverProvider: true,
				CompletionProvider: &protocol.CompletionOptions{
					TriggerCharacters: []string{".", "/", ":"},
				},
				SignatureHelpProvider: &protocol.SignatureHelpOptions{
					TriggerCharacters:   []string{" ", "(", "["},
					RetriggerCharacters: []string{" "},
				},
				DefinitionProvider:        true,
				ReferencesProvider:        true,
				DocumentHighlightProvider: true,
				DocumentSymbolProvider:    true,
				RenameProvider: &protocol.RenameOptions{
					PrepareProvider: true,
				},
				SemanticTokensProvider: &protocol.SemanticTokensOptions{
					Legend: protocol.SemanticTokensLegend{
						TokenTypes:     features.SemanticTokenTypes,
						TokenModifiers: features.SemanticTokenModifiers,
					},
					Full: true,
				},
				InlayHintProvider: true,
			},
			ServerInfo: &protocol.ServerInfo{
				Name:    "sero-lsp",
				Version: "0.1.0",
			},
		}, nil

	case "shutdown":
		s.mu.Lock()
		s.shutdown = true
		s.mu.Unlock()
		return nil, nil

	case "textDocument/semanticTokens/full":
		var p protocol.SemanticTokensParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &protocol.ResponseError{Code: protocol.CodeInvalidParams, Message: err.Error()}
		}
		fi := s.ws.FileIndex(ctx, protocol.URIToPath(p.TextDocument.URI))
		return features.SemanticTokens(fi), nil

	case "textDocument/hover":
		var p protocol.HoverParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &protocol.ResponseError{Code: protocol.CodeInvalidParams, Message: err.Error()}
		}
		fi := s.ws.FileIndex(ctx, protocol.URIToPath(p.TextDocument.URI))
		return features.Hover(fi, p.Position), nil

	case "textDocument/definition":
		var p protocol.DefinitionParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &protocol.ResponseError{Code: protocol.CodeInvalidParams, Message: err.Error()}
		}
		fi := s.ws.FileIndex(ctx, protocol.URIToPath(p.TextDocument.URI))
		return features.Definition(ctx, s.ws, fi, p.Position), nil

	case "textDocument/completion":
		var p protocol.CompletionParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &protocol.ResponseError{Code: protocol.CodeInvalidParams, Message: err.Error()}
		}
		fi := s.ws.FileIndex(ctx, protocol.URIToPath(p.TextDocument.URI))
		return features.Completion(ctx, s.ws, fi, p.Position), nil

	case "textDocument/documentSymbol":
		var p protocol.DocumentSymbolParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &protocol.ResponseError{Code: protocol.CodeInvalidParams, Message: err.Error()}
		}
		fi := s.ws.FileIndex(ctx, protocol.URIToPath(p.TextDocument.URI))
		return features.DocumentSymbols(fi), nil

	case "textDocument/signatureHelp":
		var p protocol.SignatureHelpParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &protocol.ResponseError{Code: protocol.CodeInvalidParams, Message: err.Error()}
		}
		fi := s.ws.FileIndex(ctx, protocol.URIToPath(p.TextDocument.URI))
		return features.SignatureHelp(ctx, s.ws, fi, p.Position), nil

	case "textDocument/references":
		var p protocol.ReferenceParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &protocol.ResponseError{Code: protocol.CodeInvalidParams, Message: err.Error()}
		}
		fi := s.ws.FileIndex(ctx, protocol.URIToPath(p.TextDocument.URI))
		return features.References(ctx, s.ws, fi, p.Position, p.Context.IncludeDeclaration), nil

	case "textDocument/prepareRename":
		var p protocol.PrepareRenameParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &protocol.ResponseError{Code: protocol.CodeInvalidParams, Message: err.Error()}
		}
		fi := s.ws.FileIndex(ctx, protocol.URIToPath(p.TextDocument.URI))
		res, err := features.PrepareRename(ctx, s.ws, fi, p.Position)
		if err != nil {
			return nil, &protocol.ResponseError{Code: protocol.CodeRequestFailed, Message: err.Error()}
		}
		return res, nil

	case "textDocument/rename":
		var p protocol.RenameParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &protocol.ResponseError{Code: protocol.CodeInvalidParams, Message: err.Error()}
		}
		fi := s.ws.FileIndex(ctx, protocol.URIToPath(p.TextDocument.URI))
		edit, err := features.Rename(ctx, s.ws, fi, p.Position, p.NewName)
		if err != nil {
			return nil, &protocol.ResponseError{Code: protocol.CodeRequestFailed, Message: err.Error()}
		}
		return edit, nil

	case "textDocument/documentHighlight":
		var p protocol.DocumentHighlightParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &protocol.ResponseError{Code: protocol.CodeInvalidParams, Message: err.Error()}
		}
		fi := s.ws.FileIndex(ctx, protocol.URIToPath(p.TextDocument.URI))
		return features.DocumentHighlight(fi, p.Position), nil

	case "textDocument/inlayHint":
		var p protocol.InlayHintParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &protocol.ResponseError{Code: protocol.CodeInvalidParams, Message: err.Error()}
		}
		fi := s.ws.FileIndex(ctx, protocol.URIToPath(p.TextDocument.URI))
		return features.InlayHints(fi, p.Range), nil

	default:
		return nil, &protocol.ResponseError{
			Code:    protocol.CodeMethodNotFound,
			Message: fmt.Sprintf("unsupported LSP method %q", method),
		}
	}
}
