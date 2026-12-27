package features

import (
	"context"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/lsp/protocol"
	"github.com/sero-lang/sero/lsp/workspace"
	"github.com/sero-lang/sero/tokens"
	"github.com/sero-lang/sero/typechecker"
)

// Definition resolves `textDocument/definition` for locals, `anno`<->`defn`,
// sibling files, workspace imports, git deps, materialized read-only `core/`
// files, struct `:keyword` fields, and protocol/inherent methods.
// Go-backed builtins without a `.sr` source file return nil (hover only).
func Definition(ctx context.Context, ws *workspace.Workspace, fi *workspace.FileIndex, pos protocol.Position) *protocol.Location {
	if fi == nil || fi.LineIndex == nil || fi.IsXDN {
		return nil
	}

	// 1. Macro call site (`cond`, `->`, `derive`, `mod/macro`, user macros).
	if m := fi.MacroRefAt(pos); m != nil {
		if m.OwnerMod != nil && cursorOnModulePrefix(fi.LineIndex, m.Token, pos) {
			return locationForModule(ctx, ws, m.OwnerMod)
		}
		return locationForToken(ctx, ws, m.TargetToken)
	}

	// 2. Reference site.
	if r := fi.RefAt(pos); r != nil {
		if r.Kind == typechecker.RefImportPath {
			if mod, ok := r.TargetNode.(*ast.Module); ok {
				return locationForModule(ctx, ws, mod)
			}
			if r.TargetModKey != "" {
				if am := ws.ModuleByKey(r.TargetModKey); am != nil {
					return locationForModule(ctx, ws, am.Module)
				}
			}
			return nil
		}
		if r.Kind == typechecker.RefModule {
			if mod, ok := r.TargetNode.(*ast.Module); ok {
				if loc := locationForModule(ctx, ws, mod); loc != nil {
					return loc
				}
			}
			return locationForToken(ctx, ws, r.TargetToken)
		}
		if r.Kind == typechecker.RefModuleMember && cursorOnModulePrefix(fi.LineIndex, r.Token, pos) {
			if am := ws.ModuleByKey(r.TargetModKey); am != nil && am.Module != nil {
				return locationForModule(ctx, ws, am.Module)
			}
		}
		if r.IsBuiltin && (r.TargetToken == nil || r.TargetToken.FilePath == "") {
			return nil
		}
		if loc := locationForToken(ctx, ws, r.TargetToken); loc != nil {
			return loc
		}
		// Fallback: look up canonical SymbolID in same file or target module.
		return findDefLocationByID(ctx, ws, fi, r.ID, r.TargetModKey)
	}

	// 3. Definition site (`anno` <-> `defn`, `impl Proto` method -> `protocol` `anno`).
	if d := fi.DefAt(pos); d != nil {
		switch d.Kind {
		case typechecker.DefAnno:
			for i := range fi.Defs {
				other := &fi.Defs[i]
				if other.ID == d.ID && other.Kind != typechecker.DefAnno {
					return locationForToken(ctx, ws, other.Token)
				}
			}
		case typechecker.DefImplMethod:
			// Jump to the protocol's `anno` declaration.
			if p, ok := d.DefNode.(*ast.Protocol); ok {
				if spec, ok := p.Methods[d.Name]; ok && spec.NameToken != nil && spec.NameToken.FilePath != "" {
					return locationForToken(ctx, ws, spec.NameToken)
				}
			}
			return findDefLocationByID(ctx, ws, fi, d.ID, d.OwnerKey)
		case typechecker.DefImportAlias:
			if mod, ok := d.DefNode.(*ast.Module); ok {
				return locationForModule(ctx, ws, mod)
			}
		}
		return locationForToken(ctx, ws, d.Token)
	}

	return nil
}

func cursorOnModulePrefix(li *protocol.LineIndex, tok *tokens.Token, pos protocol.Position) bool {
	if li == nil || tok == nil {
		return false
	}
	slashIdx := strings.LastIndexByte(tok.Literal, '/')
	if slashIdx <= 0 {
		return false
	}
	line, col := li.LSPToBytePos(pos)
	return line == tok.Line && col >= tok.Col && col < tok.Col+slashIdx
}

func locationForModule(ctx context.Context, ws *workspace.Workspace, mod *ast.Module) *protocol.Location {
	if mod == nil {
		return nil
	}
	if mod.Token != nil && mod.Token.FilePath != "" {
		return locationForToken(ctx, ws, mod.Token)
	}
	if mod.ModuleKey != "" {
		if am := ws.ModuleByKey(mod.ModuleKey); am != nil && am.Module != nil && am.Module.Token != nil {
			return locationForToken(ctx, ws, am.Module.Token)
		}
	}
	return nil
}

func locationForToken(ctx context.Context, ws *workspace.Workspace, tok *tokens.Token) *protocol.Location {
	if tok == nil || tok.FilePath == "" || tok.Line <= 0 {
		return nil
	}
	var li *protocol.LineIndex
	if ws != nil {
		if content, err := ws.DocumentContent(tok.FilePath); err == nil {
			li = protocol.NewLineIndex(content)
		}
	}
	rng := li.TokenToRange(tok)
	uriPath := tok.FilePath
	if ws != nil {
		uriPath = ws.ClientPath(uriPath)
	}
	return &protocol.Location{
		URI:   protocol.PathToURI(uriPath),
		Range: rng,
	}
}

func findDefLocationByID(ctx context.Context, ws *workspace.Workspace, fi *workspace.FileIndex, id workspace.SymbolID, targetModKey string) *protocol.Location {
	if id == "" {
		return nil
	}
	if d := fi.DefByID(id); d != nil {
		return locationForToken(ctx, ws, d.Token)
	}
	if ws != nil && targetModKey != "" {
		if am := ws.ModuleByKey(targetModKey); am != nil {
			for _, otherFI := range am.Files {
				if d := otherFI.DefByID(id); d != nil {
					return locationForToken(ctx, ws, d.Token)
				}
			}
		}
	}
	return nil
}

// memberSubRange returns the identifier range for a token, narrowing `mod/member`
// references to ONLY the `member` suffix after `/` so highlights, references, and
// renames never clobber the module alias prefix!
func memberSubRange(li *protocol.LineIndex, tok *tokens.Token, kind typechecker.RefKind) protocol.Range {
	if tok == nil {
		return protocol.Range{}
	}
	if slashIdx := strings.LastIndexByte(tok.Literal, '/'); slashIdx > 0 && slashIdx < len(tok.Literal)-1 {
		if kind == typechecker.RefModuleMember || kind == 0 {
			full := li.TokenToRange(tok)
			memStart := li.BytePosToLSP(tok.Line, tok.Col+slashIdx+1)
			return protocol.Range{Start: memStart, End: full.End}
		}
	}
	return li.TokenToRange(tok)
}
