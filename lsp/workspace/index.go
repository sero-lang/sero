package workspace

import (
	"fmt"
	"sort"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/lsp/protocol"
	"github.com/sero-lang/sero/tokens"
	"github.com/sero-lang/sero/typechecker"
)

// SymbolID uniquely identifies a semantic entity across lexical scopes and modules.
// Examples:
//   - local:/abs/a.sr:4:x
//   - sym:pkg:app@local/math:add
//   - proto:pkg:app@local:Printable.show
//   - method:pkg:app@local:User.greet
//   - field:pkg:app@local:User::name
//   - builtin:Vec.map
type SymbolID string

// Diag is an internal diagnostic with 1-based byte coordinates before UTF-16 conversion.
type Diag struct {
	FilePath string
	Line     int
	Col      int
	EndLine  int
	EndCol   int
	Severity protocol.DiagnosticSeverity
	Source   string
	Message  string
}

// IndexedDef records one user-written definition/binding in a file.
type IndexedDef struct {
	ID           SymbolID
	Kind         typechecker.DefKind
	Name         string
	Token        *tokens.Token
	FormToken    *tokens.Token
	EndToken     *tokens.Token
	Type         ast.TypeAsserter
	Doc          string
	OwnerKey     string
	OwnerName    string
	ScopeID      int
	DefNode      any
	IsLiteralRHS bool
	IsAnonParam  bool
	IsAssociated bool
}

// IndexedRef records one user-written reference in a file.
type IndexedRef struct {
	ID               SymbolID
	Kind             typechecker.RefKind
	Token            *tokens.Token
	Name             string
	Type             ast.TypeAsserter
	TargetToken      *tokens.Token
	TargetModKey     string
	TargetOwner      string
	TargetName       string
	TargetScope      int
	TargetDoc        string
	TargetNode       any
	IsWrite          bool
	IsAssociated     bool
	IsBuiltin        bool
	IsProtocolMethod bool
}

// IndexedMacroRef records a resolved macro invocation (e.g. `cond`, `->`, user macro).
type IndexedMacroRef struct {
	ID          SymbolID
	Token       *tokens.Token
	Name        string
	Macro       *ast.Macro
	OwnerMod    *ast.Module
	TargetToken *tokens.Token
	TargetMod   string
	Doc         string
	IsDefault   bool
}

// IndexedExpr records an inferred type for an AST node located in this file.
type IndexedExpr struct {
	Node     ast.Node
	StartTok *tokens.Token
	EndTok   *tokens.Token
	Type     ast.TypeAsserter
}

// IndexedCall records a call expression for Signature Help.
type IndexedCall struct {
	CallForm     *ast.List
	StartTok     *tokens.Token
	EndTok       *tokens.Token
	CalleeName   string
	FnType       *ast.FnType
	Doc          string
	Args         []ast.Node
	IsMethodCall bool
}

// IndexedScope records a lexical TypeEnv covering a span of lines/cols.
type IndexedScope struct {
	StartTok *tokens.Token
	EndTok   *tokens.Token
	ScopeID  int
	Env      *typechecker.TypeEnv
}

// FileIndex holds the complete semantic analysis results for a single source file.
type FileIndex struct {
	FilePath    string
	ModuleKey   string
	IsXDN       bool
	Content     string
	LineIndex   *protocol.LineIndex
	Tokens      []*tokens.Token
	Diagnostics []Diag
	Defs        []IndexedDef
	Refs        []IndexedRef
	MacroRefs   []IndexedMacroRef
	Exprs       []IndexedExpr
	Calls       []IndexedCall
	Scopes      []IndexedScope
	ModuleEnv   *typechecker.TypeEnv
	AST         *ast.List
}

// CanonicalDefID builds the canonical SymbolID for a DefEvent.
func CanonicalDefID(filePath, moduleKey string, ev typechecker.DefEvent) SymbolID {
	ownerKey := ev.OwnerKey
	if ownerKey == "" {
		ownerKey = moduleKey
	}
	switch ev.Kind {
	case typechecker.DefVar, typechecker.DefParam, typechecker.DefMatchBind:
		if ev.ScopeID > 0 {
			return SymbolID(fmt.Sprintf("local:%s:%d:%s", filePath, ev.ScopeID, ev.Name))
		}
		return SymbolID(fmt.Sprintf("sym:%s:%s", ownerKey, ev.Name))
	case typechecker.DefAnno:
		if ev.OwnerName != "" {
			return SymbolID(fmt.Sprintf("method:%s:%s.%s", ownerKey, ev.OwnerName, ev.Name))
		}
		if ev.ScopeID > 0 {
			return SymbolID(fmt.Sprintf("local:%s:%d:%s", filePath, ev.ScopeID, ev.Name))
		}
		return SymbolID(fmt.Sprintf("sym:%s:%s", ownerKey, ev.Name))
	case typechecker.DefFunc:
		if ev.ScopeID > 0 {
			return SymbolID(fmt.Sprintf("local:%s:%d:%s", filePath, ev.ScopeID, ev.Name))
		}
		return SymbolID(fmt.Sprintf("sym:%s:%s", ownerKey, ev.Name))
	case typechecker.DefProtocolMethod, typechecker.DefImplMethod:
		return SymbolID(fmt.Sprintf("proto:%s:%s.%s", ownerKey, ev.OwnerName, ev.Name))
	case typechecker.DefInherentMethod:
		return SymbolID(fmt.Sprintf("method:%s:%s.%s", ownerKey, ev.OwnerName, ev.Name))
	case typechecker.DefStructField:
		return SymbolID(fmt.Sprintf("field:%s:%s:%s", ownerKey, ev.OwnerName, ev.Name))
	case typechecker.DefTypeParam:
		return SymbolID(fmt.Sprintf("tparam:%s:%s:%s", filePath, ev.OwnerName, ev.Name))
	case typechecker.DefImportAlias:
		return SymbolID(fmt.Sprintf("alias:%s:%d:%s", filePath, ev.ScopeID, ev.Name))
	default:
		return SymbolID(fmt.Sprintf("sym:%s:%s", ownerKey, ev.Name))
	}
}

// CanonicalRefID builds the canonical SymbolID for a RefEvent so defs and refs match 1-to-1.
func CanonicalRefID(filePath, moduleKey string, ev typechecker.RefEvent) SymbolID {
	if ev.IsBuiltin {
		if ev.IsProtocolMethod && ev.TargetOwner != "" {
			return SymbolID(fmt.Sprintf("builtin:%s.%s", ev.TargetOwner, ev.TargetName))
		}
		if ev.TargetOwner != "" {
			return SymbolID(fmt.Sprintf("builtin:%s.%s", ev.TargetOwner, ev.TargetName))
		}
		return SymbolID(fmt.Sprintf("builtin:%s", ev.TargetName))
	}
	targetMod := ev.TargetModKey
	if targetMod == "" {
		targetMod = moduleKey
	}
	switch ev.Kind {
	case typechecker.RefStructField:
		if ev.TargetOwner != "" {
			return SymbolID(fmt.Sprintf("field:%s:%s:%s", targetMod, ev.TargetOwner, ev.TargetName))
		}
		return SymbolID(fmt.Sprintf("field:anon:%s", ev.TargetName))
	case typechecker.RefMethod:
		if ev.IsProtocolMethod {
			return SymbolID(fmt.Sprintf("proto:%s:%s.%s", targetMod, ev.TargetOwner, ev.TargetName))
		}
		return SymbolID(fmt.Sprintf("method:%s:%s.%s", targetMod, ev.TargetOwner, ev.TargetName))
	case typechecker.RefImportPath:
		return SymbolID(fmt.Sprintf("mod:%s", ev.TargetModKey))
	case typechecker.RefModule:
		return SymbolID(fmt.Sprintf("alias:%s:%d:%s", filePath, ev.TargetScope, ev.TargetName))
	case typechecker.RefTypeParam:
		return SymbolID(fmt.Sprintf("tparam:%s:%d:%s", filePath, ev.TargetScope, ev.TargetName))
	default:
		if ev.TargetScope > 0 {
			defFile := filePath
			if ev.TargetToken != nil && ev.TargetToken.FilePath != "" {
				defFile = ev.TargetToken.FilePath
			}
			return SymbolID(fmt.Sprintf("local:%s:%d:%s", defFile, ev.TargetScope, ev.TargetName))
		}
		return SymbolID(fmt.Sprintf("sym:%s:%s", targetMod, ev.TargetName))
	}
}

// moduleObserver implements typechecker.CheckObserver for a directory module,
// routing each event into the owning file's FileIndex based on tok.FilePath
// (naturally filtering out macro-synthetic tokens pointing into core/macros.sr!).
type moduleObserver struct {
	moduleKey string
	files     map[string]*FileIndex
}

func newModuleObserver(moduleKey string, files map[string]*FileIndex) *moduleObserver {
	return &moduleObserver{
		moduleKey: moduleKey,
		files:     files,
	}
}

func (o *moduleObserver) fileForToken(tok *tokens.Token) *FileIndex {
	if tok == nil || tok.FilePath == "" || tok.Line <= 0 {
		return nil
	}
	if fi, ok := o.files[tok.FilePath]; ok {
		return fi
	}
	clean := cleanPath(tok.FilePath)
	return o.files[clean]
}

func (o *moduleObserver) OnDef(ev typechecker.DefEvent) {
	fi := o.fileForToken(ev.Token)
	if fi == nil {
		return
	}
	id := CanonicalDefID(fi.FilePath, o.moduleKey, ev)
	fi.Defs = append(fi.Defs, IndexedDef{
		ID:           id,
		Kind:         ev.Kind,
		Name:         ev.Name,
		Token:        ev.Token,
		FormToken:    ev.FormToken,
		EndToken:     ev.EndToken,
		Type:         ev.Type,
		Doc:          ev.Doc,
		OwnerKey:     ev.OwnerKey,
		OwnerName:    ev.OwnerName,
		ScopeID:      ev.ScopeID,
		DefNode:      ev.DefNode,
		IsLiteralRHS: ev.IsLiteralRHS,
		IsAnonParam:  ev.IsAnonParam,
		IsAssociated: ev.IsAssociated,
	})
}

func (o *moduleObserver) OnRef(ev typechecker.RefEvent) {
	fi := o.fileForToken(ev.Token)
	if fi == nil {
		return
	}
	id := CanonicalRefID(fi.FilePath, o.moduleKey, ev)
	fi.Refs = append(fi.Refs, IndexedRef{
		ID:               id,
		Kind:             ev.Kind,
		Token:            ev.Token,
		Name:             ev.Name,
		Type:             ev.Type,
		TargetToken:      ev.TargetToken,
		TargetModKey:     ev.TargetModKey,
		TargetOwner:      ev.TargetOwner,
		TargetName:       ev.TargetName,
		TargetScope:      ev.TargetScope,
		TargetDoc:        ev.TargetDoc,
		TargetNode:       ev.TargetNode,
		IsWrite:          ev.IsWrite,
		IsAssociated:     ev.IsAssociated,
		IsBuiltin:        ev.IsBuiltin,
		IsProtocolMethod: ev.IsProtocolMethod,
	})
}

func (o *moduleObserver) OnExpr(ev typechecker.ExprEvent) {
	if ev.Node == nil || ev.Type == nil {
		return
	}
	startTok := firstNodeToken(ev.Node)
	fi := o.fileForToken(startTok)
	if fi == nil {
		return
	}
	endTok := lastNodeToken(ev.Node)
	if endTok == nil {
		endTok = startTok
	}
	fi.Exprs = append(fi.Exprs, IndexedExpr{
		Node:     ev.Node,
		StartTok: startTok,
		EndTok:   endTok,
		Type:     ev.Type,
	})
}

func (o *moduleObserver) OnCall(ev typechecker.CallEvent) {
	if ev.CallForm == nil || ev.FnType == nil {
		return
	}
	startTok := firstNodeToken(ev.CallForm)
	fi := o.fileForToken(startTok)
	if fi == nil {
		return
	}
	endTok := lastNodeToken(ev.CallForm)
	if endTok == nil {
		endTok = startTok
	}
	fi.Calls = append(fi.Calls, IndexedCall{
		CallForm:     ev.CallForm,
		StartTok:     startTok,
		EndTok:       endTok,
		CalleeName:   ev.CalleeName,
		FnType:       ev.FnType,
		Doc:          ev.Doc,
		Args:         ev.Args,
		IsMethodCall: ev.IsMethodCall,
	})
}

func (o *moduleObserver) OnScope(ev typechecker.ScopeEvent) {
	fi := o.fileForToken(ev.StartToken)
	if fi == nil {
		return
	}
	endTok := ev.EndToken
	if endTok == nil {
		endTok = ev.StartToken
	}
	fi.Scopes = append(fi.Scopes, IndexedScope{
		StartTok: ev.StartToken,
		EndTok:   endTok,
		ScopeID:  ev.ScopeID,
		Env:      ev.Env,
	})
}

func (o *moduleObserver) OnMacroRef(tok *tokens.Token, macro *ast.Macro, ownerMod *ast.Module) {
	fi := o.fileForToken(tok)
	if fi == nil || macro == nil {
		return
	}
	var targetTok *tokens.Token
	if macro.Name != nil {
		targetTok = macro.Name.GetToken()
	}
	modKey := macro.ModuleKey
	if modKey == "" && ownerMod != nil {
		modKey = ownerMod.ModuleKey
	}
	name := ""
	if macro.Name != nil {
		name = macro.Name.String()
	}
	id := SymbolID(fmt.Sprintf("sym:%s:%s", modKey, name))
	fi.MacroRefs = append(fi.MacroRefs, IndexedMacroRef{
		ID:          id,
		Token:       tok,
		Name:        name,
		Macro:       macro,
		OwnerMod:    ownerMod,
		TargetToken: targetTok,
		TargetMod:   modKey,
		Doc:         macro.Doc,
		IsDefault:   modKey == "core",
	})
}

// --- Position query helpers on FileIndex ---

// TokenContains reports whether 1-based byte (line, col) falls inside tok's span.
func TokenContains(tok *tokens.Token, line, col int) bool {
	if tok == nil || tok.Line <= 0 {
		return false
	}
	startLine, startCol := tok.Line, tok.Col
	if startCol <= 0 {
		startCol = 1
	}
	endLine, endCol := tok.EndLine, tok.EndCol
	if endLine <= 0 || endCol <= 0 {
		endLine = startLine
		spanLen := len(tok.Literal)
		if spanLen < 1 {
			spanLen = 1
		}
		endCol = startCol + spanLen
	}
	if line < startLine || line > endLine {
		return false
	}
	if line == startLine && col < startCol {
		return false
	}
	if line == endLine && col >= endCol {
		return false
	}
	return true
}

// SpanContains reports whether 1-based byte (line, col) falls within [startTok, endTok].
func SpanContains(startTok, endTok *tokens.Token, line, col int) bool {
	if startTok == nil || startTok.Line <= 0 {
		return false
	}
	if endTok == nil || endTok.Line <= 0 {
		return TokenContains(startTok, line, col)
	}
	sLine, sCol := startTok.Line, startTok.Col
	eLine, eCol := endTok.EndLine, endTok.EndCol
	if eLine <= 0 {
		eLine = endTok.Line
		eCol = endTok.Col + len(endTok.Literal)
	}
	if line < sLine || line > eLine {
		return false
	}
	if line == sLine && col < sCol {
		return false
	}
	if line == eLine && col > eCol {
		return false
	}
	return true
}

func spanSize(startTok, endTok *tokens.Token) int {
	if startTok == nil {
		return 1 << 30
	}
	if endTok == nil {
		return len(startTok.Literal)
	}
	eLine := endTok.EndLine
	eCol := endTok.EndCol
	if eLine <= 0 {
		eLine = endTok.Line
		eCol = endTok.Col + len(endTok.Literal)
	}
	return (eLine-startTok.Line)*10000 + (eCol - startTok.Col)
}

// DefAt returns the definition whose identifier token contains pos, if any.
func (fi *FileIndex) DefAt(pos protocol.Position) *IndexedDef {
	if fi == nil || fi.LineIndex == nil {
		return nil
	}
	line, col := fi.LineIndex.LSPToBytePos(pos)
	for i := range fi.Defs {
		if TokenContains(fi.Defs[i].Token, line, col) {
			return &fi.Defs[i]
		}
	}
	// Also check one byte left for end-of-identifier cursor placement.
	if col > 1 {
		for i := range fi.Defs {
			if TokenContains(fi.Defs[i].Token, line, col-1) {
				return &fi.Defs[i]
			}
		}
	}
	return nil
}

// RefAt returns the reference whose token contains pos, if any.
func (fi *FileIndex) RefAt(pos protocol.Position) *IndexedRef {
	if fi == nil || fi.LineIndex == nil {
		return nil
	}
	line, col := fi.LineIndex.LSPToBytePos(pos)
	for i := range fi.Refs {
		if TokenContains(fi.Refs[i].Token, line, col) {
			return &fi.Refs[i]
		}
	}
	if col > 1 {
		for i := range fi.Refs {
			if TokenContains(fi.Refs[i].Token, line, col-1) {
				return &fi.Refs[i]
			}
		}
	}
	return nil
}

// MacroRefAt returns the macro invocation whose head token contains pos, if any.
func (fi *FileIndex) MacroRefAt(pos protocol.Position) *IndexedMacroRef {
	if fi == nil || fi.LineIndex == nil {
		return nil
	}
	line, col := fi.LineIndex.LSPToBytePos(pos)
	for i := range fi.MacroRefs {
		if TokenContains(fi.MacroRefs[i].Token, line, col) {
			return &fi.MacroRefs[i]
		}
	}
	if col > 1 {
		for i := range fi.MacroRefs {
			if TokenContains(fi.MacroRefs[i].Token, line, col-1) {
				return &fi.MacroRefs[i]
			}
		}
	}
	return nil
}

// ExprAt returns the tightest enclosing inferred expression at pos, if any.
func (fi *FileIndex) ExprAt(pos protocol.Position) *IndexedExpr {
	if fi == nil || fi.LineIndex == nil {
		return nil
	}
	line, col := fi.LineIndex.LSPToBytePos(pos)
	var best *IndexedExpr
	bestSize := 1 << 30
	for i := range fi.Exprs {
		ex := &fi.Exprs[i]
		if SpanContains(ex.StartTok, ex.EndTok, line, col) {
			sz := spanSize(ex.StartTok, ex.EndTok)
			if sz < bestSize {
				bestSize = sz
				best = ex
			}
		}
	}
	return best
}

// ScopeAt returns the innermost lexical TypeEnv enclosing pos (falling back to ModuleEnv).
func (fi *FileIndex) ScopeAt(pos protocol.Position) *typechecker.TypeEnv {
	if fi == nil || fi.LineIndex == nil {
		return nil
	}
	line, col := fi.LineIndex.LSPToBytePos(pos)
	var best *IndexedScope
	bestSize := 1 << 30
	for i := range fi.Scopes {
		sc := &fi.Scopes[i]
		if SpanContains(sc.StartTok, sc.EndTok, line, col) {
			sz := spanSize(sc.StartTok, sc.EndTok)
			if sz <= bestSize {
				bestSize = sz
				best = sc
			}
		}
	}
	if best != nil && best.Env != nil {
		return best.Env
	}
	return fi.ModuleEnv
}

// CallAt returns the innermost call form enclosing pos (for Signature Help).
func (fi *FileIndex) CallAt(pos protocol.Position) *IndexedCall {
	if fi == nil || fi.LineIndex == nil {
		return nil
	}
	line, col := fi.LineIndex.LSPToBytePos(pos)
	var best *IndexedCall
	bestSize := 1 << 30
	for i := range fi.Calls {
		c := &fi.Calls[i]
		if SpanContains(c.StartTok, c.EndTok, line, col) {
			sz := spanSize(c.StartTok, c.EndTok)
			if sz <= bestSize {
				bestSize = sz
				best = c
			}
		}
	}
	return best
}

// DefByID finds a definition in this file by canonical SymbolID (preferring non-anno defs).
func (fi *FileIndex) DefByID(id SymbolID) *IndexedDef {
	if fi == nil {
		return nil
	}
	var fallback *IndexedDef
	for i := range fi.Defs {
		if fi.Defs[i].ID == id {
			if fi.Defs[i].Kind != typechecker.DefAnno {
				return &fi.Defs[i]
			}
			if fallback == nil {
				fallback = &fi.Defs[i]
			}
		}
	}
	return fallback
}

// firstNodeToken finds the earliest source token in node.
func firstNodeToken(node ast.Node) *tokens.Token {
	if node == nil {
		return nil
	}
	switch n := node.(type) {
	case *ast.List:
		if n == nil {
			return nil
		}
		if n.Token.Line > 0 && n.Token.Type != tokens.INDENT {
			tok := n.Token
			return &tok
		}
		for _, el := range n.Value {
			if tok := firstNodeToken(el); tok != nil {
				return tok
			}
		}
		if n.Token.Line > 0 {
			tok := n.Token
			return &tok
		}
	case *ast.Vector:
		if n == nil {
			return nil
		}
		if n.Token != nil && n.Token.Line > 0 {
			return n.Token
		}
		for _, el := range n.Value {
			if tok := firstNodeToken(el); tok != nil {
				return tok
			}
		}
	case *ast.Struct:
		if n == nil {
			return nil
		}
		if n.Token != nil && n.Token.Line > 0 {
			return n.Token
		}
		keys := make([]string, 0, len(n.Entries))
		for k := range n.Entries {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if tok := n.Entries[k].Key.GetToken(); tok != nil && tok.Line > 0 {
				return tok
			}
		}
	default:
		if tok := node.GetToken(); tok != nil && tok.Line > 0 {
			return tok
		}
	}
	return nil
}

// lastNodeToken finds the rightmost source token in node.
func lastNodeToken(node ast.Node) *tokens.Token {
	if node == nil {
		return nil
	}
	switch n := node.(type) {
	case *ast.List:
		if n == nil {
			return nil
		}
		for i := len(n.Value) - 1; i >= 0; i-- {
			if tok := lastNodeToken(n.Value[i]); tok != nil {
				return tok
			}
		}
		if n.Token.Line > 0 {
			tok := n.Token
			return &tok
		}
	case *ast.Vector:
		if n == nil {
			return nil
		}
		for i := len(n.Value) - 1; i >= 0; i-- {
			if tok := lastNodeToken(n.Value[i]); tok != nil {
				return tok
			}
		}
		if n.Token != nil && n.Token.Line > 0 {
			return n.Token
		}
	case *ast.Struct:
		if n == nil {
			return nil
		}
		var best *tokens.Token
		for _, f := range n.Entries {
			for _, candidate := range []*tokens.Token{f.Key.GetToken(), lastNodeToken(f.Value)} {
				if candidate != nil && candidate.Line > 0 {
					if best == nil || candidate.Line > best.Line || (candidate.Line == best.Line && candidate.Col > best.Col) {
						best = candidate
					}
				}
			}
		}
		if best != nil {
			return best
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
