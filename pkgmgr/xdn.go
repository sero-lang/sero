package pkgmgr

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
)

func parseXDN(src, filePath string) (*ast.List, error) {
	p := parser.NewParser(src)
	p.Parse()
	if len(p.Errors) > 0 {
		msgs := make([]string, 0, len(p.Errors))
		for _, pe := range p.Errors {
			msg := strings.TrimSpace(pe.String())
			if filePath != "" {
				msg = filePath + ": " + msg
			}
			msgs = append(msgs, msg)
		}
		return nil, fmt.Errorf("%s", strings.Join(msgs, "\n"))
	}
	return p.Program, nil
}

func xdnErr(filePath string, node ast.Node, format string, args ...any) error {
	msg := fmt.Sprintf(format, args...)
	var line, col int
	if node != nil {
		if tok := node.GetToken(); tok != nil {
			line, col = tok.Line, tok.Col
		}
	}
	switch {
	case filePath != "" && line > 0:
		return fmt.Errorf("%s:%d:%d: %s", filePath, line, col, msg)
	case filePath != "":
		return fmt.Errorf("%s: %s", filePath, msg)
	case line > 0:
		return fmt.Errorf("%d:%d: %s", line, col, msg)
	default:
		return fmt.Errorf("%s", msg)
	}
}

func sortedStructKeys(s *ast.Struct) []string {
	keys := make([]string, 0, len(s.Entries))
	for k := range s.Entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// formatXDNString formats s as a Sero double-quoted string literal using only
// the escape sequences decoded by lexer.readString (\n, \r, \t, \", \\).
func formatXDNString(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteByte(s[i])
		}
	}
	b.WriteByte('"')
	return b.String()
}
