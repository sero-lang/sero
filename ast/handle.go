package ast

import (
	"fmt"

	"github.com/sero-lang/sero/tokens"
)

// AHandleType is the module-private opaque handle type injected into native
// stdlib preloaders (core/fs, core/net, core/tls, core/http) so nominal types
// like `type File __Handle` or `type TcpConn __Handle` hold live Go handles
// without exposing raw IDs, allowing zero-value forgery, or polluting root env.
var AHandleType = &HandleType{Token: &tokens.Token{Type: "builtin", Literal: "__Handle"}}

// HandleType represents an opaque Go-backed native resource handle.
type HandleType struct {
	Token *tokens.Token
}

func (h *HandleType) String() string          { return "__Handle" }
func (h *HandleType) TokenLiteral() string    { return "__Handle" }
func (h *HandleType) GetToken() *tokens.Token { return h.Token }
func (h *HandleType) SetType(TypeAsserter)    {}
func (h *HandleType) GetType() TypeAsserter   { return h }
func (h *HandleType) AssertType(node Node) (Node, error) {
	if hv, ok := node.(*HandleValue); ok {
		return hv, nil
	}
	return nil, fmt.Errorf("expected native handle, got %s", DescribeValueType(node))
}
func (h *HandleType) ConstructType(Node) error {
	return fmt.Errorf("cannot construct opaque native handle directly")
}
func (h *HandleType) ZeroValue() Node { return nil }

// HandleValue wraps an opaque Go-managed resource (e.g. *os.File, net.Conn,
// *http.Client) inside a nominal sero type (`File`, `TcpConn`, `Client`).
type HandleValue struct {
	Token  *tokens.Token
	Kind   string
	Handle any
}

func NewHandleValue(kind string, handle any) *HandleValue {
	return &HandleValue{
		Token:  &tokens.Token{Type: "builtin", Literal: "<" + kind + ">"},
		Kind:   kind,
		Handle: handle,
	}
}

func (v *HandleValue) TokenLiteral() string { return v.String() }
func (v *HandleValue) String() string {
	if v.Kind != "" {
		return "<" + v.Kind + ">"
	}
	return "<handle>"
}
func (v *HandleValue) GetToken() *tokens.Token { return v.Token }
func (v *HandleValue) SetType(TypeAsserter)    {}
func (v *HandleValue) GetType() TypeAsserter   { return AHandleType }
