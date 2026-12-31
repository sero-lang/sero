package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/sero-lang/sero/lexer"
	"github.com/sero-lang/sero/lsp/protocol"
	"github.com/sero-lang/sero/parser"
	"github.com/sero-lang/sero/pkgmgr"
	"github.com/sero-lang/sero/tokens"
)

var xdnLocPattern = regexp.MustCompile(`^(?:.*?:)?(\d+):(\d+):\s*(.+)$`)

// AnalyzeXDN validates a `.xdn` file (`pkg.xdn`, `pkg.lock.xdn`, or generic XDN)
// and builds a FileIndex carrying diagnostics, line index, and lexer trivia tokens.
func AnalyzeXDN(filePath, content string) *FileIndex {
	li := protocol.NewLineIndex(content)
	toks, lexErrs := lexer.TokenizeWithTrivia(content, filePath)
	idx := &FileIndex{
		FilePath:  filePath,
		IsXDN:     true,
		Tokens:    toks,
		LineIndex: li,
	}

	for _, le := range lexErrs {
		idx.Diagnostics = append(idx.Diagnostics, Diag{
			FilePath: filePath,
			Line:     le.Line,
			Col:      le.Col,
			EndLine:  le.Line,
			EndCol:   le.Col + 1,
			Severity: protocol.SeverityError,
			Source:   "sero-xdn",
			Message:  le.Error,
		})
	}

	p := parser.NewParserWithFile(content, filePath)
	p.Parse()
	if len(p.Errors) > 0 {
		for _, pe := range p.Errors {
			d := Diag{
				FilePath: filePath,
				Severity: protocol.SeverityError,
				Source:   "sero-xdn",
				Message:  strings.TrimSpace(pe.Error),
			}
			if pe.Token != nil {
				d.Line = pe.Token.Line
				d.Col = pe.Token.Col
				d.EndLine = pe.Token.EndLine
				d.EndCol = pe.Token.EndCol
				if pe.Token.Literal != "" {
					d.Message = fmt.Sprintf("%s %s", strings.TrimSpace(pe.Error), pe.Token.Literal)
				}
			}
			idx.Diagnostics = append(idx.Diagnostics, d)
		}
		return idx
	}

	base := filepath.Base(filePath)
	dir := filepath.Dir(filePath)
	switch base {
	case pkgmgr.ManifestFile:
		manifest, err := pkgmgr.ParseManifest(content, filePath)
		if err != nil {
			idx.Diagnostics = append(idx.Diagnostics, parseXDNErrorToDiags(filePath, err)...)
			return idx
		}
		// Cross-check `main` entrypoint and relative `:path` dependency targets exist on disk.
		if manifest.Main != "" {
			target := filepath.Join(dir, filepath.FromSlash(manifest.Main))
			if _, statErr := os.Stat(target); statErr != nil {
				line, col, endCol := findStringTokenPos(toks, manifest.Main)
				idx.Diagnostics = append(idx.Diagnostics, Diag{
					FilePath: filePath,
					Line:     line,
					Col:      col,
					EndLine:  line,
					EndCol:   endCol,
					Severity: protocol.SeverityWarning,
					Source:   "sero-xdn",
					Message:  fmt.Sprintf("main entrypoint %q does not exist on disk", manifest.Main),
				})
			}
		}
		checkDepPaths := func(deps []pkgmgr.DepSpec) {
			for _, dep := range deps {
				if dep.Path == "" {
					continue
				}
				target := filepath.Join(dir, filepath.FromSlash(dep.Path))
				if info, statErr := os.Stat(target); statErr != nil || !info.IsDir() {
					line, col, endCol := findStringTokenPos(toks, dep.Path)
					idx.Diagnostics = append(idx.Diagnostics, Diag{
						FilePath: filePath,
						Line:     line,
						Col:      col,
						EndLine:  line,
						EndCol:   endCol,
						Severity: protocol.SeverityWarning,
						Source:   "sero-xdn",
						Message:  fmt.Sprintf("local dependency :path %q for %q does not exist on disk", dep.Path, dep.Alias),
					})
				}
			}
		}
		checkDepPaths(manifest.Deps)
		checkDepPaths(manifest.DevDeps)
		for _, rep := range manifest.Replace {
			if rep.Target.Path == "" {
				continue
			}
			target := filepath.Join(dir, filepath.FromSlash(rep.Target.Path))
			if info, statErr := os.Stat(target); statErr != nil || !info.IsDir() {
				line, col, endCol := findStringTokenPos(toks, rep.Target.Path)
				idx.Diagnostics = append(idx.Diagnostics, Diag{
					FilePath: filePath,
					Line:     line,
					Col:      col,
					EndLine:  line,
					EndCol:   endCol,
					Severity: protocol.SeverityWarning,
					Source:   "sero-xdn",
					Message:  fmt.Sprintf("replace :path %q does not exist on disk", rep.Target.Path),
				})
			}
		}

	case pkgmgr.LockFile:
		if _, err := pkgmgr.ParseLockfile(content, filePath); err != nil {
			idx.Diagnostics = append(idx.Diagnostics, parseXDNErrorToDiags(filePath, err)...)
		}

	case pkgmgr.AppFile:
		if _, err := pkgmgr.ParseAppManifest(content, filePath); err != nil {
			idx.Diagnostics = append(idx.Diagnostics, parseXDNErrorToDiags(filePath, err)...)
		}
	}

	return idx
}

func parseXDNErrorToDiags(filePath string, err error) []Diag {
	lines := strings.Split(strings.TrimSpace(err.Error()), "\n")
	out := make([]Diag, 0, len(lines))
	for _, raw := range lines {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		d := Diag{
			FilePath: filePath,
			Line:     1,
			Col:      1,
			EndLine:  1,
			EndCol:   1,
			Severity: protocol.SeverityError,
			Source:   "sero-xdn",
			Message:  raw,
		}
		if m := xdnLocPattern.FindStringSubmatch(raw); m != nil {
			if ln, e1 := strconv.Atoi(m[1]); e1 == nil && ln > 0 {
				d.Line = ln
				d.EndLine = ln
			}
			if cl, e2 := strconv.Atoi(m[2]); e2 == nil && cl > 0 {
				d.Col = cl
				d.EndCol = cl + 1
			}
			d.Message = strings.TrimSpace(m[3])
		}
		out = append(out, d)
	}
	return out
}

func findStringTokenPos(toks []*tokens.Token, value string) (line, col, endCol int) {
	for _, tok := range toks {
		if tok.Type == tokens.STRING && tok.Literal == value {
			return tok.Line, tok.Col, tok.EndCol
		}
	}
	return 1, 1, 1
}
