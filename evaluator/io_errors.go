package evaluator

import (
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"syscall"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

func ioErrPairType() *ast.VecLiteralType {
	tok := &tokens.Token{Type: "builtin", Literal: "IoErrPair"}
	return &ast.VecLiteralType{
		Token:       tok,
		ElementType: []ast.TypeAsserter{ast.AStrType, ast.AStrType},
	}
}

func makeIoErrPair(tag, detail string) *ast.Vector {
	tok := &tokens.Token{Type: tokens.LBRACKET, Literal: tokens.LBRACKET}
	return &ast.Vector{
		Token: tok,
		Value: []ast.Node{strNode(tag), strNode(detail)},
		Type:  ioErrPairType(),
	}
}

// mapGoIOError classifies a Go I/O or network error into a canonical
// `(tag, detail)` pair decoded by core/io.__to_io_error into `enum IoError`.
func mapGoIOError(err error) (string, string) {
	if err == nil {
		return "other", ""
	}
	msg := err.Error()
	switch {
	case errors.Is(err, io.EOF):
		return "eof", msg
	case errors.Is(err, io.ErrUnexpectedEOF):
		return "unexpected_eof", msg
	case errors.Is(err, os.ErrNotExist), errors.Is(err, syscall.ENOENT):
		return "not_found", msg
	case errors.Is(err, os.ErrPermission), errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM):
		return "permission_denied", msg
	case errors.Is(err, os.ErrDeadlineExceeded):
		return "timed_out", msg
	case errors.Is(err, syscall.EPIPE):
		return "broken_pipe", msg
	case errors.Is(err, syscall.ECONNREFUSED):
		return "conn_refused", msg
	case errors.Is(err, syscall.ECONNRESET):
		return "conn_reset", msg
	case errors.Is(err, syscall.EADDRINUSE):
		return "addr_in_use", msg
	case errors.Is(err, net.ErrClosed), errors.Is(err, os.ErrClosed):
		return "closed", msg
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "timed_out", msg
	}
	lower := strings.ToLower(msg)
	if strings.Contains(lower, "use of closed") {
		return "closed", msg
	}
	return "other", msg
}

func ioErrorResult(err error) ast.Node {
	tag, detail := mapGoIOError(err)
	return ast.ErrorValue(makeIoErrPair(tag, detail))
}
