package features

import (
	"fmt"
	"sort"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/lsp/protocol"
	"github.com/sero-lang/sero/lsp/workspace"
	"github.com/sero-lang/sero/typechecker"
)

// InlayHints returns inferred-type inlay hints (`: Type`) within rng for:
//   - `def` / `let` bindings whose RHS is not an obvious literal (`42`, `"hi"`, `true`, `Nil`, `:k`),
//   - anonymous `fn` parameters (inferred bidirectionally),
//   - `match` pattern bindings.
//
// `defn` / `impl` / `defmacro` parameters are skipped because they already have explicit `anno` signatures.
func InlayHints(fi *workspace.FileIndex, rng protocol.Range) []protocol.InlayHint {
	if fi == nil || fi.LineIndex == nil || fi.IsXDN {
		return []protocol.InlayHint{}
	}
	seen := make(map[string]bool)
	var out []protocol.InlayHint

	for _, d := range fi.Defs {
		if d.Token == nil || d.Token.Line <= 0 || d.Type == nil || ast.IsErrorType(d.Type) {
			continue
		}
		show := false
		switch d.Kind {
		case typechecker.DefVar:
			show = !d.IsLiteralRHS
		case typechecker.DefParam:
			show = d.IsAnonParam
		case typechecker.DefMatchBind:
			show = true
		}
		if !show {
			continue
		}
		tokRng := fi.LineIndex.TokenToRange(d.Token)
		pos := tokRng.End
		if !posInRange(pos, rng) {
			continue
		}
		key := fmt.Sprintf("%d:%d", pos.Line, pos.Character)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, protocol.InlayHint{
			Position:    pos,
			Label:       ": " + ast.TypeName(d.Type),
			Kind:        protocol.InlayHintType,
			PaddingLeft: false,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Position.Line != out[j].Position.Line {
			return out[i].Position.Line < out[j].Position.Line
		}
		return out[i].Position.Character < out[j].Position.Character
	})
	return out
}

func posInRange(p protocol.Position, r protocol.Range) bool {
	if p.Line < r.Start.Line || p.Line > r.End.Line {
		return false
	}
	if p.Line == r.Start.Line && p.Character < r.Start.Character {
		return false
	}
	if p.Line == r.End.Line && p.Character > r.End.Character {
		return false
	}
	return true
}
