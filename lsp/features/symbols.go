package features

import (
	"fmt"
	"sort"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/lsp/protocol"
	"github.com/sero-lang/sero/lsp/workspace"
	"github.com/sero-lang/sero/tokens"
	"github.com/sero-lang/sero/typechecker"
)

// DocumentSymbols returns a hierarchical LSP DocumentSymbol outline for fi.
func DocumentSymbols(fi *workspace.FileIndex) []protocol.DocumentSymbol {
	if fi == nil || fi.LineIndex == nil || fi.IsXDN {
		return []protocol.DocumentSymbol{}
	}

	// Group child definitions (struct fields, enum variants, protocol methods) under
	// their enclosing parent declarations, and group impl methods into impl containers.
	fieldsByStruct := make(map[string][]protocol.DocumentSymbol)
	variantsByEnum := make(map[string][]protocol.DocumentSymbol)
	methodsByProto := make(map[string][]protocol.DocumentSymbol)
	inherentGroups := make(map[string]*protocol.DocumentSymbol)
	protoImplGroups := make(map[string]*protocol.DocumentSymbol)

	makeRange := func(formTok, nameTok, endTok *tokens.Token) (protocol.Range, protocol.Range) {
		selRange := fi.LineIndex.TokenToRange(nameTok)
		startTok := formTok
		if startTok == nil || startTok.Line <= 0 {
			startTok = nameTok
		}
		fullRange := selRange
		if startTok != nil && startTok.Line > 0 {
			s := fi.LineIndex.BytePosToLSP(startTok.Line, startTok.Col)
			e := selRange.End
			if endTok != nil && endTok.Line > 0 {
				er := fi.LineIndex.TokenToRange(endTok)
				if er.End.Line > e.Line || (er.End.Line == e.Line && er.End.Character > e.Character) {
					e = er.End
				}
			}
			fullRange = protocol.Range{Start: s, End: e}
		}
		// LSP requires SelectionRange to be contained within Range.
		if fullRange.Start.Line > selRange.Start.Line ||
			(fullRange.Start.Line == selRange.Start.Line && fullRange.Start.Character > selRange.Start.Character) {
			fullRange.Start = selRange.Start
		}
		if fullRange.End.Line < selRange.End.Line ||
			(fullRange.End.Line == selRange.End.Line && fullRange.End.Character < selRange.End.Character) {
			fullRange.End = selRange.End
		}
		return fullRange, selRange
	}

	// First pass: collect children.
	for _, d := range fi.Defs {
		if d.Token == nil || d.Token.Line <= 0 {
			continue
		}
		switch d.Kind {
		case typechecker.DefStructField:
			rng, sel := makeRange(d.FormToken, d.Token, d.EndToken)
			detail := ""
			if d.Type != nil {
				detail = ast.TypeName(d.Type)
			}
			fieldsByStruct[d.OwnerName] = append(fieldsByStruct[d.OwnerName], protocol.DocumentSymbol{
				Name:           d.Name,
				Detail:         detail,
				Kind:           protocol.SymbolField,
				Range:          rng,
				SelectionRange: sel,
			})

		case typechecker.DefEnumVariant:
			rng, sel := makeRange(d.FormToken, d.Token, d.EndToken)
			detail := ""
			if d.Type != nil {
				detail = ast.TypeName(d.Type)
			}
			variantsByEnum[d.OwnerName] = append(variantsByEnum[d.OwnerName], protocol.DocumentSymbol{
				Name:           d.Name,
				Detail:         detail,
				Kind:           protocol.SymbolEnumMember,
				Range:          rng,
				SelectionRange: sel,
			})

		case typechecker.DefProtocolMethod:
			rng, sel := makeRange(d.FormToken, d.Token, d.EndToken)
			detail := ""
			if d.Type != nil {
				detail = ast.TypeName(d.Type)
			}
			methodsByProto[d.OwnerName] = append(methodsByProto[d.OwnerName], protocol.DocumentSymbol{
				Name:           d.Name,
				Detail:         detail,
				Kind:           protocol.SymbolMethod,
				Range:          rng,
				SelectionRange: sel,
			})

		case typechecker.DefInherentMethod:
			rng, sel := makeRange(d.FormToken, d.Token, d.EndToken)
			detail := ""
			if d.Type != nil {
				detail = ast.TypeName(d.Type)
			}
			child := protocol.DocumentSymbol{
				Name:           d.Name,
				Detail:         detail,
				Kind:           protocol.SymbolMethod,
				Range:          rng,
				SelectionRange: sel,
			}
			grp, ok := inherentGroups[d.OwnerName]
			if !ok {
				grp = &protocol.DocumentSymbol{
					Name:           fmt.Sprintf("impl %s", d.OwnerName),
					Kind:           protocol.SymbolClass,
					Range:          rng,
					SelectionRange: sel,
				}
				inherentGroups[d.OwnerName] = grp
			} else {
				grp.Range = unionRanges(grp.Range, rng)
			}
			grp.Children = append(grp.Children, child)

		case typechecker.DefImplMethod:
			// Skip default methods declared inside a `protocol` block (already covered by DefProtocolMethod).
			if _, isProto := methodsByProto[d.OwnerName]; isProto {
				// Only group if this is an `impl` block (not inside the same protocol).
				if isSameSpanAsProtocolMethod(fi, d) {
					continue
				}
			}
			rng, sel := makeRange(d.FormToken, d.Token, d.EndToken)
			detail := ""
			if d.Type != nil {
				detail = ast.TypeName(d.Type)
			}
			child := protocol.DocumentSymbol{
				Name:           d.Name,
				Detail:         detail,
				Kind:           protocol.SymbolMethod,
				Range:          rng,
				SelectionRange: sel,
			}
			key := fmt.Sprintf("impl %s", d.OwnerName)
			grp, ok := protoImplGroups[key]
			if !ok {
				grp = &protocol.DocumentSymbol{
					Name:           key,
					Kind:           protocol.SymbolInterface,
					Range:          rng,
					SelectionRange: sel,
				}
				protoImplGroups[key] = grp
			} else {
				grp.Range = unionRanges(grp.Range, rng)
			}
			grp.Children = append(grp.Children, child)
		}
	}

	var top []protocol.DocumentSymbol
	for _, d := range fi.Defs {
		if d.Token == nil || d.Token.Line <= 0 || d.ScopeID != 0 {
			continue
		}
		rng, sel := makeRange(d.FormToken, d.Token, d.EndToken)
		detail := ""
		if d.Type != nil && !ast.IsErrorType(d.Type) {
			detail = ast.TypeName(d.Type)
		}
		switch d.Kind {
		case typechecker.DefStruct:
			top = append(top, protocol.DocumentSymbol{
				Name:           d.Name,
				Kind:           protocol.SymbolStruct,
				Range:          rng,
				SelectionRange: sel,
				Children:       fieldsByStruct[d.Name],
			})
		case typechecker.DefEnum:
			top = append(top, protocol.DocumentSymbol{
				Name:           d.Name,
				Kind:           protocol.SymbolEnum,
				Range:          rng,
				SelectionRange: sel,
				Children:       variantsByEnum[d.Name],
			})
		case typechecker.DefProtocol:
			top = append(top, protocol.DocumentSymbol{
				Name:           d.Name,
				Kind:           protocol.SymbolInterface,
				Range:          rng,
				SelectionRange: sel,
				Children:       methodsByProto[d.Name],
			})
		case typechecker.DefType, typechecker.DefAlias:
			top = append(top, protocol.DocumentSymbol{
				Name:           d.Name,
				Detail:         detail,
				Kind:           protocol.SymbolClass,
				Range:          rng,
				SelectionRange: sel,
			})
		case typechecker.DefFunc:
			top = append(top, protocol.DocumentSymbol{
				Name:           d.Name,
				Detail:         detail,
				Kind:           protocol.SymbolFunction,
				Range:          rng,
				SelectionRange: sel,
			})
		case typechecker.DefMacro:
			top = append(top, protocol.DocumentSymbol{
				Name:           d.Name,
				Detail:         "macro",
				Kind:           protocol.SymbolFunction,
				Range:          rng,
				SelectionRange: sel,
			})
		case typechecker.DefVar:
			top = append(top, protocol.DocumentSymbol{
				Name:           d.Name,
				Detail:         detail,
				Kind:           protocol.SymbolConstant,
				Range:          rng,
				SelectionRange: sel,
			})
		}
	}

	for _, grp := range inherentGroups {
		top = append(top, *grp)
	}
	for _, grp := range protoImplGroups {
		top = append(top, *grp)
	}

	sort.Slice(top, func(i, j int) bool {
		if top[i].Range.Start.Line != top[j].Range.Start.Line {
			return top[i].Range.Start.Line < top[j].Range.Start.Line
		}
		return top[i].Range.Start.Character < top[j].Range.Start.Character
	})
	return top
}

func isSameSpanAsProtocolMethod(fi *workspace.FileIndex, d workspace.IndexedDef) bool {
	for _, other := range fi.Defs {
		if other.Kind == typechecker.DefProtocol && other.Name == d.OwnerName &&
			other.FormToken != nil && other.EndToken != nil && d.Token != nil {
			if d.Token.Line >= other.FormToken.Line && d.Token.Line <= other.EndToken.Line {
				return true
			}
		}
	}
	return false
}

func unionRanges(a, b protocol.Range) protocol.Range {
	out := a
	if b.Start.Line < out.Start.Line || (b.Start.Line == out.Start.Line && b.Start.Character < out.Start.Character) {
		out.Start = b.Start
	}
	if b.End.Line > out.End.Line || (b.End.Line == out.End.Line && b.End.Character > out.End.Character) {
		out.End = b.End
	}
	return out
}
