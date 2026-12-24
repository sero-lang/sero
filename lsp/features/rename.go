package features

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/lexer"
	"github.com/sero-lang/sero/lsp/protocol"
	"github.com/sero-lang/sero/lsp/workspace"
	"github.com/sero-lang/sero/tokens"
	"github.com/sero-lang/sero/typechecker"
)

type renameTarget struct {
	id           workspace.SymbolID
	placeholder  string
	rng          protocol.Range
	isKeyword    bool
	requireUpper bool
	requireLower bool
}

// PrepareRename validates whether the symbol at pos can be safely renamed
// (rejecting keywords, literals, builtins, `core/*` stdlib, read-only git deps,
// and read-only protocol methods).
func PrepareRename(ctx context.Context, ws *workspace.Workspace, fi *workspace.FileIndex, pos protocol.Position) (*protocol.PrepareRenameResult, error) {
	target, err := resolveRenameTarget(ctx, ws, fi, pos)
	if err != nil {
		return nil, err
	}
	return &protocol.PrepareRenameResult{
		Range:       target.rng,
		Placeholder: target.placeholder,
	}, nil
}

// Rename computes an atomic WorkspaceEdit renaming every workspace occurrence
// of the symbol at pos (coordinating `anno`/`defn`, `protocol` + all `impl`s +
// call sites, `import [sym]` + `mod/sym`, and struct `:keyword` fields).
func Rename(ctx context.Context, ws *workspace.Workspace, fi *workspace.FileIndex, pos protocol.Position, newName string) (*protocol.WorkspaceEdit, error) {
	target, err := resolveRenameTarget(ctx, ws, fi, pos)
	if err != nil {
		return nil, err
	}

	replacement, err := validateRenameNewName(target, newName)
	if err != nil {
		return nil, err
	}

	locs := References(ctx, ws, fi, pos, true)
	if len(locs) == 0 {
		return nil, fmt.Errorf("no renameable occurrences found")
	}

	changes := make(map[protocol.DocumentURI][]protocol.TextEdit)
	seen := make(map[string]bool)
	for _, loc := range locs {
		path := protocol.URIToPath(loc.URI)
		if ws != nil && ws.IsReadOnly(path) {
			return nil, fmt.Errorf("cannot rename symbol defined or referenced in read-only file %s", path)
		}
		key := fmt.Sprintf("%s:%d:%d:%d:%d", loc.URI, loc.Range.Start.Line, loc.Range.Start.Character, loc.Range.End.Line, loc.Range.End.Character)
		if seen[key] {
			continue
		}
		seen[key] = true
		changes[loc.URI] = append(changes[loc.URI], protocol.TextEdit{
			Range:   loc.Range,
			NewText: replacement,
		})
	}

	// Sort edits deterministically (reverse position order per file for clean application).
	for uri, edits := range changes {
		sort.Slice(edits, func(i, j int) bool {
			if edits[i].Range.Start.Line != edits[j].Range.Start.Line {
				return edits[i].Range.Start.Line < edits[j].Range.Start.Line
			}
			return edits[i].Range.Start.Character < edits[j].Range.Start.Character
		})
		changes[uri] = edits
	}

	return &protocol.WorkspaceEdit{Changes: changes}, nil
}

func resolveRenameTarget(ctx context.Context, ws *workspace.Workspace, fi *workspace.FileIndex, pos protocol.Position) (*renameTarget, error) {
	if fi == nil || fi.LineIndex == nil || fi.IsXDN {
		return nil, fmt.Errorf("cannot rename in this document")
	}
	if ws != nil && ws.IsReadOnly(fi.FilePath) {
		return nil, fmt.Errorf("cannot rename symbols inside read-only stdlib or dependency files")
	}

	// 1. Macro call site.
	if m := fi.MacroRefAt(pos); m != nil {
		if m.TargetMod == "core" || strings.HasPrefix(m.TargetMod, "core/") {
			return nil, fmt.Errorf("cannot rename core stdlib macro '%s'", m.Name)
		}
		if m.TargetToken != nil && m.TargetToken.FilePath != "" && ws != nil && ws.IsReadOnly(m.TargetToken.FilePath) {
			return nil, fmt.Errorf("cannot rename macro '%s' defined in read-only dependency", m.Name)
		}
		return &renameTarget{
			id:           m.ID,
			placeholder:  m.Name,
			rng:          memberSubRange(fi.LineIndex, m.Token, 0),
			requireLower: true,
		}, nil
	}

	// 2. Definition site.
	if d := fi.DefAt(pos); d != nil {
		// If renaming an `impl Proto` method, verify the owning protocol is NOT read-only!
		if d.Kind == typechecker.DefImplMethod {
			if p, ok := d.DefNode.(*ast.Protocol); ok {
				if p.IsBuiltinEq || p.IsBuiltinOrd || p.IsBuiltinHash || p.IsBuiltinToStr ||
					p.ModuleKey == "core" || strings.HasPrefix(p.ModuleKey, "core/") {
					return nil, fmt.Errorf("cannot rename built-in or core protocol method '%s.%s'", p.Name.Value, d.Name)
				}
				if p.Name != nil && p.Name.GetToken() != nil && p.Name.GetToken().FilePath != "" && ws != nil && ws.IsReadOnly(p.Name.GetToken().FilePath) {
					return nil, fmt.Errorf("cannot rename protocol method '%s.%s' from read-only dependency", p.Name.Value, d.Name)
				}
			}
		}
		reqUpper, reqLower, isKw := namingConstraintsForDef(d.Kind)
		return &renameTarget{
			id:           d.ID,
			placeholder:  d.Name,
			rng:          fi.LineIndex.TokenToRange(d.Token),
			isKeyword:    isKw,
			requireUpper: reqUpper,
			requireLower: reqLower,
		}, nil
	}

	// 3. Reference site.
	if r := fi.RefAt(pos); r != nil {
		if r.Kind == typechecker.RefImportPath {
			return nil, fmt.Errorf("cannot rename module import path")
		}
		if r.IsBuiltin || strings.HasPrefix(string(r.ID), "builtin:") {
			return nil, fmt.Errorf("cannot rename built-in symbol '%s'", r.TargetName)
		}
		if r.TargetModKey == "core" || strings.HasPrefix(r.TargetModKey, "core/") {
			return nil, fmt.Errorf("cannot rename core stdlib symbol '%s'", r.TargetName)
		}
		if r.TargetToken != nil && r.TargetToken.FilePath != "" && ws != nil && ws.IsReadOnly(r.TargetToken.FilePath) {
			return nil, fmt.Errorf("cannot rename symbol '%s' defined in read-only dependency", r.TargetName)
		}
		if r.Kind == typechecker.RefModuleMember && cursorOnModulePrefix(fi.LineIndex, r.Token, pos) {
			return nil, fmt.Errorf("move cursor onto the member name (or import alias) to rename")
		}
		reqUpper, reqLower, isKw := namingConstraintsForRef(r)
		placeholder := r.TargetName
		if placeholder == "" {
			placeholder = r.Name
		}
		return &renameTarget{
			id:           r.ID,
			placeholder:  placeholder,
			rng:          memberSubRange(fi.LineIndex, r.Token, r.Kind),
			isKeyword:    isKw,
			requireUpper: reqUpper,
			requireLower: reqLower,
		}, nil
	}

	return nil, fmt.Errorf("no renameable symbol at cursor")
}

func namingConstraintsForDef(kind typechecker.DefKind) (reqUpper, reqLower, isKw bool) {
	switch kind {
	case typechecker.DefStructField:
		return false, false, true
	case typechecker.DefStruct, typechecker.DefType, typechecker.DefEnum,
		typechecker.DefEnumVariant, typechecker.DefAlias, typechecker.DefProtocol:
		return true, false, false
	case typechecker.DefTypeParam:
		return false, true, false
	default:
		return false, false, false
	}
}

func namingConstraintsForRef(r *workspace.IndexedRef) (reqUpper, reqLower, isKw bool) {
	switch r.Kind {
	case typechecker.RefStructField:
		return false, false, true
	case typechecker.RefMethod:
		return false, false, false
	case typechecker.RefType, typechecker.RefProtocol:
		return true, false, false
	case typechecker.RefTypeParam:
		return false, true, false
	default:
		switch r.TargetNode.(type) {
		case *ast.NominalDef, *ast.NominalType, *ast.EnumDef, *ast.EnumType,
			*ast.EnumConstructor, *ast.EnumValue, *ast.TypeAlias, *ast.Protocol:
			return true, false, false
		}
		return false, false, false
	}
}

func validateRenameNewName(target *renameTarget, raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", fmt.Errorf("new name cannot be empty")
	}
	if target.isKeyword {
		bare := strings.TrimPrefix(name, ":")
		if !lexer.IsValidKeywordName(bare) {
			return "", fmt.Errorf("invalid struct field keyword %q", raw)
		}
		return ":" + bare, nil
	}
	if ast.IsSpecialForm(name) || name == "where" {
		return "", fmt.Errorf("cannot rename to reserved special form %q", name)
	}
	if !lexer.IsValidSymbol(name) || strings.ContainsRune(name, '/') {
		return "", fmt.Errorf("invalid Sero symbol name %q", name)
	}
	if target.requireUpper && !ast.IsUppercaseIdent(name) {
		return "", fmt.Errorf("type, protocol, and enum variant names must start with an uppercase letter: %q", name)
	}
	if target.requireLower && !ast.IsLowercaseIdent(name) {
		return "", fmt.Errorf("type parameter names must start with a lowercase letter: %q", name)
	}
	if !target.requireUpper && !target.isKeyword && ast.IsUppercaseIdent(name) {
		// Values, functions, methods, and variables follow lowercase/operator naming in Sero.
		if tokens.SYMBOL != "" {
			return "", fmt.Errorf("value, function, and method names must not start with an uppercase letter: %q", name)
		}
	}
	return name, nil
}
