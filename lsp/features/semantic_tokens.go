package features

import (
	"sort"
	"strings"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/lsp/protocol"
	"github.com/sero-lang/sero/lsp/workspace"
	"github.com/sero-lang/sero/tokens"
	"github.com/sero-lang/sero/typechecker"
)

// SemanticTokenTypes defines the canonical LSP 3.17 semantic token type legend.
// Indices MUST match the tokType* constants below.
var SemanticTokenTypes = []string{
	"namespace",     // 0
	"type",          // 1
	"struct",        // 2
	"enum",          // 3
	"enumMember",    // 4
	"interface",     // 5 (protocol)
	"typeParameter", // 6
	"function",      // 7
	"method",        // 8
	"macro",         // 9
	"parameter",     // 10
	"variable",      // 11
	"property",      // 12 (:keyword fields)
	"keyword",       // 13
	"comment",       // 14
	"string",        // 15
	"number",        // 16
	"operator",      // 17
}

// SemanticTokenModifiers defines the canonical LSP 3.17 semantic token modifier legend.
// Bit indices MUST match the tokMod* bitmasks below.
var SemanticTokenModifiers = []string{
	"declaration",    // bit 0
	"readonly",       // bit 1
	"static",         // bit 2
	"defaultLibrary", // bit 3
	"documentation",  // bit 4
}

const (
	tokTypeNamespace     = 0
	tokTypeType          = 1
	tokTypeStruct        = 2
	tokTypeEnum          = 3
	tokTypeEnumMember    = 4
	tokTypeInterface     = 5
	tokTypeTypeParameter = 6
	tokTypeFunction      = 7
	tokTypeMethod        = 8
	tokTypeMacro         = 9
	tokTypeParameter     = 10
	tokTypeVariable      = 11
	tokTypeProperty      = 12
	tokTypeKeyword       = 13
	tokTypeComment       = 14
	tokTypeString        = 15
	tokTypeNumber        = 16
	tokTypeOperator      = 17

	tokModDeclaration    = 1 << 0
	tokModReadonly       = 1 << 1
	tokModStatic         = 1 << 2
	tokModDefaultLibrary = 1 << 3
	tokModDocumentation  = 1 << 4
)

var xdnSectionKeywords = map[string]bool{
	"name":         true,
	"uri":          true,
	"main":         true,
	"deps":         true,
	"dev_deps":     true,
	"replace":      true,
	"lock_version": true,
	"packages":     true,
	"pkg":          true,
	"app_version":  true,
	"source":       true,
}

type semTokenSpan struct {
	line      int
	startChar int
	length    int
	tokType   uint32
	mods      uint32
}

type tokKey struct {
	line int
	col  int
}

// SemanticTokens computes LSP 3.17 delta-encoded semantic tokens for `.sr` and `.xdn` files.
func SemanticTokens(fi *workspace.FileIndex) protocol.SemanticTokens {
	if fi == nil || fi.LineIndex == nil || len(fi.Tokens) == 0 {
		return protocol.SemanticTokens{Data: []uint32{}}
	}

	// Index semantic metadata by (Line, Col) for O(1) lookup per lexer token.
	defByPos := make(map[tokKey]workspace.IndexedDef, len(fi.Defs))
	for _, d := range fi.Defs {
		if d.Token != nil && d.Token.Line > 0 {
			k := tokKey{d.Token.Line, d.Token.Col}
			// Prefer concrete definitions over anno if overlapping (never overlaps normally).
			if _, exists := defByPos[k]; !exists || d.Kind != typechecker.DefAnno {
				defByPos[k] = d
			}
		}
	}
	refByPos := make(map[tokKey]workspace.IndexedRef, len(fi.Refs))
	for _, r := range fi.Refs {
		if r.Token != nil && r.Token.Line > 0 {
			k := tokKey{r.Token.Line, r.Token.Col}
			if _, exists := refByPos[k]; !exists {
				refByPos[k] = r
			}
		}
	}
	macroByPos := make(map[tokKey]workspace.IndexedMacroRef, len(fi.MacroRefs))
	for _, m := range fi.MacroRefs {
		if m.Token != nil && m.Token.Line > 0 {
			macroByPos[tokKey{m.Token.Line, m.Token.Col}] = m
		}
	}

	var spans []semTokenSpan
	emitRange := func(rng protocol.Range, tokType, mods uint32) {
		if rng.Start.Line == rng.End.Line {
			length := rng.End.Character - rng.Start.Character
			if length > 0 {
				spans = append(spans, semTokenSpan{
					line:      rng.Start.Line,
					startChar: rng.Start.Character,
					length:    length,
					tokType:   tokType,
					mods:      mods,
				})
			}
			return
		}
		// LSP 3.17 forbids multi-line semantic tokens unless client advertises multilineTokenSupport:
		// split cleanly per line so every editor renders multi-line strings and doc comments accurately!
		for ln := rng.Start.Line; ln <= rng.End.Line; ln++ {
			lineStr := fi.LineIndex.LineText(ln)
			lineUTF16Len := protocol.ByteOffsetToUTF16(lineStr, len(lineStr))
			startChar := 0
			if ln == rng.Start.Line {
				startChar = rng.Start.Character
			}
			endChar := lineUTF16Len
			if ln == rng.End.Line {
				endChar = rng.End.Character
			}
			if endChar > startChar {
				spans = append(spans, semTokenSpan{
					line:      ln,
					startChar: startChar,
					length:    endChar - startChar,
					tokType:   tokType,
					mods:      mods,
				})
			}
		}
	}

	for _, tok := range fi.Tokens {
		if tok == nil || tok.Line <= 0 {
			continue
		}
		switch tok.Type {
		case tokens.INDENT, tokens.NEW_LINE, tokens.SPACE, tokens.EOF,
			tokens.LPAREN, tokens.RPAREN, tokens.LBRACKET, tokens.RBRACKET,
			tokens.LBRACE, tokens.RBRACE:
			continue

		case tokens.SHEBANG, tokens.COMMENT:
			emitRange(fi.LineIndex.TokenToRange(tok), tokTypeComment, 0)

		case tokens.DOC_COMMENT:
			emitRange(fi.LineIndex.TokenToRange(tok), tokTypeComment, tokModDocumentation)

		case tokens.STRING:
			emitRange(fi.LineIndex.TokenToRange(tok), tokTypeString, 0)

		case tokens.INT, tokens.FLOAT:
			emitRange(fi.LineIndex.TokenToRange(tok), tokTypeNumber, 0)

		case tokens.TRUE, tokens.FALSE, tokens.NIL:
			emitRange(fi.LineIndex.TokenToRange(tok), tokTypeKeyword, tokModReadonly)

		case tokens.QUOTE, tokens.BACKQUOTE, tokens.TILD, tokens.SPREAD, tokens.DOT, tokens.PREFIX_DOT:
			emitRange(fi.LineIndex.TokenToRange(tok), tokTypeOperator, 0)

		case tokens.KEYWORD:
			var mods uint32
			if d, ok := defByPos[tokKey{tok.Line, tok.Col}]; ok && d.Kind == typechecker.DefStructField {
				mods |= tokModDeclaration
			}
			emitRange(fi.LineIndex.TokenToRange(tok), tokTypeProperty, mods)

		case tokens.SYMBOL:
			rng := fi.LineIndex.TokenToRange(tok)
			if fi.IsXDN {
				if xdnSectionKeywords[tok.Literal] {
					emitRange(rng, tokTypeKeyword, 0)
				} else {
					emitRange(rng, tokTypeVariable, 0)
				}
				continue
			}

			k := tokKey{tok.Line, tok.Col}

			// 1. Macro call site (`cond`, `->`, `derive`, user macros, `mod/macro`).
			if m, ok := macroByPos[k]; ok {
				mods := uint32(0)
				if m.IsDefault {
					mods |= tokModDefaultLibrary
				}
				emitModuleOrSimpleToken(fi.LineIndex, tok, tokTypeMacro, mods, emitRange)
				continue
			}

			// 2. Definition site.
			if d, ok := defByPos[k]; ok {
				tt, mods := classifyDefToken(d)
				emitRange(rng, tt, mods)
				continue
			}

			// 3. Resolved reference site.
			if r, ok := refByPos[k]; ok {
				tt, mods := classifyRefToken(r)
				if r.Kind == typechecker.RefModuleMember {
					emitModuleOrSimpleToken(fi.LineIndex, tok, tt, mods, emitRange)
				} else {
					emitRange(rng, tt, mods)
				}
				continue
			}

			// 4. Special forms & contextual `where`.
			if ast.IsSpecialForm(tok.Literal) || tok.Literal == "where" {
				emitRange(rng, tokTypeKeyword, 0)
				continue
			}

			// 5. Fallback lexical heuristics (e.g. inside quoted forms or recovered blocks).
			if strings.Contains(tok.Literal, "/") {
				emitModuleOrSimpleToken(fi.LineIndex, tok, tokTypeVariable, 0, emitRange)
			} else if ast.IsUppercaseIdent(tok.Literal) {
				emitRange(rng, tokTypeType, 0)
			}
		}
	}

	sort.Slice(spans, func(i, j int) bool {
		if spans[i].line != spans[j].line {
			return spans[i].line < spans[j].line
		}
		return spans[i].startChar < spans[j].startChar
	})

	data := make([]uint32, 0, len(spans)*5)
	prevLine := 0
	prevChar := 0
	for _, s := range spans {
		if s.line == prevLine && s.startChar < prevChar {
			// Skip overlapping duplicate spans.
			continue
		}
		deltaLine := s.line - prevLine
		deltaStart := s.startChar
		if deltaLine == 0 {
			deltaStart = s.startChar - prevChar
		}
		data = append(data,
			uint32(deltaLine),
			uint32(deltaStart),
			uint32(s.length),
			s.tokType,
			s.mods,
		)
		prevLine = s.line
		prevChar = s.startChar
	}

	return protocol.SemanticTokens{Data: data}
}

func emitModuleOrSimpleToken(
	li *protocol.LineIndex,
	tok *tokens.Token,
	memberType, memberMods uint32,
	emit func(protocol.Range, uint32, uint32),
) {
	slashIdx := strings.LastIndexByte(tok.Literal, '/')
	if slashIdx <= 0 || slashIdx >= len(tok.Literal)-1 {
		emit(li.TokenToRange(tok), memberType, memberMods)
		return
	}
	// Highlight `mod` as namespace, `/` as operator, and `member` with its resolved semantic type.
	modStart := li.BytePosToLSP(tok.Line, tok.Col)
	slashPos := li.BytePosToLSP(tok.Line, tok.Col+slashIdx)
	memStart := li.BytePosToLSP(tok.Line, tok.Col+slashIdx+1)
	memEnd := li.TokenToRange(tok).End

	emit(protocol.Range{Start: modStart, End: slashPos}, tokTypeNamespace, 0)
	emit(protocol.Range{Start: slashPos, End: memStart}, tokTypeOperator, 0)
	emit(protocol.Range{Start: memStart, End: memEnd}, memberType, memberMods)
}

func classifyDefToken(d workspace.IndexedDef) (uint32, uint32) {
	decl := uint32(tokModDeclaration)
	switch d.Kind {
	case typechecker.DefStruct:
		return tokTypeStruct, decl
	case typechecker.DefType, typechecker.DefAlias:
		return tokTypeType, decl
	case typechecker.DefEnum:
		return tokTypeEnum, decl
	case typechecker.DefEnumVariant:
		return tokTypeEnumMember, decl | tokModReadonly
	case typechecker.DefProtocol:
		return tokTypeInterface, decl
	case typechecker.DefProtocolMethod, typechecker.DefImplMethod, typechecker.DefInherentMethod:
		mods := decl
		if d.IsAssociated {
			mods |= tokModStatic
		}
		return tokTypeMethod, mods
	case typechecker.DefFunc, typechecker.DefAnno:
		if d.OwnerName != "" {
			mods := decl
			if d.IsAssociated {
				mods |= tokModStatic
			}
			return tokTypeMethod, mods
		}
		return tokTypeFunction, decl
	case typechecker.DefMacro:
		return tokTypeMacro, decl
	case typechecker.DefParam:
		return tokTypeParameter, decl
	case typechecker.DefTypeParam:
		return tokTypeTypeParameter, decl
	case typechecker.DefStructField:
		return tokTypeProperty, decl
	case typechecker.DefImportAlias:
		return tokTypeNamespace, decl
	default:
		return tokTypeVariable, decl | tokModReadonly
	}
}

func classifyRefToken(r workspace.IndexedRef) (uint32, uint32) {
	var mods uint32
	if r.IsBuiltin || r.TargetModKey == "core" {
		mods |= tokModDefaultLibrary
	}
	switch r.Kind {
	case typechecker.RefProtocol:
		return tokTypeInterface, mods
	case typechecker.RefTypeParam:
		return tokTypeTypeParameter, 0
	case typechecker.RefModule, typechecker.RefImportPath:
		return tokTypeNamespace, mods
	case typechecker.RefStructField:
		return tokTypeProperty, 0
	case typechecker.RefMethod:
		if r.IsAssociated {
			mods |= tokModStatic
		}
		return tokTypeMethod, mods
	case typechecker.RefType:
		if nd, ok := r.TargetNode.(*ast.NominalDef); ok && nd.IsStruct {
			return tokTypeStruct, mods
		}
		if nt, ok := r.TargetNode.(*ast.NominalType); ok && nt.Def != nil && nt.Def.IsStruct {
			return tokTypeStruct, mods
		}
		if _, ok := r.TargetNode.(*ast.EnumDef); ok {
			return tokTypeEnum, mods
		}
		if _, ok := r.TargetNode.(*ast.EnumType); ok {
			return tokTypeEnum, mods
		}
		return tokTypeType, mods
	default:
		if r.TargetNode != nil {
			switch r.TargetNode.(type) {
			case *ast.EnumConstructor, *ast.EnumValue:
				return tokTypeEnumMember, mods | tokModReadonly
			case *ast.Macro:
				return tokTypeMacro, mods
			case *ast.Protocol:
				return tokTypeInterface, mods
			case *ast.EnumDef, *ast.EnumType:
				return tokTypeEnum, mods
			case *ast.NominalDef:
				if r.TargetNode.(*ast.NominalDef).IsStruct {
					return tokTypeStruct, mods
				}
				return tokTypeType, mods
			case *ast.NominalType:
				if r.TargetNode.(*ast.NominalType).Def != nil && r.TargetNode.(*ast.NominalType).Def.IsStruct {
					return tokTypeStruct, mods
				}
				return tokTypeType, mods
			case *ast.TypeAlias:
				return tokTypeType, mods
			case *ast.BuiltIn:
				return tokTypeFunction, mods | tokModDefaultLibrary
			case *ast.Fn:
				return tokTypeFunction, mods
			}
		}
		if _, isFn := r.Type.(*ast.FnType); isFn {
			return tokTypeFunction, mods
		}
		if r.TargetScope > 0 {
			return tokTypeVariable, tokModReadonly
		}
		return tokTypeVariable, mods | tokModReadonly
	}
}
