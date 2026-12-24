package typechecker

import (
	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

// DefKind classifies a definition observed during Phase 2 static checking.
type DefKind int

const (
	DefVar DefKind = iota
	DefParam
	DefMatchBind
	DefFunc
	DefAnno
	DefMacro
	DefStruct
	DefStructField
	DefType
	DefEnum
	DefEnumVariant
	DefAlias
	DefProtocol
	DefProtocolMethod
	DefImplMethod
	DefInherentMethod
	DefTypeParam
	DefImportAlias
)

// DefEvent reports a declaration or binding observed by Checker.Observer.
type DefEvent struct {
	Kind         DefKind
	Name         string
	Token        *tokens.Token
	FormToken    *tokens.Token
	EndToken     *tokens.Token // optional last token of enclosing declaration form
	Type         ast.TypeAsserter
	Doc          string
	OwnerKey     string // canonical ModuleKey or protocol/host key
	OwnerName    string // enclosing struct/enum/protocol/type name
	ScopeID      int    // 0 = module/top-level, >0 = lexical child scope
	DefNode      any    // underlying AST def node (*ast.NominalDef, *ast.TypeFn, *ast.Protocol, etc.)
	IsLiteralRHS bool   // true when def/let RHS is a trivial literal (for inlayHint filtering)
	IsAnonParam  bool   // true for anonymous `fn` parameters (inferred, shown in inlayHints)
	IsAssociated bool   // true for associated Type.fn or associated protocol methods
}

// RefKind classifies a symbol/type/method/field/import reference observed in Phase 2.
type RefKind int

const (
	RefValue RefKind = iota
	RefType
	RefProtocol
	RefTypeParam
	RefModule
	RefModuleMember
	RefMethod
	RefStructField
	RefImportPath
	RefImportSelective
)

// RefEvent reports a resolved reference observed by Checker.Observer.
type RefEvent struct {
	Kind             RefKind
	Token            *tokens.Token
	Name             string
	Type             ast.TypeAsserter
	TargetToken      *tokens.Token
	TargetModKey     string
	TargetOwner      string // protocol/type/struct name owning method/field/variant
	TargetName       string // canonical target name
	TargetScope      int    // lexical scope ID of local target (0 = module/global)
	TargetDoc        string
	TargetNode       any
	IsWrite          bool
	IsAssociated     bool
	IsBuiltin        bool
	IsProtocolMethod bool
}

// ExprEvent reports the inferred static type of an AST node.
type ExprEvent struct {
	Node ast.Node
	Type ast.TypeAsserter
}

// CallEvent reports a resolved call site for Signature Help.
type CallEvent struct {
	CallForm     *ast.List
	CalleeName   string
	FnType       *ast.FnType
	Doc          string
	Args         []ast.Node
	IsMethodCall bool // true when arg 0 is already bound to the dot-method receiver
}

// ScopeEvent captures a lexical scope snapshot covering a source block.
type ScopeEvent struct {
	StartToken *tokens.Token
	EndToken   *tokens.Token
	ScopeID    int
	Env        *TypeEnv
}

// CheckObserver receives static semantic events from Checker when non-nil
// (used by `sero lsp`; nil in CLI/REPL/tests for zero overhead).
type CheckObserver interface {
	OnDef(ev DefEvent)
	OnRef(ev RefEvent)
	OnExpr(ev ExprEvent)
	OnCall(ev CallEvent)
	OnScope(ev ScopeEvent)
}

// recordError appends err to c.Errors when CollectErrors is enabled.
func (c *Checker) recordError(err error) {
	if err == nil {
		return
	}
	if te, ok := err.(*TypeError); ok {
		c.Errors = append(c.Errors, te)
		return
	}
	c.Errors = append(c.Errors, &TypeError{ErrorMsg: err.Error()})
}

func (c *Checker) nextScopeID() int {
	c.nextScope++
	return c.nextScope
}

func (c *Checker) observeDef(ev DefEvent) {
	if c.Observer != nil {
		c.Observer.OnDef(ev)
	}
}

func (c *Checker) observeRef(ev RefEvent) {
	if c.Observer != nil {
		c.Observer.OnRef(ev)
	}
}

func (c *Checker) observeExpr(node ast.Node, typ ast.TypeAsserter) {
	if c.Observer != nil && node != nil && typ != nil && !ast.IsErrorType(typ) {
		c.Observer.OnExpr(ExprEvent{Node: node, Type: typ})
	}
}

func (c *Checker) observeCall(ev CallEvent) {
	if c.Observer != nil && ev.FnType != nil {
		c.Observer.OnCall(ev)
	}
}

func (c *Checker) observeScope(startTok, endTok *tokens.Token, scopeID int, env *TypeEnv) {
	if c.Observer != nil && env != nil {
		c.Observer.OnScope(ScopeEvent{
			StartToken: startTok,
			EndToken:   endTok,
			ScopeID:    scopeID,
			Env:        env,
		})
	}
}

// formLastToken finds the rightmost token with valid source coordinates in node.
func formLastToken(node ast.Node) *tokens.Token {
	if node == nil {
		return nil
	}
	switch n := node.(type) {
	case *ast.List:
		if n == nil {
			return nil
		}
		for i := len(n.Value) - 1; i >= 0; i-- {
			if tok := formLastToken(n.Value[i]); tok != nil {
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
			if tok := formLastToken(n.Value[i]); tok != nil {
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
			for _, candidate := range []*tokens.Token{f.Key.GetToken(), formLastToken(f.Value)} {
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

// isObviousLiteral reports whether expr is a simple self-evident literal whose
// type inlay hint would be visual noise (e.g. `42`, `3.14`, `"hi"`, `true`, `Nil`, `:k`).
func isObviousLiteral(node ast.Node) bool {
	if node == nil {
		return true
	}
	// Unwrap single-element indented list wrappers.
	if l, ok := node.(*ast.List); ok {
		if l == nil {
			return true
		}
		if l.Token.Type == tokens.INDENT && len(l.Value) == 1 {
			return isObviousLiteral(l.Value[0])
		}
	}
	switch node.(type) {
	case *ast.Number, *ast.Float, *ast.String, *ast.Boolean, *ast.Nil, *ast.Keyword:
		return true
	}
	return false
}

// targetMetadata extracts canonical definition token, module key, owner, doc, and builtin flag
// from a resolved Binding for CheckObserver RefEvents.
func targetMetadata(name string, b Binding) (defTok *tokens.Token, modKey, owner, doc string, isBuiltin bool) {
	defTok = b.DefTok
	modKey = b.ModKey
	doc = b.Doc
	if b.Def == nil {
		return defTok, modKey, owner, doc, false
	}
	switch d := b.Def.(type) {
	case *ast.Fn:
		if defTok == nil {
			if d.NameToken != nil {
				defTok = d.NameToken
			} else {
				defTok = d.Token
			}
		}
		if modKey == "" {
			modKey = d.ModuleKey
		}
		if doc == "" {
			doc = d.Doc
		}
	case *ast.StaticValue:
		if defTok == nil {
			defTok = d.Token
		}
		if doc == "" {
			doc = d.Doc
		}
	case *ast.NominalDef:
		if defTok == nil && d.Name != nil {
			defTok = d.Name.GetToken()
		}
		if modKey == "" {
			modKey = d.ModuleKey
		}
		if doc == "" {
			doc = d.Doc
		}
		if d.ModuleKey == "" && (defTok == nil || defTok.FilePath == "") {
			isBuiltin = true
		}
	case *ast.NominalType:
		if d.Def != nil {
			if defTok == nil && d.Def.Name != nil {
				defTok = d.Def.Name.GetToken()
			}
			if modKey == "" {
				modKey = d.Def.ModuleKey
			}
			if doc == "" {
				doc = d.Def.Doc
			}
			if d.Def.ModuleKey == "" && (defTok == nil || defTok.FilePath == "") {
				isBuiltin = true
			}
		}
	case *ast.EnumDef:
		if defTok == nil && d.Name != nil {
			defTok = d.Name.GetToken()
		}
		if modKey == "" {
			modKey = d.ModuleKey
		}
		if doc == "" {
			doc = d.Doc
		}
		if d.ModuleKey == "" && (defTok == nil || defTok.FilePath == "") {
			isBuiltin = true
		}
	case *ast.EnumType:
		if d.Def != nil {
			if defTok == nil && d.Def.Name != nil {
				defTok = d.Def.Name.GetToken()
			}
			if modKey == "" {
				modKey = d.Def.ModuleKey
			}
			if doc == "" {
				doc = d.Def.Doc
			}
			if d.Def.ModuleKey == "" && (defTok == nil || defTok.FilePath == "") {
				isBuiltin = true
			}
		}
	case *ast.EnumConstructor:
		if d.Variant != nil {
			if defTok == nil {
				defTok = d.Variant.Token
			}
			if doc == "" {
				doc = d.Variant.Doc
			}
		}
		if d.Def != nil {
			if modKey == "" {
				modKey = d.Def.ModuleKey
			}
			owner = d.Def.Name.Value
			if d.Def.ModuleKey == "" && (defTok == nil || defTok.FilePath == "") {
				isBuiltin = true
			}
		}
	case *ast.EnumValue:
		if d.Def != nil {
			if v := d.Def.Variant(d.Variant); v != nil {
				if defTok == nil {
					defTok = v.Token
				}
				if doc == "" {
					doc = v.Doc
				}
			}
			if modKey == "" {
				modKey = d.Def.ModuleKey
			}
			owner = d.Def.Name.Value
			if d.Def.ModuleKey == "" && (defTok == nil || defTok.FilePath == "") {
				isBuiltin = true
			}
		}
	case *ast.TypeAlias:
		if defTok == nil && d.Name != nil {
			defTok = d.Name.GetToken()
		}
		if modKey == "" {
			modKey = d.ModuleKey
		}
		if doc == "" {
			doc = d.Doc
		}
	case *ast.Protocol:
		if defTok == nil && d.Name != nil {
			defTok = d.Name.GetToken()
		}
		if modKey == "" {
			modKey = d.ModuleKey
		}
		if doc == "" {
			doc = d.Doc
		}
		if d.IsBuiltinEq || d.IsBuiltinOrd || d.IsBuiltinHash || d.IsBuiltinToStr || (d.ModuleKey == "" && (defTok == nil || defTok.FilePath == "")) {
			isBuiltin = true
		}
	case *ast.BuiltIn:
		isBuiltin = true
		if doc == "" {
			doc = d.Doc
		}
	case *ast.Module:
		modKey = d.ModuleKey
		if defTok == nil {
			defTok = d.Token
		}
	default:
		if _, isTA := b.Def.(ast.TypeAsserter); isTA && (defTok == nil || defTok.FilePath == "") {
			isBuiltin = true
		}
	}
	return defTok, modKey, owner, doc, isBuiltin
}

// ExportStaticModule copies Phase-2 static declarations, inferred `def` types,
// inherent methods, and protocols from typeEnv onto mod without executing Phase 3.
func ExportStaticModule(mod *ast.Module, typeEnv *TypeEnv) {
	if mod == nil || typeEnv == nil {
		return
	}
	// Commit inherent methods defined in this module onto their MethodHost definitions
	// so importing modules see them via env.GetNominalMethod.
	if st := typeEnv.rootState(); st != nil {
		for host, tbl := range st.nominalTables {
			if !st.localHosts[host] {
				continue
			}
			existing := host.GetMethods()
			for mName, tf := range tbl.methods {
				if existing == nil || existing[mName] == nil {
					host.RegisterMethod(tf)
				}
			}
		}
	}
	// Attach protocols registered in this frame to mod.Protocols.
	for _, p := range typeEnv.protocols {
		mod.RegisterProtocol(p)
	}
	// Populate mod.Exports for any top-level binding defined in this module that
	// is not already populated by EvalPureDeclarations (e.g. non-literal `def`s
	// or definitions after a macro-recovered form).
	for name, b := range typeEnv.bindings {
		if b.ModKey != "" && b.ModKey != mod.ModuleKey {
			continue
		}
		if b.ScopeID != 0 {
			continue
		}
		if b.Doc != "" {
			if _, has := mod.Docs[name]; !has {
				mod.SetDoc(name, b.Doc)
			}
		}
		if _, already := mod.Exports[name]; already {
			// Ensure StaticValue/Fn doc or token metadata stays fresh.
			continue
		}
		switch b.Kind {
		case BindValue:
			if b.Def != nil {
				switch d := b.Def.(type) {
				case *ast.Fn, *ast.EnumConstructor, *ast.EnumValue, *ast.BuiltIn, *ast.StaticValue:
					mod.Exports[name] = d
					continue
				}
			}
			if b.Type != nil && !ast.IsErrorType(b.Type) {
				mod.Exports[name] = &ast.StaticValue{
					Token: b.DefTok,
					Name:  name,
					Type:  b.Type,
					Doc:   b.Doc,
				}
			}
		case BindNominalDef:
			if b.Def != nil {
				mod.Exports[name] = b.Def
			}
		case BindEnumDef:
			if b.Def != nil {
				mod.Exports[name] = b.Def
			}
		case BindType:
			if nt, ok := b.Type.(*ast.NominalType); ok && nt.Def != nil && nt.Def.ModuleKey == mod.ModuleKey {
				mod.Exports[name] = nt.Def
			} else if et, ok := b.Type.(*ast.EnumType); ok && et.Def != nil && et.Def.ModuleKey == mod.ModuleKey {
				mod.Exports[name] = et.Def
			}
		case BindAlias:
			if b.Def != nil {
				mod.Exports[name] = b.Def
			}
		case BindProtocol:
			if b.Def != nil {
				mod.Exports[name] = b.Def
			}
		}
	}
}

// SnapshotBindings returns all bindings visible from e (innermost scopes override outer).
func (e *TypeEnv) SnapshotBindings() map[string]Binding {
	out := make(map[string]Binding)
	if e == nil {
		return out
	}
	var frames []*TypeEnv
	for cur := e; cur != nil; cur = cur.outer {
		frames = append(frames, cur)
	}
	for i := len(frames) - 1; i >= 0; i-- {
		for k, v := range frames[i].bindings {
			out[k] = v
		}
	}
	return out
}

// SnapshotProtocols returns all visible non-hidden protocols in e.
func (e *TypeEnv) SnapshotProtocols() []*ast.Protocol {
	if e == nil {
		return nil
	}
	hidden := make(map[*ast.Protocol]bool)
	seen := make(map[*ast.Protocol]bool)
	var out []*ast.Protocol
	for cur := e; cur != nil; cur = cur.outer {
		for p := range cur.hiddenProtos {
			hidden[p] = true
		}
		for _, p := range cur.protocols {
			if hidden[p] || seen[p] {
				continue
			}
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

// SnapshotBuiltinMethods returns all built-in type functions registered for typeTag.
func (e *TypeEnv) SnapshotBuiltinMethods(typeTag string) map[string]*ast.TypeFn {
	out := make(map[string]*ast.TypeFn)
	if e == nil || typeTag == "" {
		return out
	}
	var frames []*TypeEnv
	for cur := e; cur != nil; cur = cur.outer {
		frames = append(frames, cur)
	}
	for i := len(frames) - 1; i >= 0; i-- {
		for k, m := range frames[i].builtinMethods[typeTag] {
			out[k] = m
		}
	}
	return out
}

// SnapshotNominalMethods returns all inherent type functions (both pre-existing on host
// and locally added during Phase 2) for host.
func (e *TypeEnv) SnapshotNominalMethods(host ast.MethodHost) map[string]*ast.TypeFn {
	out := make(map[string]*ast.TypeFn)
	if host == nil {
		return out
	}
	for k, m := range host.GetMethods() {
		out[k] = m
	}
	if e != nil {
		if st := e.rootState(); st != nil {
			if tbl, ok := st.nominalTables[host]; ok {
				for k, m := range tbl.methods {
					out[k] = m
				}
			}
		}
	}
	return out
}

// BuiltinMethodTypeTag exposes the built-in method dispatch tag (e.g. "Vec", "Str", "Int", "Map")
// for a static TypeAsserter, used by LSP completion on `.`.
func BuiltinMethodTypeTag(t ast.TypeAsserter) (string, bool) {
	return builtinMethodTypeTag(t)
}

// ProtocolImplMatchesType reports whether proto has an impl (concrete or blanket)
// matching recvType in env, used by LSP completion on `.`.
func ProtocolImplMatchesType(proto *ast.Protocol, recvType ast.TypeAsserter, env *TypeEnv) bool {
	if proto == nil || recvType == nil || ast.IsErrorType(recvType) {
		return false
	}
	if len(proto.TypeParams) != 1 {
		return false
	}
	if proto.HasImplForType(recvType) {
		return true
	}
	if env != nil {
		return checkConcreteConstraint(proto, []ast.TypeAsserter{recvType}, env) == nil
	}
	return false
}

// observeSymbolRef emits a RefEvent for a resolved plain or module-qualified symbol.
func (c *Checker) observeSymbolRef(sym *ast.Symbol, b Binding, mod *ast.Module, memberName string, env *TypeEnv) {
	if c.Observer == nil || sym == nil {
		return
	}
	if mod != nil {
		// Emit module-member reference (and module alias prefix info via TargetModKey).
		defTok, modKey, owner, doc, isBuiltin := targetMetadata(memberName, b)
		if modKey == "" {
			modKey = mod.ModuleKey
		}
		if doc == "" {
			doc = mod.Docs[memberName]
		}
		c.observeRef(RefEvent{
			Kind:         RefModuleMember,
			Token:        sym.GetToken(),
			Name:         sym.Value,
			Type:         b.Type,
			TargetToken:  defTok,
			TargetModKey: modKey,
			TargetOwner:  owner,
			TargetName:   memberName,
			TargetScope:  0,
			TargetDoc:    doc,
			TargetNode:   b.Def,
			IsBuiltin:    isBuiltin,
		})
		return
	}
	defTok, modKey, owner, doc, isBuiltin := targetMetadata(sym.Value, b)
	kind := RefValue
	switch b.Kind {
	case BindType, BindNominalDef, BindEnumDef, BindAlias:
		if _, isTV := b.Type.(*ast.TypeVar); isTV {
			kind = RefTypeParam
		} else {
			kind = RefType
		}
	case BindProtocol:
		kind = RefProtocol
	case BindModule:
		kind = RefModule
	}
	if modKey == "" && b.ScopeID == 0 && !isBuiltin {
		modKey = c.CurrentModuleKey
	}
	c.observeRef(RefEvent{
		Kind:         kind,
		Token:        sym.GetToken(),
		Name:         sym.Value,
		Type:         b.Type,
		TargetToken:  defTok,
		TargetModKey: modKey,
		TargetOwner:  owner,
		TargetName:   sym.Value,
		TargetScope:  b.ScopeID,
		TargetDoc:    doc,
		TargetNode:   b.Def,
		IsBuiltin:    isBuiltin,
	})
}

// observeTypeExpr walks a raw type expression AST node and emits RefEvents for every
// type, protocol, module-qualified type, and type variable referenced inside it.
func (c *Checker) observeTypeExpr(node ast.Node, env *TypeEnv) {
	if c.Observer == nil || node == nil || env == nil {
		return
	}
	switch n := node.(type) {
	case *ast.Symbol:
		if n.Value == "_" || n.Value == ".." || n.Value == "Fn" || n.Value == "Union" || n.Value == "where" {
			return
		}
		if b, mod, memberName, _, isMod, err := resolveModuleMemberDetail(n, env); isMod {
			if err == nil {
				c.observeSymbolRef(n, b, mod, memberName, env)
			}
			return
		}
		if b, ok := env.Get(n.Value); ok {
			c.observeSymbolRef(n, b, nil, "", env)
		} else if ast.IsLowercaseIdent(n.Value) {
			c.observeRef(RefEvent{
				Kind:        RefTypeParam,
				Token:       n.GetToken(),
				Name:        n.Value,
				TargetName:  n.Value,
				TargetScope: env.ScopeID(),
			})
		}
	case *ast.Vector:
		for _, el := range n.Value {
			c.observeTypeExpr(el, env)
		}
	case *ast.Struct:
		for _, k := range sortedStructKeys(n) {
			c.observeTypeExpr(n.Entries[k].Value, env)
		}
	case *ast.List:
		if len(n.Value) == 0 {
			return
		}
		for _, el := range n.Value {
			c.observeTypeExpr(el, env)
		}
	}
}

// observeStructLiteralFields records RefStructField events for every `:keyword` key
// inside a struct value literal when its target struct type is known.
func (c *Checker) observeStructLiteralFields(s *ast.Struct, targetType ast.TypeAsserter) {
	if c.Observer == nil || s == nil || targetType == nil {
		return
	}
	var st *ast.StructType
	var ownerName, ownerModKey string
	switch t := targetType.(type) {
	case *ast.NominalType:
		if t.Def != nil && t.Def.IsStruct {
			st, _ = t.InstantiatedBody().(*ast.StructType)
			ownerName = t.Def.Name.Value
			ownerModKey = t.Def.ModuleKey
		}
	case *ast.StructType:
		if t.Entries != nil {
			st = t
		}
	}
	if st == nil {
		return
	}
	for _, k := range sortedStructKeys(s) {
		entry := s.Entries[k]
		ft, ok := st.Entries[k]
		if !ok || entry.Key == nil {
			continue
		}
		var targetTok *tokens.Token
		if ft.Field != nil {
			targetTok = ft.Field.GetToken()
		}
		c.observeRef(RefEvent{
			Kind:         RefStructField,
			Token:        entry.Key.GetToken(),
			Name:         k,
			Type:         ft.Type,
			TargetToken:  targetTok,
			TargetModKey: ownerModKey,
			TargetOwner:  ownerName,
			TargetName:   k,
			TargetDoc:    ft.Doc,
			IsWrite:      true,
		})
	}
}

// observePatternRefs records struct field and nominal/enum type references inside a pattern.
func (c *Checker) observePatternRefs(pattern ast.Node, valType ast.TypeAsserter, env *TypeEnv) {
	if c.Observer == nil || pattern == nil || valType == nil || ast.IsErrorType(valType) {
		return
	}
	switch p := pattern.(type) {
	case *ast.Struct:
		c.observeStructLiteralFields(p, valType)
		var st *ast.StructType
		switch vt := valType.(type) {
		case *ast.StructType:
			st = vt
		case *ast.NominalType:
			if vt.Def != nil && vt.Def.IsStruct {
				st, _ = vt.InstantiatedBody().(*ast.StructType)
			}
		}
		if st != nil {
			for _, k := range sortedStructKeys(p) {
				if ft, ok := st.Entries[k]; ok {
					c.observePatternRefs(p.Entries[k].Value, ft.Type, env)
				}
			}
		}
	case *ast.Vector:
		if vt, ok := valType.(*ast.VecLiteralType); ok {
			for i, el := range p.Value {
				if i < len(vt.ElementType) {
					c.observePatternRefs(el, vt.ElementType[i], env)
				}
			}
		}
	case *ast.List:
		if len(p.Value) == 2 {
			if sym, ok := p.Value[0].(*ast.Symbol); ok {
				if b, mod, mem, _, isMod, err := resolveModuleMemberDetail(sym, env); isMod && err == nil {
					c.observeSymbolRef(sym, b, mod, mem, env)
				} else if b, ok := env.Get(sym.Value); ok {
					c.observeSymbolRef(sym, b, nil, "", env)
				}
			}
			if nt, ok := valType.(*ast.NominalType); ok {
				inner := ast.TypeAsserter(nt)
				if !nt.Def.IsStruct {
					inner = nt.InstantiatedBody()
				}
				c.observePatternRefs(p.Value[1], inner, env)
			}
		}
	}
}

// observeNominalMethodRef records a RefMethod event for an inherent TypeFn call/selector.
func (c *Checker) observeNominalMethodRef(memberSym *ast.Symbol, host ast.MethodHost, m *ast.TypeFn, sig ast.TypeAsserter) {
	if c.Observer == nil || memberSym == nil || host == nil || m == nil {
		return
	}
	tok := m.NameToken
	if tok == nil {
		tok = m.Token
	}
	c.observeRef(RefEvent{
		Kind:         RefMethod,
		Token:        memberSym.GetToken(),
		Name:         memberSym.Value,
		Type:         sig,
		TargetToken:  tok,
		TargetModKey: host.DefModuleKey(),
		TargetOwner:  host.DefName().Value,
		TargetName:   m.Name,
		TargetDoc:    m.Doc,
		TargetNode:   m,
		IsAssociated: m.IsAssociated,
	})
}

// observeBuiltinMethodRef records a RefMethod event for a Go-backed built-in TypeFn.
func (c *Checker) observeBuiltinMethodRef(memberSym *ast.Symbol, typeTag string, m *ast.TypeFn, sig ast.TypeAsserter) {
	if c.Observer == nil || memberSym == nil || m == nil {
		return
	}
	doc := m.Doc
	if doc == "" && m.BuiltIn != nil {
		doc = m.BuiltIn.Doc
	}
	c.observeRef(RefEvent{
		Kind:         RefMethod,
		Token:        memberSym.GetToken(),
		Name:         memberSym.Value,
		Type:         sig,
		TargetOwner:  typeTag,
		TargetName:   m.Name,
		TargetDoc:    doc,
		TargetNode:   m,
		IsAssociated: m.IsAssociated,
		IsBuiltin:    true,
	})
}

// observeProtocolMethodRef records a RefMethod event for a protocol method call/selector.
func (c *Checker) observeProtocolMethodRef(memberSym *ast.Symbol, proto *ast.Protocol, methodName string, sig ast.TypeAsserter) {
	if c.Observer == nil || memberSym == nil || proto == nil {
		return
	}
	var targetTok *tokens.Token
	var doc string
	var isAssoc bool
	if spec, ok := proto.Methods[methodName]; ok && spec != nil {
		targetTok = spec.NameToken
		doc = spec.Doc
		isAssoc = spec.IsAssociated()
	}
	isBuiltin := proto.IsBuiltinEq || proto.IsBuiltinOrd || proto.IsBuiltinHash || proto.IsBuiltinToStr ||
		(proto.ModuleKey == "" && (targetTok == nil || targetTok.FilePath == ""))
	c.observeRef(RefEvent{
		Kind:             RefMethod,
		Token:            memberSym.GetToken(),
		Name:             memberSym.Value,
		Type:             sig,
		TargetToken:      targetTok,
		TargetModKey:     proto.ModuleKey,
		TargetOwner:      proto.Name.Value,
		TargetName:       methodName,
		TargetDoc:        doc,
		TargetNode:       proto,
		IsAssociated:     isAssoc,
		IsBuiltin:        isBuiltin,
		IsProtocolMethod: true,
	})
}

// observeMatchPattern walks a match clause pattern, capturing exact binding symbol
// tokens in outSyms and emitting RefEvents for enum variants, types, and struct fields.
func (c *Checker) observeMatchPattern(pattern ast.Node, targetType ast.TypeAsserter, bindings map[string]ast.TypeAsserter, outSyms map[string]*tokens.Token, env *TypeEnv) {
	if pattern == nil {
		return
	}
	switch p := pattern.(type) {
	case *ast.Symbol:
		if p.Value == "_" || p.Value == ".." {
			return
		}
		if _, isBound := bindings[p.Value]; isBound {
			if _, already := outSyms[p.Value]; !already {
				outSyms[p.Value] = p.GetToken()
			}
			return
		}
		if b, mod, mem, _, isMod, err := resolveModuleMemberDetail(p, env); isMod && err == nil {
			c.observeSymbolRef(p, b, mod, mem, env)
		} else if b, ok := env.Get(p.Value); ok {
			c.observeSymbolRef(p, b, nil, "", env)
		}
	case *ast.Vector:
		for _, el := range p.Value {
			c.observeMatchPattern(el, nil, bindings, outSyms, env)
		}
	case *ast.Struct:
		if targetType != nil {
			c.observeStructLiteralFields(p, targetType)
		}
		for _, k := range sortedStructKeys(p) {
			c.observeMatchPattern(p.Entries[k].Value, nil, bindings, outSyms, env)
		}
	case *ast.List:
		if len(p.Value) == 0 {
			return
		}
		if _, isQuote := p.Value[0].(*ast.Quote); isQuote {
			return
		}
		if headSym, ok := p.Value[0].(*ast.Symbol); ok {
			if headSym.Value == "quote" {
				return
			}
			if headSym.Value == "list" {
				for _, el := range p.Value[1:] {
					c.observeMatchPattern(el, nil, bindings, outSyms, env)
				}
				return
			}
			if b, mod, mem, _, isMod, err := resolveModuleMemberDetail(headSym, env); isMod && err == nil {
				c.observeSymbolRef(headSym, b, mod, mem, env)
			} else if b, ok := env.Get(headSym.Value); ok {
				c.observeSymbolRef(headSym, b, nil, "", env)
			}
		} else {
			c.observeTypeExpr(p.Value[0], env)
		}
		for _, el := range p.Value[1:] {
			c.observeMatchPattern(el, nil, bindings, outSyms, env)
		}
	}
}
