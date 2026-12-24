package features

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/lsp/protocol"
	"github.com/sero-lang/sero/lsp/workspace"
	"github.com/sero-lang/sero/typechecker"
)

// Hover renders Markdown hover documentation (static signature, struct/enum preview,
// `where` constraints, and `;;` / built-in docs) for the symbol or expression at pos.
func Hover(fi *workspace.FileIndex, pos protocol.Position) *protocol.Hover {
	if fi == nil || fi.LineIndex == nil || fi.IsXDN {
		return nil
	}

	// 1. Macro call site.
	if m := fi.MacroRefAt(pos); m != nil {
		var sig string
		if m.Macro != nil && m.Macro.Args != nil {
			sig = fmt.Sprintf("defmacro %s %s", m.Name, m.Macro.Args.String())
		} else {
			sig = fmt.Sprintf("defmacro %s", m.Name)
		}
		rng := fi.LineIndex.TokenToRange(m.Token)
		return makeHover(sig, m.Doc, &rng)
	}

	// 2. Definition site.
	if d := fi.DefAt(pos); d != nil {
		sig := formatDefHoverSig(d)
		doc := d.Doc
		if doc == "" && d.Kind == typechecker.DefAnno {
			if target := fi.DefByID(d.ID); target != nil && target.Doc != "" {
				doc = target.Doc
			}
		}
		rng := fi.LineIndex.TokenToRange(d.Token)
		return makeHover(sig, doc, &rng)
	}

	// 3. Reference site.
	if r := fi.RefAt(pos); r != nil {
		sig, doc := formatRefHover(r)
		if sig != "" {
			rng := fi.LineIndex.TokenToRange(r.Token)
			return makeHover(sig, doc, &rng)
		}
	}

	// 4. Fallback to tightest enclosing expression type.
	if ex := fi.ExprAt(pos); ex != nil && ex.Type != nil && !ast.IsErrorType(ex.Type) {
		rng := fi.LineIndex.TokenToRange(ex.StartTok)
		return makeHover(ast.TypeName(ex.Type), "", &rng)
	}

	return nil
}

func makeHover(codeSig, doc string, rng *protocol.Range) *protocol.Hover {
	if codeSig == "" && doc == "" {
		return nil
	}
	var b strings.Builder
	if codeSig != "" {
		b.WriteString("```sero\n")
		b.WriteString(strings.TrimSpace(codeSig))
		b.WriteString("\n```")
	}
	if strings.TrimSpace(doc) != "" {
		if b.Len() > 0 {
			b.WriteString("\n\n---\n\n")
		}
		b.WriteString(strings.TrimSpace(doc))
	}
	return &protocol.Hover{
		Contents: protocol.MarkupContent{
			Kind:  protocol.MarkupMarkdown,
			Value: b.String(),
		},
		Range: rng,
	}
}

func formatDefHoverSig(d *workspace.IndexedDef) string {
	switch d.Kind {
	case typechecker.DefStruct:
		if nd, ok := d.DefNode.(*ast.NominalDef); ok {
			return formatNominalDefPreview(nd)
		}
	case typechecker.DefType:
		if nd, ok := d.DefNode.(*ast.NominalDef); ok {
			return formatNominalDefPreview(nd)
		}
	case typechecker.DefEnum:
		if ed, ok := d.DefNode.(*ast.EnumDef); ok {
			return formatEnumDefPreview(ed)
		}
	case typechecker.DefAlias:
		if al, ok := d.DefNode.(*ast.TypeAlias); ok {
			return al.String()
		}
	case typechecker.DefProtocol:
		if p, ok := d.DefNode.(*ast.Protocol); ok {
			return formatProtocolPreview(p)
		}
	case typechecker.DefProtocolMethod, typechecker.DefImplMethod, typechecker.DefInherentMethod:
		if ft, ok := d.Type.(*ast.FnType); ok {
			return formatAnnoSig(d.OwnerName+"."+d.Name, ft)
		}
	case typechecker.DefFunc, typechecker.DefAnno:
		if ft, ok := d.Type.(*ast.FnType); ok {
			name := d.Name
			if d.OwnerName != "" {
				name = d.OwnerName + "." + d.Name
			}
			return formatAnnoSig(name, ft)
		}
	case typechecker.DefMacro:
		return fmt.Sprintf("defmacro %s", d.Name)
	case typechecker.DefStructField:
		if d.Type != nil {
			if d.OwnerName != "" {
				return fmt.Sprintf("%s.%s %s", d.OwnerName, d.Name, ast.TypeName(d.Type))
			}
			return fmt.Sprintf("%s %s", d.Name, ast.TypeName(d.Type))
		}
	case typechecker.DefEnumVariant:
		if d.Type != nil {
			return fmt.Sprintf("%s : %s", d.Name, ast.TypeName(d.Type))
		}
	case typechecker.DefImportAlias:
		if mod, ok := d.DefNode.(*ast.Module); ok {
			return fmt.Sprintf("module %s", mod.String())
		}
		return fmt.Sprintf("module %s", d.Name)
	case typechecker.DefTypeParam:
		return fmt.Sprintf("type parameter %s", d.Name)
	}
	if d.Type != nil && !ast.IsErrorType(d.Type) {
		return fmt.Sprintf("%s : %s", d.Name, ast.TypeName(d.Type))
	}
	return d.Name
}

func formatRefHover(r *workspace.IndexedRef) (string, string) {
	doc := r.TargetDoc
	if doc == "" && r.IsBuiltin {
		if r.TargetOwner != "" {
			if d, ok := ast.BuiltinMethodDocs[r.TargetOwner+"."+r.TargetName]; ok {
				doc = d
			} else if d, ok := ast.BuiltinProtocolDocs[r.TargetOwner+"."+r.TargetName]; ok {
				doc = d
			}
		}
		if doc == "" {
			doc = ast.BuiltinTypeDoc(r.TargetName)
		}
	}

	switch r.Kind {
	case typechecker.RefImportPath, typechecker.RefModule:
		if mod, ok := r.TargetNode.(*ast.Module); ok {
			return fmt.Sprintf("module %s", mod.String()), doc
		}
		return fmt.Sprintf("module %s", r.Name), doc

	case typechecker.RefStructField:
		if r.Type != nil && !ast.IsErrorType(r.Type) {
			if r.TargetOwner != "" {
				return fmt.Sprintf("%s %s ; field of %s", r.Name, ast.TypeName(r.Type), r.TargetOwner), doc
			}
			return fmt.Sprintf("%s %s", r.Name, ast.TypeName(r.Type)), doc
		}
		return r.Name, doc

	case typechecker.RefMethod:
		label := r.TargetName
		if r.TargetOwner != "" {
			label = r.TargetOwner + "." + r.TargetName
		}
		if ft, ok := r.Type.(*ast.FnType); ok {
			return formatAnnoSig(label, ft), doc
		}
		if r.Type != nil && !ast.IsErrorType(r.Type) {
			return fmt.Sprintf("%s : %s", label, ast.TypeName(r.Type)), doc
		}
		return label, doc

	case typechecker.RefProtocol:
		if p, ok := r.TargetNode.(*ast.Protocol); ok {
			if doc == "" {
				doc = p.Doc
			}
			return formatProtocolPreview(p), doc
		}

	case typechecker.RefType:
		switch tn := r.TargetNode.(type) {
		case *ast.NominalDef:
			if doc == "" {
				doc = tn.Doc
			}
			return formatNominalDefPreview(tn), doc
		case *ast.NominalType:
			if tn.Def != nil {
				if doc == "" {
					doc = tn.Def.Doc
				}
				return formatNominalDefPreview(tn.Def), doc
			}
		case *ast.EnumDef:
			if doc == "" {
				doc = tn.Doc
			}
			return formatEnumDefPreview(tn), doc
		case *ast.EnumType:
			if tn.Def != nil {
				if doc == "" {
					doc = tn.Def.Doc
				}
				return formatEnumDefPreview(tn.Def), doc
			}
		case *ast.TypeAlias:
			if doc == "" {
				doc = tn.Doc
			}
			return tn.String(), doc
		}
		if r.Type != nil && !ast.IsErrorType(r.Type) {
			return ast.TypeName(r.Type), doc
		}
		return r.TargetName, doc

	case typechecker.RefTypeParam:
		return fmt.Sprintf("type parameter %s", r.Name), ""
	}

	// General value / function / module-member / selective import reference.
	switch tn := r.TargetNode.(type) {
	case *ast.NominalDef:
		if doc == "" {
			doc = tn.Doc
		}
		return formatNominalDefPreview(tn), doc
	case *ast.NominalType:
		if tn.Def != nil {
			if doc == "" {
				doc = tn.Def.Doc
			}
			return formatNominalDefPreview(tn.Def), doc
		}
	case *ast.EnumDef:
		if doc == "" {
			doc = tn.Doc
		}
		return formatEnumDefPreview(tn), doc
	case *ast.EnumType:
		if tn.Def != nil {
			if doc == "" {
				doc = tn.Def.Doc
			}
			return formatEnumDefPreview(tn.Def), doc
		}
	case *ast.Protocol:
		if doc == "" {
			doc = tn.Doc
		}
		return formatProtocolPreview(tn), doc
	case *ast.TypeAlias:
		if doc == "" {
			doc = tn.Doc
		}
		return tn.String(), doc
	case *ast.Macro:
		if doc == "" {
			doc = tn.Doc
		}
		if tn.Args != nil {
			return fmt.Sprintf("defmacro %s %s", r.TargetName, tn.Args.String()), doc
		}
		return fmt.Sprintf("defmacro %s", r.TargetName), doc
	}

	if ft, ok := r.Type.(*ast.FnType); ok {
		return formatAnnoSig(r.TargetName, ft), doc
	}
	if r.Type != nil && !ast.IsErrorType(r.Type) {
		return fmt.Sprintf("%s : %s", r.TargetName, ast.TypeName(r.Type)), doc
	}
	return r.TargetName, doc
}

// formatAnnoSig renders an *ast.FnType in idiomatic Sero `anno` syntax (including `where`).
func formatAnnoSig(name string, ft *ast.FnType) string {
	if ft == nil {
		return name
	}
	args := make([]string, len(ft.Args))
	for i, a := range ft.Args {
		if vt, isVar := a.(*ast.VariadicType); isVar {
			args[i] = ".." + ast.TypeName(vt.ElementType)
		} else {
			args[i] = ast.TypeName(a)
		}
	}
	sig := fmt.Sprintf("anno %s [%s] %s", name, strings.Join(args, " "), ast.TypeName(ft.ReturnType))
	if len(ft.Constraints) > 0 {
		cs := make([]string, len(ft.Constraints))
		for i, c := range ft.Constraints {
			cs[i] = c.String()
		}
		sig += "\n    where " + strings.Join(cs, " ")
	}
	return sig
}

func formatNominalDefPreview(nd *ast.NominalDef) string {
	if nd == nil {
		return ""
	}
	kind := "type"
	if nd.IsStruct {
		kind = "struct"
	}
	header := fmt.Sprintf("%s %s", kind, nd.Name.Value)
	if len(nd.TypeParams) > 0 {
		header += fmt.Sprintf(" [%s]", strings.Join(nd.TypeParams, " "))
	}
	if nd.IsStruct {
		if st, ok := nd.Body.(*ast.StructType); ok && st.Entries != nil {
			keys := make([]string, 0, len(st.Entries))
			for k := range st.Entries {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			if len(keys) == 0 {
				return header + " {}"
			}
			var b strings.Builder
			b.WriteString(header)
			b.WriteString(" {\n")
			for _, k := range keys {
				b.WriteString(fmt.Sprintf("    %s %s\n", k, ast.TypeName(st.Entries[k].Type)))
			}
			b.WriteString("}")
			return b.String()
		}
	}
	if nd.Body != nil {
		return fmt.Sprintf("%s %s", header, ast.TypeName(nd.Body))
	}
	return header
}

func formatEnumDefPreview(ed *ast.EnumDef) string {
	if ed == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("enum ")
	b.WriteString(ed.Name.Value)
	if len(ed.TypeParams) > 0 {
		b.WriteString(" [")
		b.WriteString(strings.Join(ed.TypeParams, " "))
		b.WriteString("]")
	}
	for _, v := range ed.Variants {
		b.WriteString("\n    ")
		b.WriteString(v.Name)
		for _, p := range v.Payloads {
			b.WriteString(" ")
			b.WriteString(ast.TypeName(p))
		}
	}
	return b.String()
}

func formatProtocolPreview(p *ast.Protocol) string {
	if p == nil {
		return ""
	}
	var b strings.Builder
	params := make([]string, len(p.TypeParams))
	for i, tp := range p.TypeParams {
		params[i] = tp.Value
	}
	b.WriteString(fmt.Sprintf("protocol %s [%s]", p.Name.Value, strings.Join(params, " ")))
	if len(p.SuperConstraints) > 0 {
		cs := make([]string, len(p.SuperConstraints))
		for i, c := range p.SuperConstraints {
			cs[i] = c.String()
		}
		b.WriteString("\n    where " + strings.Join(cs, " "))
	}
	for _, spec := range p.MethodList {
		if spec.TemplateSig != nil {
			b.WriteString("\n    ")
			b.WriteString(strings.ReplaceAll(formatAnnoSig(spec.Name, spec.TemplateSig), "\n    ", "\n        "))
		} else {
			b.WriteString("\n    anno " + spec.Name)
		}
	}
	return b.String()
}
