package features

import (
	"fmt"

	"github.com/sero-lang/sero/lsp/protocol"
	"github.com/sero-lang/sero/lsp/workspace"
)

// Diagnostics converts all diagnostics recorded in fi into UTF-16 LSP Diagnostics.
func Diagnostics(fi *workspace.FileIndex) []protocol.Diagnostic {
	if fi == nil || len(fi.Diagnostics) == 0 {
		return []protocol.Diagnostic{}
	}
	seen := make(map[string]bool, len(fi.Diagnostics))
	out := make([]protocol.Diagnostic, 0, len(fi.Diagnostics))
	for _, d := range fi.Diagnostics {
		line := d.Line
		col := d.Col
		if line <= 0 {
			line = 1
		}
		if col <= 0 {
			col = 1
		}
		endLine := d.EndLine
		endCol := d.EndCol
		if endLine <= 0 || endCol <= 0 {
			endLine = line
			endCol = col + 1
		}
		rng := fi.LineIndex.ByteSpanToRange(line, col, endLine, endCol)
		if rng.Start == rng.End {
			// Ensure a visible 1-character squiggle when end == start.
			rng.End.Character++
		}
		key := fmt.Sprintf("%d:%d:%d:%d:%s", rng.Start.Line, rng.Start.Character, rng.End.Line, rng.End.Character, d.Message)
		if seen[key] {
			continue
		}
		seen[key] = true
		sev := d.Severity
		if sev == 0 {
			sev = protocol.SeverityError
		}
		src := d.Source
		if src == "" {
			src = "sero"
		}
		out = append(out, protocol.Diagnostic{
			Range:    rng,
			Severity: sev,
			Source:   src,
			Message:  d.Message,
		})
	}
	return out
}
