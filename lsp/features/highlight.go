package features

import (
	"fmt"
	"sort"

	"github.com/sero-lang/sero/lsp/protocol"
	"github.com/sero-lang/sero/lsp/workspace"
)

// DocumentHighlight returns all same-file occurrences of the symbol under pos,
// distinguishing declarations/updates (HighlightWrite) from reads (HighlightRead).
func DocumentHighlight(fi *workspace.FileIndex, pos protocol.Position) []protocol.DocumentHighlight {
	if fi == nil || fi.LineIndex == nil || fi.IsXDN {
		return nil
	}
	targetID := symbolIDAt(fi, pos)
	if targetID == "" {
		return nil
	}

	seen := make(map[string]bool)
	var out []protocol.DocumentHighlight
	add := func(rng protocol.Range, kind protocol.DocumentHighlightKind) {
		key := fmt.Sprintf("%d:%d:%d:%d", rng.Start.Line, rng.Start.Character, rng.End.Line, rng.End.Character)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, protocol.DocumentHighlight{
			Range: rng,
			Kind:  kind,
		})
	}

	for _, d := range fi.Defs {
		if d.ID == targetID && d.Token != nil {
			add(fi.LineIndex.TokenToRange(d.Token), protocol.HighlightWrite)
		}
	}
	for _, r := range fi.Refs {
		if r.ID == targetID && r.Token != nil {
			kind := protocol.HighlightRead
			if r.IsWrite {
				kind = protocol.HighlightWrite
			}
			add(memberSubRange(fi.LineIndex, r.Token, r.Kind), kind)
		}
	}
	for _, m := range fi.MacroRefs {
		if m.ID == targetID && m.Token != nil {
			add(memberSubRange(fi.LineIndex, m.Token, 0), protocol.HighlightRead)
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Range.Start.Line != out[j].Range.Start.Line {
			return out[i].Range.Start.Line < out[j].Range.Start.Line
		}
		return out[i].Range.Start.Character < out[j].Range.Start.Character
	})
	return out
}

func symbolIDAt(fi *workspace.FileIndex, pos protocol.Position) workspace.SymbolID {
	if m := fi.MacroRefAt(pos); m != nil {
		return m.ID
	}
	if d := fi.DefAt(pos); d != nil {
		return d.ID
	}
	if r := fi.RefAt(pos); r != nil {
		return r.ID
	}
	return ""
}
