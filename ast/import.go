package ast

import (
	"fmt"
	"path"
	"strings"

	"github.com/sero-lang/sero/tokens"
)

type Import struct {
	Token   *tokens.Token
	Package String
	Imports *List
}

func (f *Import) TokenLiteral() string {
	return "import"
}

func (f *Import) String() string {
	return "import"
}

func (f *Import) GetToken() *tokens.Token {
	return f.Token
}

// ParsedImport represents a validated `import` form shared across Phase 1
// (macro expansion), Phase 2 (typechecking), and Phase 3 (runtime evaluation).
//
// Supported forms:
//   - `import core/os`                   -> binds final segment `os`
//   - `import web/router r`              -> binds explicit alias `r`
//   - `import web/router [get post]`     -> selectively binds exports
//   - `import "./utils"`                 -> file-relative import, binds `utils`
//   - `import "../shared" s`             -> file-relative import, binds `s`
//   - `import "./helpers" [fmt_err]`     -> file-relative selective import
type ParsedImport struct {
	RawPath        string
	IsRelative     bool
	DefaultBinding string
	PathNode       Node
	Alias          string
	AliasNode      Node
	Selective      []*Symbol
	HasSelective   bool
}

// BindingName returns the module binding name when this import binds the module
// itself (explicit alias, or final-segment default when unaliased / empty vector).
// Returns "" for non-empty selective imports.
func (p *ParsedImport) BindingName() string {
	if p.HasSelective && len(p.Selective) > 0 {
		return ""
	}
	if p.Alias != "" {
		return p.Alias
	}
	return p.DefaultBinding
}

// ParseImportForm validates and parses the argument list of `(import ...)`.
func ParseImportForm(rest *List) (*ParsedImport, *tokens.Token, error) {
	if rest == nil || len(rest.Value) < 1 {
		return nil, nil, fmt.Errorf("import requires a module name")
	}
	if len(rest.Value) > 2 {
		return nil, rest.Value[2].GetToken(), fmt.Errorf("import expects at most 2 arguments, got %d", len(rest.Value))
	}

	pathNode := rest.Value[0]
	pi := &ParsedImport{PathNode: pathNode}

	switch n := pathNode.(type) {
	case *Symbol:
		raw := n.Value
		if raw == "" || strings.HasPrefix(raw, "/") || strings.HasSuffix(raw, "/") {
			return nil, n.GetToken(), fmt.Errorf("invalid module path %q", raw)
		}
		segs := strings.Split(raw, "/")
		for _, seg := range segs {
			if seg == "" || seg == "." || seg == ".." {
				return nil, n.GetToken(), fmt.Errorf("invalid module path %q", raw)
			}
		}
		pi.RawPath = raw
		pi.IsRelative = false
		pi.DefaultBinding = segs[len(segs)-1]

	case *String:
		raw := n.Value
		if !strings.HasPrefix(raw, "./") && !strings.HasPrefix(raw, "../") {
			return nil, n.GetToken(), fmt.Errorf("quoted import path %q must be relative (start with './' or '../')", raw)
		}
		if strings.ContainsAny(raw, "\\\r\n\t") {
			return nil, n.GetToken(), fmt.Errorf("invalid relative import path %q", raw)
		}
		cleaned := path.Clean(raw)
		base := path.Base(cleaned)
		if base == "" || base == "." || base == ".." || base == "/" {
			return nil, n.GetToken(), fmt.Errorf("relative import path %q must end with a module directory name", raw)
		}
		pi.RawPath = raw
		pi.IsRelative = true
		pi.DefaultBinding = base

	default:
		return nil, pathNode.GetToken(), fmt.Errorf("import path must be a module symbol or relative path string, got %T", pathNode)
	}

	if len(rest.Value) == 2 {
		switch second := rest.Value[1].(type) {
		case *Symbol:
			if strings.Contains(second.Value, "/") {
				return nil, second.GetToken(), fmt.Errorf("import alias %q must not contain '/'", second.Value)
			}
			pi.Alias = second.Value
			pi.AliasNode = second
		case *Vector:
			pi.HasSelective = true
			pi.AliasNode = second
			pi.Selective = make([]*Symbol, 0, len(second.Value))
			for _, elem := range second.Value {
				sym, ok := elem.(*Symbol)
				if !ok {
					return nil, elem.GetToken(), fmt.Errorf("selective import entry must be a symbol, got %T", elem)
				}
				pi.Selective = append(pi.Selective, sym)
			}
		default:
			return nil, second.GetToken(), fmt.Errorf("Expected a symbol or a vector of symbols, got %T", second)
		}
	}

	return pi, nil, nil
}
