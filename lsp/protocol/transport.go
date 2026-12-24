package protocol

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
)

// Conn wraps an LSP stdio/pipe stream using Content-Length JSON-RPC 2.0 framing.
// Reads are single-consumer; writes are mutex-serialized so notifications and
// responses can be emitted concurrently without interleaving frames.
type Conn struct {
	r   *bufio.Reader
	w   io.Writer
	wmu sync.Mutex
}

// NewConn creates a framed JSON-RPC 2.0 connection over r and w.
func NewConn(r io.Reader, w io.Writer) *Conn {
	return &Conn{
		r: bufio.NewReaderSize(r, 64*1024),
		w: w,
	}
}

// ReadMessage reads the next Content-Length framed JSON-RPC message.
// Returns io.EOF cleanly when the peer closes the input stream at a frame boundary.
func (c *Conn) ReadMessage() (*Message, error) {
	contentLength := -1
	sawHeader := false

	for {
		line, err := c.r.ReadString('\n')
		if err != nil {
			if err == io.EOF && !sawHeader && line == "" {
				return nil, io.EOF
			}
			return nil, fmt.Errorf("read LSP header: %w", err)
		}
		trimmed := strings.TrimRight(line, "\r\n")
		if trimmed == "" {
			if !sawHeader {
				// Ignore stray blank lines before headers.
				continue
			}
			break
		}
		sawHeader = true
		colon := strings.IndexByte(trimmed, ':')
		if colon < 0 {
			return nil, fmt.Errorf("malformed LSP header line %q", trimmed)
		}
		name := strings.TrimSpace(trimmed[:colon])
		val := strings.TrimSpace(trimmed[colon+1:])
		if strings.EqualFold(name, "Content-Length") {
			n, parseErr := strconv.Atoi(val)
			if parseErr != nil || n < 0 {
				return nil, fmt.Errorf("invalid Content-Length %q", val)
			}
			contentLength = n
		}
	}

	if contentLength < 0 {
		return nil, fmt.Errorf("missing Content-Length header")
	}

	body := make([]byte, contentLength)
	if _, err := io.ReadFull(c.r, body); err != nil {
		return nil, fmt.Errorf("read LSP body (%d bytes): %w", contentLength, err)
	}

	var msg Message
	if err := json.Unmarshal(body, &msg); err != nil {
		return nil, fmt.Errorf("decode JSON-RPC message: %w", err)
	}
	return &msg, nil
}

// WriteRawFrame encodes payload as a Content-Length framed JSON-RPC message.
func (c *Conn) WriteRawFrame(payload []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	header := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(payload))
	if _, err := io.WriteString(c.w, header); err != nil {
		return err
	}
	_, err := c.w.Write(payload)
	return err
}

// WriteResponse sends a successful JSON-RPC 2.0 response for id.
// A nil result encodes as JSON `null` (required by JSON-RPC 2.0).
func (c *Conn) WriteResponse(id *json.RawMessage, result any) error {
	var raw json.RawMessage
	if result == nil {
		raw = json.RawMessage("null")
	} else {
		b, err := json.Marshal(result)
		if err != nil {
			return err
		}
		raw = b
	}
	resp := struct {
		JSONRPC string           `json:"jsonrpc"`
		ID      *json.RawMessage `json:"id"`
		Result  json.RawMessage  `json:"result"`
	}{
		JSONRPC: "2.0",
		ID:      id,
		Result:  raw,
	}
	b, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	return c.WriteRawFrame(b)
}

// WriteError sends a JSON-RPC 2.0 error response for id.
func (c *Conn) WriteError(id *json.RawMessage, code int, message string) error {
	resp := struct {
		JSONRPC string           `json:"jsonrpc"`
		ID      *json.RawMessage `json:"id"`
		Error   *ResponseError   `json:"error"`
	}{
		JSONRPC: "2.0",
		ID:      id,
		Error: &ResponseError{
			Code:    code,
			Message: message,
		},
	}
	b, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	return c.WriteRawFrame(b)
}

// WriteNotification sends a JSON-RPC 2.0 notification (no id).
func (c *Conn) WriteNotification(method string, params any) error {
	var raw json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return err
		}
		raw = b
	}
	notif := struct {
		JSONRPC string          `json:"jsonrpc"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params,omitempty"`
	}{
		JSONRPC: "2.0",
		Method:  method,
		Params:  raw,
	}
	b, err := json.Marshal(notif)
	if err != nil {
		return err
	}
	return c.WriteRawFrame(b)
}
