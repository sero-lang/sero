package typechecker

import (
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

// rebuildList returns orig when every element pointer in elems matches orig.Value,
// otherwise allocates a new *ast.List preserving orig's token and type.
func rebuildList(orig *ast.List, elems []ast.Node) *ast.List {
	if orig != nil && len(orig.Value) == len(elems) {
		same := true
		for i := range elems {
			if orig.Value[i] != elems[i] {
				same = false
				break
			}
		}
		if same {
			return orig
		}
	}
	var tok tokens.Token
	var typ ast.TypeAsserter = ast.AListType
	if orig != nil {
		tok = orig.Token
		if orig.Type != nil {
			typ = orig.Type
		}
	}
	return &ast.List{
		Token: tok,
		Value: elems,
		Type:  typ,
	}
}

// rebuildListWithHead returns orig when head and tail pointers match orig.Value,
// otherwise allocates a new *ast.List preserving orig's token and type.
func rebuildListWithHead(orig *ast.List, head ast.Node, tail []ast.Node) *ast.List {
	if orig != nil && len(orig.Value) == 1+len(tail) && orig.Value[0] == head {
		same := true
		for i := range tail {
			if orig.Value[i+1] != tail[i] {
				same = false
				break
			}
		}
		if same {
			return orig
		}
	}
	elems := make([]ast.Node, 1+len(tail))
	elems[0] = head
	copy(elems[1:], tail)
	return rebuildList(orig, elems)
}

// makeCallList constructs a lowered call list `(callee args...)` preserving tok's source location.
func makeCallList(tok tokens.Token, callee ast.Node, args []ast.Node) *ast.List {
	elems := make([]ast.Node, 1+len(args))
	elems[0] = callee
	copy(elems[1:], args)
	return &ast.List{
		Token: tok,
		Value: elems,
		Type:  ast.AListType,
	}
}

// makeExplicitCallToken returns a non-INDENT call token carrying src's source location,
// used when Phase 2 lowers a 0-arg bare-indented call into an explicit `(callee)` call.
func makeExplicitCallToken(src tokens.Token) tokens.Token {
	return tokens.Token{
		Type:     tokens.LPAREN,
		Line:     src.Line,
		Col:      src.Col,
		Literal:  tokens.LPAREN,
		FilePath: src.FilePath,
	}
}

// unwrapDoBody extracts the lowered expression slice from a `(do ...)` wrapper returned by Check.
func unwrapDoBody(lowered ast.Node, origExprs *ast.List) []ast.Node {
	if l, ok := lowered.(*ast.List); ok && len(l.Value) >= 1 {
		if sym, isSym := l.Value[0].(*ast.Symbol); isSym && sym.Value == "do" {
			return l.Value[1:]
		}
	}
	if origExprs != nil {
		return origExprs.Value
	}
	return nil
}

// shortModuleName extracts a concise human-readable module name from a canonical ModuleKey
// (e.g. "core/io" -> "io", "pkg:github.com/org/app@local::users" -> "users", "" -> "").
func shortModuleName(moduleKey string) string {
	if moduleKey == "" {
		return ""
	}
	s := moduleKey
	if idx := strings.LastIndex(s, "::"); idx >= 0 && idx+2 < len(s) {
		s = s[idx+2:]
	} else if strings.HasPrefix(s, "pkg:") {
		s = strings.TrimPrefix(s, "pkg:")
		if at := strings.IndexByte(s, '@'); at >= 0 {
			s = s[:at]
		}
	}
	s = strings.TrimRight(s, "/")
	if slash := strings.LastIndexByte(s, '/'); slash >= 0 && slash+1 < len(s) {
		s = s[slash+1:]
	}
	return s
}

// buildNominalResolvedRef builds a *ast.ResolvedRef for a nominal or enum type function.
func buildNominalResolvedRef(tok *tokens.Token, host ast.MethodHost, memberName string, isAssociated bool, sig ast.TypeAsserter, env *TypeEnv) *ast.ResolvedRef {
	modKey := host.DefModuleKey()
	return &ast.ResolvedRef{
		Token:        tok,
		Kind:         ast.ResolvedNominalFn,
		Type:         sig,
		ModuleName:   shortModuleName(modKey),
		ModuleKey:    modKey,
		OwnerName:    host.DefName().Value,
		Name:         memberName,
		Host:         env.LiveMethodHost(host),
		IsAssociated: isAssociated,
	}
}

// buildBuiltinResolvedRef builds a *ast.ResolvedRef for a built-in type function.
func buildBuiltinResolvedRef(tok *tokens.Token, tag, memberName string, isAssociated bool, sig ast.TypeAsserter) *ast.ResolvedRef {
	return &ast.ResolvedRef{
		Token:        tok,
		Kind:         ast.ResolvedBuiltinFn,
		Type:         sig,
		OwnerName:    tag,
		Name:         memberName,
		IsAssociated: isAssociated,
		BuiltinTag:   tag,
	}
}

// buildProtocolResolvedRef builds a *ast.ResolvedRef for a protocol function.
func buildProtocolResolvedRef(tok *tokens.Token, pf *ast.ProtocolFn, sig ast.TypeAsserter, impl *ast.ProtocolImpl, concrete bool, env *TypeEnv) *ast.ResolvedRef {
	modKey := pf.Protocol.ModuleKey
	ref := &ast.ResolvedRef{
		Token:        tok,
		Kind:         ast.ResolvedProtocolFn,
		Type:         sig,
		ModuleName:   shortModuleName(modKey),
		ModuleKey:    modKey,
		OwnerName:    pf.Protocol.Name.Value,
		Name:         pf.Name,
		LiveProto:    env.LiveProtocol(pf.Protocol),
		BuiltinProto: pf.Protocol.BuiltinKind(),
	}
	if impl != nil && concrete {
		ref.ExactKey = impl.ExactKey
		ref.DispatchKey = impl.DispatchKey
	}
	return ref
}

// buildModuleMemberResolvedRef builds a *ast.ResolvedRef for an immutable module export (`mod/fn`).
func buildModuleMemberResolvedRef(tok *tokens.Token, mod *ast.Module, memberName string, exported ast.Node, typ ast.TypeAsserter) *ast.ResolvedRef {
	return &ast.ResolvedRef{
		Token:       tok,
		Kind:        ast.ResolvedModuleMember,
		Type:        typ,
		ModuleName:  mod.String(),
		ModuleKey:   mod.ModuleKey,
		Name:        memberName,
		ModuleValue: exported,
	}
}
