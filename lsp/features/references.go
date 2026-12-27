package features

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/sero-lang/sero/lsp/protocol"
	"github.com/sero-lang/sero/lsp/workspace"
)

// References implements `textDocument/references`, searching the lexical scope
// (for locals/aliases/type params) or the full workspace index (for module defs,
// types, enum variants, protocol + impl methods, inherent methods, and struct `:keyword` fields).
func References(
	ctx context.Context,
	ws *workspace.Workspace,
	fi *workspace.FileIndex,
	pos protocol.Position,
	includeDeclaration bool,
) []protocol.Location {
	if fi == nil || fi.LineIndex == nil || fi.IsXDN {
		return []protocol.Location{}
	}
	targetID := symbolIDAt(fi, pos)
	if targetID == "" {
		return []protocol.Location{}
	}

	var files []*workspace.FileIndex
	if isFileLocalSymbolID(targetID) {
		files = []*workspace.FileIndex{fi}
	} else if ws != nil {
		files = ws.AllWorkspaceFileIndexes(ctx)
		// Ensure current file is included even if outside workspace roots (standalone script).
		hasSelf := false
		for _, f := range files {
			if f.FilePath == fi.FilePath {
				hasSelf = true
				break
			}
		}
		if !hasSelf {
			files = append(files, fi)
		}
	} else {
		files = []*workspace.FileIndex{fi}
	}

	seen := make(map[string]bool)
	var out []protocol.Location
	add := func(filePath string, rng protocol.Range) {
		uriPath := filePath
		if ws != nil {
			uriPath = ws.ClientPath(filePath)
		}
		uri := protocol.PathToURI(uriPath)
		key := fmt.Sprintf("%s:%d:%d:%d:%d", uri, rng.Start.Line, rng.Start.Character, rng.End.Line, rng.End.Character)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, protocol.Location{URI: uri, Range: rng})
	}

	for _, f := range files {
		if f == nil || f.LineIndex == nil {
			continue
		}
		if includeDeclaration {
			for _, d := range f.Defs {
				if d.ID == targetID && d.Token != nil {
					add(f.FilePath, f.LineIndex.TokenToRange(d.Token))
				}
			}
		}
		for _, r := range f.Refs {
			if r.ID == targetID && r.Token != nil {
				add(f.FilePath, memberSubRange(f.LineIndex, r.Token, r.Kind))
			}
		}
		for _, m := range f.MacroRefs {
			if m.ID == targetID && m.Token != nil {
				add(f.FilePath, memberSubRange(f.LineIndex, m.Token, 0))
			}
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].URI != out[j].URI {
			return out[i].URI < out[j].URI
		}
		if out[i].Range.Start.Line != out[j].Range.Start.Line {
			return out[i].Range.Start.Line < out[j].Range.Start.Line
		}
		return out[i].Range.Start.Character < out[j].Range.Start.Character
	})
	return out
}

func isFileLocalSymbolID(id workspace.SymbolID) bool {
	s := string(id)
	return strings.HasPrefix(s, "local:") ||
		strings.HasPrefix(s, "alias:") ||
		strings.HasPrefix(s, "tparam:")
}
