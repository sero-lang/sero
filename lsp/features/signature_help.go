package features

import (
	"context"
	"fmt"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/lsp/protocol"
	"github.com/sero-lang/sero/lsp/workspace"
	"github.com/sero-lang/sero/tokens"
)

// SignatureHelp implements `textDocument/signatureHelp` for both inline `(...)`
// and indented call forms, handling dot-method receiver offset and variadic `..xs`.
func SignatureHelp(ctx context.Context, ws *workspace.Workspace, fi *workspace.FileIndex, pos protocol.Position) *protocol.SignatureHelp {
	if fi == nil || fi.LineIndex == nil || fi.IsXDN {
		return nil
	}

	activeFI := fi
	call := fi.CallAt(pos)

	// If cursor is inside an incomplete call (e.g. `(add 1 ` without closing `)`),
	// try a transient balanced copy!
	if call == nil {
		lineStr := fi.LineIndex.LineText(pos.Line)
		byteCol := protocol.UTF16ToByteOffset(lineStr, pos.Character)
		if byteCol > len(lineStr) {
			byteCol = len(lineStr)
		}
		spliced, _ := spliceSentinelAt(fi.Content, fi.LineIndex, pos, byteCol, 0, "")
		if spliced != fi.Content {
			if tfi := ws.AnalyzeTransient(ctx, fi.FilePath, spliced); tfi != nil {
				if c := tfi.CallAt(pos); c != nil {
					activeFI = tfi
					call = c
				}
			}
		}
	}

	// Fallback: resolve the callee symbol at the head of the enclosing open call on the current line!
	if call == nil {
		return signatureHelpFromLinePrefix(fi, pos)
	}

	return buildSignatureHelp(activeFI, call, pos)
}

func buildSignatureHelp(fi *workspace.FileIndex, call *workspace.IndexedCall, pos protocol.Position) *protocol.SignatureHelp {
	if call == nil || call.FnType == nil {
		return nil
	}
	fnType := call.FnType
	line, col := fi.LineIndex.LSPToBytePos(pos)

	// Determine active parameter index based on cursor position relative to argument spans.
	activeParam := 0
	for i, arg := range call.Args {
		argTok := argEndToken(arg)
		if argTok == nil {
			continue
		}
		endLine := argTok.EndLine
		endCol := argTok.EndCol
		if endLine <= 0 {
			endLine = argTok.Line
			endCol = argTok.Col + len(argTok.Literal)
		}
		if line > endLine || (line == endLine && col > endCol) {
			activeParam = i + 1
		}
	}

	minArity, isVariadic := ast.FnArity(fnType)
	params := make([]protocol.ParameterInformation, len(fnType.Args))
	paramLabels := make([]string, len(fnType.Args))
	for i, a := range fnType.Args {
		lbl := ast.TypeName(a)
		if vt, ok := a.(*ast.VariadicType); ok {
			lbl = ".." + ast.TypeName(vt.ElementType)
		}
		paramLabels[i] = lbl
		params[i] = protocol.ParameterInformation{Label: lbl}
	}

	if isVariadic && activeParam >= minArity {
		activeParam = minArity
	} else if len(params) > 0 && activeParam >= len(params) {
		activeParam = len(params) - 1
	}

	label := fmt.Sprintf("%s [%s] -> %s", call.CalleeName, strings.Join(paramLabels, " "), ast.TypeName(fnType.ReturnType))
	if len(fnType.Constraints) > 0 {
		cs := make([]string, len(fnType.Constraints))
		for i, c := range fnType.Constraints {
			cs[i] = c.String()
		}
		label += " where " + strings.Join(cs, " ")
	}

	ap := activeParam
	return &protocol.SignatureHelp{
		Signatures: []protocol.SignatureInformation{
			{
				Label:           label,
				Documentation:   markdownDoc(call.Doc),
				Parameters:      params,
				ActiveParameter: &ap,
			},
		},
		ActiveSignature: 0,
		ActiveParameter: activeParam,
	}
}

func signatureHelpFromLinePrefix(fi *workspace.FileIndex, pos protocol.Position) *protocol.SignatureHelp {
	env := fi.ScopeAt(pos)
	if env == nil {
		return nil
	}
	lineStr := fi.LineIndex.LineText(pos.Line)
	byteCol := protocol.UTF16ToByteOffset(lineStr, pos.Character)
	if byteCol > len(lineStr) {
		byteCol = len(lineStr)
	}
	prefix := lineStr[:byteCol]

	// Find innermost unclosed `(` on the line, or start of indented line.
	callStart := 0
	depth := 0
	for i := len(prefix) - 1; i >= 0; i-- {
		switch prefix[i] {
		case ')':
			depth++
		case '(':
			if depth == 0 {
				callStart = i + 1
				goto foundStart
			}
			depth--
		}
	}
foundStart:
	segment := strings.TrimLeft(prefix[callStart:], " ")
	if segment == "" {
		return nil
	}
	fields := strings.Fields(segment)
	if len(fields) == 0 {
		return nil
	}
	head := fields[0]
	argIdx := len(fields) - 1
	if !strings.HasSuffix(prefix, " ") && argIdx > 0 {
		argIdx--
	}

	// Resolve head in env (plain `fn` or `mod/fn`).
	var fnType *ast.FnType
	var doc string
	if modName, member, ok := strings.Cut(head, "/"); ok && modName != "" && member != "" {
		if b, found := env.Get(modName); found && b.Kind == 6 { // BindModule
			if mod, ok := b.Def.(*ast.Module); ok {
				if exp, ok := mod.Exports[member]; ok {
					doc = mod.Docs[member]
					if ft, ok := exp.GetType().(*ast.FnType); ok {
						fnType = ft
					}
				}
			}
		}
	} else if b, found := env.Get(head); found {
		if ft, ok := b.Type.(*ast.FnType); ok {
			fnType = ft
			doc = b.Doc
		}
	}
	if fnType == nil {
		return nil
	}

	minArity, isVariadic := ast.FnArity(fnType)
	params := make([]protocol.ParameterInformation, len(fnType.Args))
	paramLabels := make([]string, len(fnType.Args))
	for i, a := range fnType.Args {
		lbl := ast.TypeName(a)
		if vt, ok := a.(*ast.VariadicType); ok {
			lbl = ".." + ast.TypeName(vt.ElementType)
		}
		paramLabels[i] = lbl
		params[i] = protocol.ParameterInformation{Label: lbl}
	}
	if isVariadic && argIdx >= minArity {
		argIdx = minArity
	} else if len(params) > 0 && argIdx >= len(params) {
		argIdx = len(params) - 1
	}

	label := fmt.Sprintf("%s [%s] -> %s", head, strings.Join(paramLabels, " "), ast.TypeName(fnType.ReturnType))
	ap := argIdx
	return &protocol.SignatureHelp{
		Signatures: []protocol.SignatureInformation{
			{
				Label:           label,
				Documentation:   markdownDoc(doc),
				Parameters:      params,
				ActiveParameter: &ap,
			},
		},
		ActiveSignature: 0,
		ActiveParameter: argIdx,
	}
}

func argEndToken(node ast.Node) *tokens.Token {
	if node == nil {
		return nil
	}
	switch n := node.(type) {
	case *ast.List:
		for i := len(n.Value) - 1; i >= 0; i-- {
			if tok := argEndToken(n.Value[i]); tok != nil {
				return tok
			}
		}
		if n.Token.Line > 0 {
			tok := n.Token
			return &tok
		}
	case *ast.Vector:
		for i := len(n.Value) - 1; i >= 0; i-- {
			if tok := argEndToken(n.Value[i]); tok != nil {
				return tok
			}
		}
		if n.Token != nil && n.Token.Line > 0 {
			return n.Token
		}
	default:
		if tok := node.GetToken(); tok != nil && tok.Line > 0 {
			return tok
		}
	}
	return nil
}
