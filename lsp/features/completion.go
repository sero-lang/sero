package features

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/evaluator"
	"github.com/sero-lang/sero/lsp/protocol"
	"github.com/sero-lang/sero/lsp/workspace"
	"github.com/sero-lang/sero/tokens"
	"github.com/sero-lang/sero/typechecker"
)

const completionSentinel = "__sero_complete__"

// Completion implements `textDocument/completion` with transient cursor splicing:
//   - `.` : receiver inherent methods, built-in methods, satisfied protocol methods, or Type.fn associated functions (strictly NO postfix struct fields)
//   - `/` : exported values, types, enums, variants, protocols, and macros of imported module `mod`
//   - `:` : known `:keyword` fields of the receiver/expected struct (`{:`, `(:`, `->`, `get_in`/`assoc_in`/`update`/`update_in`, destructuring)
//   - `import ...` : `core/*` stdlib modules, local workspace directories, and `pkg.xdn` dependency aliases
//   - general : ranked lexical scope bindings, module defs, prelude/builtins, and special forms
func Completion(ctx context.Context, ws *workspace.Workspace, fi *workspace.FileIndex, pos protocol.Position) protocol.CompletionList {
	if fi == nil || fi.LineIndex == nil || fi.IsXDN {
		return protocol.CompletionList{Items: []protocol.CompletionItem{}}
	}

	lineStr := fi.LineIndex.LineText(pos.Line)
	byteCol := protocol.UTF16ToByteOffset(lineStr, pos.Character)
	if byteCol > len(lineStr) {
		byteCol = len(lineStr)
	}
	linePrefix := lineStr[:byteCol]

	// 1. Inside `import ...`
	if items, ok := completeImport(ws, fi, linePrefix); ok {
		return protocol.CompletionList{Items: items}
	}

	// 2. Scan backwards from cursor to extract current identifier fragment and trigger char.
	fragStart := byteCol
	for fragStart > 0 && isIdentByte(linePrefix[fragStart-1]) {
		fragStart--
	}
	fragment := linePrefix[fragStart:byteCol]

	// 2a. Module member completion: `mod/<prefix>`
	if slashIdx := strings.LastIndexByte(fragment, '/'); slashIdx > 0 {
		modName := fragment[:slashIdx]
		memberPrefix := fragment[slashIdx+1:]
		items := completeModuleMembers(fi, pos, modName, memberPrefix)
		return protocol.CompletionList{Items: items}
	}
	if fragStart > 0 && linePrefix[fragStart-1] == '/' {
		modEnd := fragStart - 1
		modStart := modEnd
		for modStart > 0 && isIdentByte(linePrefix[modStart-1]) {
			modStart--
		}
		modName := linePrefix[modStart:modEnd]
		if modName != "" {
			items := completeModuleMembers(fi, pos, modName, fragment)
			return protocol.CompletionList{Items: items}
		}
	}

	// 2b. Dot method / associated function completion: `expr.<prefix>`, `Type.<prefix>`, `-> x\n    .<prefix>`
	if fragStart > 0 && linePrefix[fragStart-1] == '.' {
		// Ignore `..` spread operator.
		if !(fragStart >= 2 && linePrefix[fragStart-2] == '.') {
			items := completeDotSelector(ctx, ws, fi, pos, fragStart-1, fragment)
			return protocol.CompletionList{Items: items}
		}
	}

	// 2c. Struct `:keyword` field completion: `{:k`, `(:k s)`, `-> s\n    :k`, `get_in s [:k]`
	if fragStart > 0 && linePrefix[fragStart-1] == ':' {
		items := completeStructField(ctx, ws, fi, pos, fragStart-1, fragment)
		return protocol.CompletionList{Items: items}
	}

	// 3. General expression / identifier completion.
	return protocol.CompletionList{Items: completeGeneralScope(fi, pos, fragment)}
}

func isIdentByte(b byte) bool {
	if b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' {
		return true
	}
	switch b {
	case '_', '-', '?', '!', '+', '*', '=', '<', '>', '&', '$', '%', '/':
		return true
	}
	return false
}

func completeImport(ws *workspace.Workspace, fi *workspace.FileIndex, linePrefix string) ([]protocol.CompletionItem, bool) {
	trimmed := strings.TrimLeft(linePrefix, " ")
	if !strings.HasPrefix(trimmed, "import ") {
		return nil, false
	}
	rest := strings.TrimPrefix(trimmed, "import ")

	// Selective import: `import mod [prefix`
	if bracketIdx := strings.IndexByte(rest, '['); bracketIdx >= 0 {
		modPath := strings.TrimSpace(rest[:bracketIdx])
		modPath = strings.Trim(modPath, `"`)
		inner := rest[bracketIdx+1:]
		parts := strings.Fields(inner)
		prefix := ""
		if !strings.HasSuffix(inner, " ") && len(parts) > 0 {
			prefix = parts[len(parts)-1]
		}
		if fi.ModuleEnv != nil {
			for _, b := range fi.ModuleEnv.SnapshotBindings() {
				if b.Kind == typechecker.BindModule {
					if mod, ok := b.Def.(*ast.Module); ok && (mod.String() == modPath || mod.ModuleKey == modPath) {
						return moduleExportItems(mod, prefix), true
					}
				}
			}
		}
		if am := ws.ModuleByKey(modPath); am != nil && am.Module != nil {
			return moduleExportItems(am.Module, prefix), true
		}
		return []protocol.CompletionItem{}, true
	}

	// Module path completion: `import <prefix>` (only first argument after `import`).
	if strings.ContainsRune(strings.TrimLeft(rest, " "), ' ') {
		return nil, false
	}
	prefix := strings.TrimSpace(rest)
	candidates := ws.LocalImportableModules(fi.FilePath)
	var items []protocol.CompletionItem
	for _, m := range candidates {
		if prefix != "" && !strings.HasPrefix(m, prefix) {
			continue
		}
		detail := "workspace module"
		sortPfx := "1_"
		if m == "core" || strings.HasPrefix(m, "core/") {
			detail = "core stdlib module"
			sortPfx = "0_"
		}
		items = append(items, protocol.CompletionItem{
			Label:    m,
			Kind:     protocol.CompletionModule,
			Detail:   detail,
			SortText: sortPfx + m,
		})
	}
	return items, true
}

func completeModuleMembers(fi *workspace.FileIndex, pos protocol.Position, modName, prefix string) []protocol.CompletionItem {
	env := fi.ScopeAt(pos)
	if env == nil {
		return []protocol.CompletionItem{}
	}
	b, ok := env.Get(modName)
	if !ok || b.Kind != typechecker.BindModule {
		return []protocol.CompletionItem{}
	}
	mod, ok := b.Def.(*ast.Module)
	if !ok || mod == nil {
		return []protocol.CompletionItem{}
	}
	return moduleExportItems(mod, prefix)
}

func moduleExportItems(mod *ast.Module, prefix string) []protocol.CompletionItem {
	names := make([]string, 0, len(mod.Exports))
	for name := range mod.Exports {
		if strings.HasPrefix(name, "__") {
			// Skip private internal compiler/derive companion helpers unless explicitly typed.
			if !strings.HasPrefix(prefix, "__") {
				continue
			}
		}
		if prefix != "" && !strings.HasPrefix(name, prefix) {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	items := make([]protocol.CompletionItem, 0, len(names))
	for _, name := range names {
		exp := mod.Exports[name]
		item := completionItemForNode(name, exp, mod.Docs[name], "0_")
		items = append(items, item)
	}
	return items
}

func completeDotSelector(
	ctx context.Context,
	ws *workspace.Workspace,
	fi *workspace.FileIndex,
	pos protocol.Position,
	dotByteCol int,
	prefix string,
) []protocol.CompletionItem {
	// Splice sentinel after `.` (replacing any partial fragment) and balance delimiters on a transient copy.
	spliced, sentinelPos := spliceSentinelAt(fi.Content, fi.LineIndex, pos, dotByteCol+1, len(prefix), completionSentinel)
	tfi := ws.AnalyzeTransient(ctx, fi.FilePath, spliced)
	if tfi == nil {
		tfi = fi
	}

	env := tfi.ScopeAt(sentinelPos)
	if env == nil {
		env = fi.ScopeAt(pos)
	}
	if env == nil {
		return []protocol.CompletionItem{}
	}

	// Determine whether the target before `.` is a Type/Protocol or a Value expression!
	targetPos := protocol.Position{Line: pos.Line, Character: protocol.ByteOffsetToUTF16(fi.LineIndex.LineText(pos.Line), dotByteCol)}
	if targetPos.Character > 0 {
		targetPos.Character--
	}

	// Case A: Check if target is a Type, NominalDef, EnumDef, or Protocol reference (`User.`, `Map.`, `Printable.`, `m/User.`).
	if r := tfi.RefAt(targetPos); r != nil {
		switch r.Kind {
		case typechecker.RefProtocol:
			if p, ok := r.TargetNode.(*ast.Protocol); ok {
				return protocolTargetMethods(p, prefix)
			}
		case typechecker.RefType, typechecker.RefModuleMember:
			switch tn := r.TargetNode.(type) {
			case *ast.Protocol:
				return protocolTargetMethods(tn, prefix)
			case *ast.NominalDef:
				return typeTargetMethods(tn, tn.ZeroType, env, prefix)
			case *ast.NominalType:
				return typeTargetMethods(tn.Def, tn, env, prefix)
			case *ast.EnumDef:
				return typeTargetMethods(tn, tn.ZeroType, env, prefix)
			case *ast.EnumType:
				return typeTargetMethods(tn.Def, tn, env, prefix)
			case ast.TypeAsserter:
				return typeTargetMethods(nil, tn, env, prefix)
			}
		}
	}

	// Case B: Value receiver (`u.`, `(xs.map ...).`, `-> u\n    .`).
	// Look for the target expression's inferred type right before `.`, OR inside a dot form containing the sentinel!
	var recvType ast.TypeAsserter
	if ex := findDotReceiverExpr(tfi, sentinelPos, targetPos); ex != nil {
		recvType = ex.Type
	}
	if recvType == nil {
		if ex := tfi.ExprAt(targetPos); ex != nil {
			recvType = ex.Type
		}
	}
	if recvType == nil || ast.IsErrorType(recvType) {
		// Fallback: check if word immediately before `.` is a bound symbol or type in scope.
		lineStr := fi.LineIndex.LineText(pos.Line)
		wStart := dotByteCol
		for wStart > 0 && isIdentByte(lineStr[wStart-1]) {
			wStart--
		}
		word := lineStr[wStart:dotByteCol]
		if word != "" {
			if b, ok := env.Get(word); ok {
				switch b.Kind {
				case typechecker.BindProtocol:
					if p, ok := b.Def.(*ast.Protocol); ok {
						return protocolTargetMethods(p, prefix)
					}
				case typechecker.BindNominalDef:
					if nd, ok := b.Def.(*ast.NominalDef); ok {
						return typeTargetMethods(nd, nd.ZeroType, env, prefix)
					}
				case typechecker.BindEnumDef:
					if ed, ok := b.Def.(*ast.EnumDef); ok {
						return typeTargetMethods(ed, ed.ZeroType, env, prefix)
					}
				case typechecker.BindType:
					if nt, ok := b.Type.(*ast.NominalType); ok {
						return typeTargetMethods(nt.Def, nt, env, prefix)
					}
					if et, ok := b.Type.(*ast.EnumType); ok {
						return typeTargetMethods(et.Def, et, env, prefix)
					}
					return typeTargetMethods(nil, b.Type, env, prefix)
				case typechecker.BindValue:
					recvType = b.Type
				}
			}
		}
	}
	if recvType == nil || ast.IsErrorType(recvType) {
		return []protocol.CompletionItem{}
	}

	return valueReceiverMethods(recvType, env, prefix)
}

// findDotReceiverExpr finds the receiver AST expression inside a `(. recv __sero_complete__)`
// expanded form (which also works seamlessly for bare `.` steps inside `->` / `->>`!).
func findDotReceiverExpr(tfi *workspace.FileIndex, sentinelPos, targetPos protocol.Position) *workspace.IndexedExpr {
	// Look for the tightest expression whose end token is on targetPos OR check all expressions
	// that are direct targets of `(. target __sero_complete__)` in the AST!
	if tfi == nil || tfi.LineIndex == nil {
		return nil
	}
	// First, if the user wrote `val.` directly (non-piped), ExprAt(targetPos) gives `val`'s exact type!
	line, col := tfi.LineIndex.LSPToBytePos(targetPos)
	var best *workspace.IndexedExpr
	bestSize := 1 << 30
	for i := range tfi.Exprs {
		ex := &tfi.Exprs[i]
		if ex.Type == nil || ast.IsErrorType(ex.Type) {
			continue
		}
		if workspace.SpanContains(ex.StartTok, ex.EndTok, line, col) {
			sz := approxSpanSize(ex.StartTok, ex.EndTok)
			if sz < bestSize {
				bestSize = sz
				best = ex
			}
		}
	}
	if best != nil {
		return best
	}

	// Second, for piped `-> val\n    .` where targetPos is whitespace before `.`:
	// find the closest preceding expression on an earlier line inside the enclosing `->` pipeline!
	sLine, _ := tfi.LineIndex.LSPToBytePos(sentinelPos)
	var prevExpr *workspace.IndexedExpr
	for i := range tfi.Exprs {
		ex := &tfi.Exprs[i]
		if ex.StartTok == nil || ex.Type == nil || ast.IsErrorType(ex.Type) {
			continue
		}
		if ex.StartTok.Line < sLine {
			if prevExpr == nil || ex.StartTok.Line > prevExpr.StartTok.Line ||
				(ex.StartTok.Line == prevExpr.StartTok.Line && ex.StartTok.Col >= prevExpr.StartTok.Col) {
				prevExpr = ex
			}
		}
	}
	return prevExpr
}

func approxSpanSize(s, e *tokens.Token) int {
	if s == nil {
		return 1 << 30
	}
	if e == nil {
		return len(s.Literal)
	}
	return (e.Line-s.Line)*10000 + (e.EndCol - s.Col)
}

func protocolTargetMethods(p *ast.Protocol, prefix string) []protocol.CompletionItem {
	var items []protocol.CompletionItem
	for _, spec := range p.MethodList {
		if spec.IsAssociated() {
			continue
		}
		if prefix != "" && !strings.HasPrefix(spec.Name, prefix) {
			continue
		}
		detail := ""
		if spec.TemplateSig != nil {
			detail = ast.TypeName(spec.TemplateSig)
		}
		items = append(items, protocol.CompletionItem{
			Label:         spec.Name,
			Kind:          protocol.CompletionMethod,
			Detail:        detail,
			Documentation: markdownDoc(spec.Doc),
			SortText:      "0_" + spec.Name,
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Label < items[j].Label })
	return items
}

func typeTargetMethods(host ast.MethodHost, typ ast.TypeAsserter, env *typechecker.TypeEnv, prefix string) []protocol.CompletionItem {
	seen := make(map[string]bool)
	var items []protocol.CompletionItem
	addTypeFn := func(name string, tf *ast.TypeFn, group string) {
		if seen[name] || (prefix != "" && !strings.HasPrefix(name, prefix)) {
			return
		}
		seen[name] = true
		detail := ""
		if tf.Sig != nil {
			detail = ast.TypeName(tf.Sig)
		}
		doc := tf.Doc
		if doc == "" && tf.BuiltIn != nil {
			doc = tf.BuiltIn.Doc
		}
		kind := protocol.CompletionMethod
		if tf.IsAssociated {
			kind = protocol.CompletionFunction
			group = "0_"
		}
		items = append(items, protocol.CompletionItem{
			Label:         name,
			Kind:          kind,
			Detail:        detail,
			Documentation: markdownDoc(doc),
			SortText:      group + name,
		})
	}

	if host != nil {
		for name, tf := range env.SnapshotNominalMethods(host) {
			addTypeFn(name, tf, "1_")
		}
		if host == ast.OptionDef || host == ast.ResultDef {
			for name, tf := range env.SnapshotBuiltinMethods(host.DefName().Value) {
				addTypeFn(name, tf, "1_")
			}
		}
	}
	if typ != nil {
		if tag, ok := typechecker.BuiltinMethodTypeTag(typ); ok {
			for name, tf := range env.SnapshotBuiltinMethods(tag) {
				addTypeFn(name, tf, "1_")
			}
		}
		for _, proto := range env.SnapshotProtocols() {
			if typechecker.ProtocolImplMatchesType(proto, typ, env) {
				for _, spec := range proto.MethodList {
					if seen[spec.Name] || (prefix != "" && !strings.HasPrefix(spec.Name, prefix)) {
						continue
					}
					seen[spec.Name] = true
					detail := fmt.Sprintf("(%s)", proto.Name.Value)
					if spec.TemplateSig != nil {
						detail = fmt.Sprintf("%s (%s)", ast.TypeName(spec.TemplateSig), proto.Name.Value)
					}
					sortPfx := "2_"
					if spec.IsAssociated() {
						sortPfx = "0_"
					}
					items = append(items, protocol.CompletionItem{
						Label:         spec.Name,
						Kind:          protocol.CompletionMethod,
						Detail:        detail,
						Documentation: markdownDoc(spec.Doc),
						SortText:      sortPfx + spec.Name,
					})
				}
			}
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].SortText != items[j].SortText {
			return items[i].SortText < items[j].SortText
		}
		return items[i].Label < items[j].Label
	})
	return items
}

func valueReceiverMethods(recvType ast.TypeAsserter, env *typechecker.TypeEnv, prefix string) []protocol.CompletionItem {
	seen := make(map[string]bool)
	var items []protocol.CompletionItem

	addMethod := func(name string, sig *ast.FnType, doc, detailSuffix, sortPfx string) {
		if seen[name] || (prefix != "" && !strings.HasPrefix(name, prefix)) {
			return
		}
		seen[name] = true
		detail := ""
		if sig != nil {
			detail = ast.TypeName(ast.StripReceiverFnType(sig))
		}
		if detailSuffix != "" {
			if detail != "" {
				detail += " " + detailSuffix
			} else {
				detail = detailSuffix
			}
		}
		items = append(items, protocol.CompletionItem{
			Label:         name,
			Kind:          protocol.CompletionMethod,
			Detail:        detail,
			Documentation: markdownDoc(doc),
			SortText:      sortPfx + name,
		})
	}

	// 1. Inherent methods on nominal type / enum (receiver methods only; exclude associated fns).
	if nt, ok := recvType.(*ast.NominalType); ok && nt.Def != nil {
		for name, tf := range env.SnapshotNominalMethods(nt.Def) {
			if tf.IsAssociated {
				continue
			}
			instSig := typechecker.InstantiateInherentMethodSig(tf, nt.TypeArgs)
			addMethod(name, instSig, tf.Doc, "", "0_")
		}
	}
	if et, ok := recvType.(*ast.EnumType); ok && et.Def != nil {
		for name, tf := range env.SnapshotNominalMethods(et.Def) {
			if tf.IsAssociated {
				continue
			}
			instSig := typechecker.InstantiateInherentMethodSig(tf, et.TypeArgs)
			addMethod(name, instSig, tf.Doc, "", "0_")
		}
	}

	// 2. Built-in methods for Vec/List/Map/Str/Bytes/Int/Float/Bool/Option/Result/etc.
	if tag, ok := typechecker.BuiltinMethodTypeTag(recvType); ok {
		for name, tf := range env.SnapshotBuiltinMethods(tag) {
			if tf.IsAssociated {
				continue
			}
			doc := tf.Doc
			if doc == "" && tf.BuiltIn != nil {
				doc = tf.BuiltIn.Doc
			}
			addMethod(name, tf.Sig, doc, "", "0_")
		}
	}

	// 3. In-scope protocol methods satisfied by recvType (receiver methods only).
	for _, proto := range env.SnapshotProtocols() {
		if !typechecker.ProtocolImplMatchesType(proto, recvType, env) {
			continue
		}
		for _, spec := range proto.MethodList {
			if spec.IsAssociated() {
				continue
			}
			addMethod(spec.Name, spec.TemplateSig, spec.Doc, "("+proto.Name.Value+")", "1_")
		}
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].SortText != items[j].SortText {
			return items[i].SortText < items[j].SortText
		}
		return items[i].Label < items[j].Label
	})
	return items
}

func completeStructField(
	ctx context.Context,
	ws *workspace.Workspace,
	fi *workspace.FileIndex,
	pos protocol.Position,
	colonByteCol int,
	prefix string,
) []protocol.CompletionItem {
	env := fi.ScopeAt(pos)
	if env == nil {
		return []protocol.CompletionItem{}
	}

	// Try to determine the exact target *ast.StructType from context:
	// 1. Inside a struct literal constructor: `User { ... :` -> scan backward for `{` then preceding Type name!
	// 2. Inside keyword-first field access: `(:<prefix> user)` -> scan forward for receiver expr on the same line!
	// 3. Inside `-> user\n    :<prefix>` -> splice `:__sero_complete__` and inspect previous pipeline expr type!
	var st *ast.StructType
	var ownerName string

	// Check 1: preceding `Type {` before cursor.
	if candST, candOwner := findEnclosingStructConstructorType(fi, pos, env); candST != nil {
		st = candST
		ownerName = candOwner
	}

	// Check 2: `(:<prefix> recvExpr)` on the current line.
	if st == nil {
		lineStr := fi.LineIndex.LineText(pos.Line)
		afterFrag := strings.TrimSpace(lineStr[colonByteCol+1+len(prefix):])
		if afterFrag != "" {
			// Extract first symbol after space (e.g. `user)` -> `user`).
			firstWord := strings.Fields(afterFrag)[0]
			firstWord = strings.TrimRight(firstWord, ")]}")
			if b, ok := env.Get(firstWord); ok && b.Kind == typechecker.BindValue {
				st, ownerName = extractStructType(b.Type)
			}
		}
	}

	// Check 3: Pipeline `-> user\n    :` or `get_in user [:` — splice `:__sero_complete__` and inspect observed RefStructField!
	if st == nil {
		spliced, sentinelPos := spliceSentinelAt(fi.Content, fi.LineIndex, pos, colonByteCol+1, len(prefix), completionSentinel)
		if tfi := ws.AnalyzeTransient(ctx, fi.FilePath, spliced); tfi != nil {
			if r := tfi.RefAt(sentinelPos); r != nil && r.Kind == typechecker.RefStructField && r.Type != nil {
				st, ownerName = extractStructType(r.Type)
			}
			if st == nil {
				// Also inspect `get_in` / `assoc_in` / `update` / `update_in` target expr on the current line.
				lineStr := fi.LineIndex.LineText(pos.Line)
				for _, macroName := range []string{"get_in ", "assoc_in ", "update ", "update_in "} {
					if idx := strings.Index(lineStr, macroName); idx >= 0 && idx < colonByteCol {
						rest := strings.TrimSpace(lineStr[idx+len(macroName) : colonByteCol])
						fields := strings.Fields(rest)
						if len(fields) > 0 {
							if b, ok := env.Get(fields[0]); ok && b.Kind == typechecker.BindValue {
								st, ownerName = extractStructType(b.Type)
								break
							}
						}
					}
				}
			}
			if st == nil {
				if prev := findDotReceiverExpr(tfi, sentinelPos, sentinelPos); prev != nil {
					st, ownerName = extractStructType(prev.Type)
				}
			}
		}
	}

	if st == nil || st.Entries == nil {
		return []protocol.CompletionItem{}
	}

	keys := make([]string, 0, len(st.Entries))
	for k := range st.Entries {
		name := strings.TrimPrefix(k, ":")
		if prefix != "" && !strings.HasPrefix(name, prefix) {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	items := make([]protocol.CompletionItem, 0, len(keys))
	for _, k := range keys {
		ft := st.Entries[k]
		name := strings.TrimPrefix(k, ":")
		detail := ast.TypeName(ft.Type)
		if ownerName != "" {
			detail = fmt.Sprintf("%s (%s)", detail, ownerName)
		}
		items = append(items, protocol.CompletionItem{
			Label:         name,
			Kind:          protocol.CompletionField,
			Detail:        detail,
			Documentation: markdownDoc(ft.Doc),
			FilterText:    name,
			InsertText:    name,
			SortText:      "0_" + name,
		})
	}
	return items
}

func findEnclosingStructConstructorType(fi *workspace.FileIndex, pos protocol.Position, env *typechecker.TypeEnv) (*ast.StructType, string) {
	offset := fi.LineIndex.PositionToOffset(pos)
	if offset > len(fi.Content) {
		offset = len(fi.Content)
	}
	// Walk backwards tracking brace depth to find the opening `{` enclosing the cursor.
	depth := 0
	openBrace := -1
	for i := offset - 1; i >= 0; i-- {
		switch fi.Content[i] {
		case '}':
			depth++
		case '{':
			if depth == 0 {
				openBrace = i
				goto found
			}
			depth--
		}
	}
found:
	if openBrace < 0 {
		return nil, ""
	}
	// Look immediately before `{` (skipping whitespace) for a struct type name `User` or `(Box Int)`.
	j := openBrace - 1
	for j >= 0 && (fi.Content[j] == ' ' || fi.Content[j] == '\t' || fi.Content[j] == '\n' || fi.Content[j] == '\r') {
		j--
	}
	if j < 0 {
		return nil, ""
	}
	wEnd := j + 1
	wStart := j
	for wStart > 0 && isIdentByte(fi.Content[wStart-1]) {
		wStart--
	}
	word := fi.Content[wStart:wEnd]
	if word == "" {
		return nil, ""
	}
	if b, ok := env.Get(word); ok {
		switch b.Kind {
		case typechecker.BindType:
			return extractStructType(b.Type)
		case typechecker.BindNominalDef:
			if nd, ok := b.Def.(*ast.NominalDef); ok && nd.IsStruct {
				if st, ok := nd.Body.(*ast.StructType); ok {
					return st, nd.Name.Value
				}
			}
		case typechecker.BindAlias:
			if al, ok := b.Def.(*ast.TypeAlias); ok {
				return extractStructType(al.Resolved)
			}
		}
	}
	return nil, ""
}

func extractStructType(t ast.TypeAsserter) (*ast.StructType, string) {
	if t == nil {
		return nil, ""
	}
	switch v := t.(type) {
	case *ast.StructType:
		if v.Entries != nil {
			return v, ""
		}
	case *ast.NominalType:
		if v.Def != nil && v.Def.IsStruct {
			if st, ok := v.InstantiatedBody().(*ast.StructType); ok {
				return st, v.Def.Name.Value
			}
		}
	}
	return nil, ""
}

func completeGeneralScope(fi *workspace.FileIndex, pos protocol.Position, prefix string) []protocol.CompletionItem {
	seen := make(map[string]bool)
	var items []protocol.CompletionItem

	if env := fi.ScopeAt(pos); env != nil {
		bindings := env.SnapshotBindings()
		names := make([]string, 0, len(bindings))
		for name := range bindings {
			if strings.HasPrefix(name, "__") && !strings.HasPrefix(prefix, "__") {
				continue
			}
			if prefix != "" && !strings.HasPrefix(name, prefix) {
				continue
			}
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			b := bindings[name]
			seen[name] = true
			rank := "2_"
			if b.ScopeID > 0 {
				rank = "0_"
			} else if b.ModKey != "" && b.ModKey == fi.ModuleKey {
				rank = "1_"
			}
			items = append(items, completionItemForBinding(name, b, rank))
		}
	}

	// Core prelude macros & user macros defined in this file.
	for _, d := range fi.Defs {
		if d.Kind == typechecker.DefMacro && !seen[d.Name] && (prefix == "" || strings.HasPrefix(d.Name, prefix)) {
			seen[d.Name] = true
			items = append(items, protocol.CompletionItem{
				Label:         d.Name,
				Kind:          protocol.CompletionFunction,
				Detail:        "macro",
				Documentation: markdownDoc(d.Doc),
				SortText:      "1_" + d.Name,
			})
		}
	}
	for _, name := range evaluator.CorePreludeNames {
		if seen[name] || (prefix != "" && !strings.HasPrefix(name, prefix)) {
			continue
		}
		seen[name] = true
		items = append(items, protocol.CompletionItem{
			Label:    name,
			Kind:     protocol.CompletionFunction,
			Detail:   "core prelude",
			SortText: "2_" + name,
		})
	}

	// Special forms & contextual `where`.
	for _, sf := range append(append([]string(nil), ast.SpecialForms...), "where") {
		if sf == "." || sf == "`" || seen[sf] {
			continue
		}
		if prefix != "" && !strings.HasPrefix(sf, prefix) {
			continue
		}
		seen[sf] = true
		items = append(items, protocol.CompletionItem{
			Label:    sf,
			Kind:     protocol.CompletionKeyword,
			Detail:   "special form",
			SortText: "3_" + sf,
		})
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].SortText != items[j].SortText {
			return items[i].SortText < items[j].SortText
		}
		return items[i].Label < items[j].Label
	})
	return items
}

func completionItemForBinding(name string, b typechecker.Binding, rank string) protocol.CompletionItem {
	doc := b.Doc
	if doc == "" {
		doc = ast.BuiltinTypeDoc(name)
	}
	if b.Def != nil {
		return completionItemForNode(name, b.Def, doc, rank)
	}
	kind := protocol.CompletionVariable
	detail := ""
	if b.Type != nil && !ast.IsErrorType(b.Type) {
		detail = ast.TypeName(b.Type)
		if _, isFn := b.Type.(*ast.FnType); isFn {
			kind = protocol.CompletionFunction
		}
	}
	return protocol.CompletionItem{
		Label:         name,
		Kind:          kind,
		Detail:        detail,
		Documentation: markdownDoc(doc),
		SortText:      rank + name,
	}
}

func completionItemForNode(name string, node ast.Node, fallbackDoc, rank string) protocol.CompletionItem {
	doc := fallbackDoc
	kind := protocol.CompletionVariable
	detail := ""
	switch n := node.(type) {
	case *ast.Fn:
		kind = protocol.CompletionFunction
		if n.Type != nil {
			detail = ast.TypeName(n.Type)
		}
		if doc == "" {
			doc = n.Doc
		}
	case *ast.BuiltIn:
		kind = protocol.CompletionFunction
		if n.Type != nil {
			detail = ast.TypeName(n.Type)
		}
		if doc == "" {
			doc = n.Doc
		}
	case *ast.Macro:
		kind = protocol.CompletionFunction
		detail = "macro"
		if doc == "" {
			doc = n.Doc
		}
	case *ast.NominalDef:
		if n.IsStruct {
			kind = protocol.CompletionStruct
		} else {
			kind = protocol.CompletionClass
		}
		detail = formatNominalDefPreview(n)
		if doc == "" {
			doc = n.Doc
		}
	case *ast.NominalType:
		if n.Def != nil && n.Def.IsStruct {
			kind = protocol.CompletionStruct
		} else {
			kind = protocol.CompletionClass
		}
		detail = ast.TypeName(n)
		if doc == "" && n.Def != nil {
			doc = n.Def.Doc
		}
	case *ast.EnumDef:
		kind = protocol.CompletionEnum
		detail = "enum " + n.Name.Value
		if doc == "" {
			doc = n.Doc
		}
	case *ast.EnumType:
		kind = protocol.CompletionEnum
		detail = ast.TypeName(n)
		if doc == "" && n.Def != nil {
			doc = n.Def.Doc
		}
	case *ast.EnumConstructor:
		kind = protocol.CompletionEnumMember
		if n.Type != nil {
			detail = ast.TypeName(n.Type)
		}
		if doc == "" && n.Variant != nil {
			doc = n.Variant.Doc
		}
	case *ast.EnumValue:
		kind = protocol.CompletionEnumMember
		if n.Type != nil {
			detail = ast.TypeName(n.Type)
		}
		if doc == "" && n.Def != nil {
			if v := n.Def.Variant(n.Variant); v != nil {
				doc = v.Doc
			}
		}
	case *ast.Protocol:
		kind = protocol.CompletionInterface
		detail = "protocol " + n.Name.Value
		if doc == "" {
			doc = n.Doc
		}
	case *ast.TypeAlias:
		kind = protocol.CompletionClass
		detail = n.String()
		if doc == "" {
			doc = n.Doc
		}
	case *ast.Module:
		kind = protocol.CompletionModule
		detail = "module " + n.String()
	case *ast.StaticValue:
		kind = protocol.CompletionConstant
		if n.Type != nil {
			detail = ast.TypeName(n.Type)
		}
		if doc == "" {
			doc = n.Doc
		}
	default:
		if ta, ok := node.(ast.TypeAsserter); ok {
			kind = protocol.CompletionClass
			detail = ast.TypeName(ta)
		} else if t := node.GetType(); t != nil {
			detail = ast.TypeName(t)
		}
	}
	if doc == "" {
		doc = ast.BuiltinTypeDoc(name)
	}
	return protocol.CompletionItem{
		Label:         name,
		Kind:          kind,
		Detail:        detail,
		Documentation: markdownDoc(doc),
		SortText:      rank + name,
	}
}

func markdownDoc(doc string) *protocol.MarkupContent {
	doc = strings.TrimSpace(doc)
	if doc == "" {
		return nil
	}
	return &protocol.MarkupContent{
		Kind:  protocol.MarkupMarkdown,
		Value: doc,
	}
}

// spliceSentinelAt replaces `replaceLen` bytes starting at `insertByteCol` on `pos.Line`
// with `sentinel`, and balances any unclosed `(`/`[`/`{` on that line so the parser
// produces a valid AST for transient completion analysis.
func spliceSentinelAt(content string, li *protocol.LineIndex, pos protocol.Position, insertByteCol, replaceLen int, sentinel string) (string, protocol.Position) {
	lineStart := li.LineStartOffset(pos.Line)
	absStart := lineStart + insertByteCol
	if absStart > len(content) {
		absStart = len(content)
	}
	absEnd := absStart + replaceLen
	if absEnd > len(content) {
		absEnd = len(content)
	}

	// Compute unbalanced opening delimiters on the current line up to absStart.
	lineToCursor := content[lineStart:absStart]
	var stack []byte
	inStr := false
	esc := false
	for i := 0; i < len(lineToCursor); i++ {
		ch := lineToCursor[i]
		if inStr {
			if esc {
				esc = false
			} else if ch == '\\' {
				esc = true
			} else if ch == '"' {
				inStr = false
			}
			continue
		}
		switch ch {
		case ';':
			i = len(lineToCursor) // comment
		case '"':
			inStr = true
		case '(':
			stack = append(stack, ')')
		case '[':
			stack = append(stack, ']')
		case '{':
			stack = append(stack, '}')
		case ')', ']', '}':
			if len(stack) > 0 && stack[len(stack)-1] == ch {
				stack = stack[:len(stack)-1]
			}
		}
	}

	// Check if matching closers already exist right after absEnd on the same line.
	restOfLineEnd := absEnd
	for restOfLineEnd < len(content) && content[restOfLineEnd] != '\n' {
		restOfLineEnd++
	}
	restOfLine := content[absEnd:restOfLineEnd]
	for i := 0; i < len(restOfLine) && len(stack) > 0; i++ {
		ch := restOfLine[i]
		if ch == stack[len(stack)-1] {
			stack = stack[:len(stack)-1]
		}
	}

	var closing strings.Builder
	for i := len(stack) - 1; i >= 0; i-- {
		closing.WriteByte(stack[i])
	}

	// Inside `{:...}`, also provide a placeholder Nil value before `}` so struct literal parses cleanly.
	insertText := sentinel
	if len(stack) > 0 && stack[len(stack)-1] == '}' && insertByteCol > 0 && content[absStart-1] == ':' {
		insertText = sentinel + " Nil"
	}

	spliced := content[:absStart] + insertText + closing.String() + content[absEnd:]
	splicedLI := protocol.NewLineIndex(spliced)
	sentinelPos := splicedLI.OffsetToPosition(absStart)
	return spliced, sentinelPos
}
