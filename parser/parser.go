package parser

import (
	"fmt"
	"strconv"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/lexer"
	"github.com/sero-lang/sero/tokens"
)

type ParserError struct {
	Token *tokens.Token
	Error string
}

func (p *ParserError) String() string {
	if p.Token == nil {
		return fmt.Sprintf("Parser error: %s\n", p.Error)
	}
	return fmt.Sprintf("Parser error at %d:%d: %s %s\n", p.Token.Line, p.Token.Col, p.Error, p.Token.Literal)
}

type Parser struct {
	peeked    *tokens.Token
	realToken *tokens.Token
	token     *tokens.Token
	lexer     lexer.Lexer
	filePath  string
	Program   *ast.List
	Errors    []*ParserError
}

// NewParser creates a Parser for input starting at line 1, with Program initialized
// to an empty `(do ...)` wrapper list.
func NewParser(input string) *Parser {
	return NewParserWithStartLine(input, 1)
}

// NewParserWithStartLine creates a Parser whose token line numbers start at startLine
// (used by the REPL for cumulative line diagnostics).
func NewParserWithStartLine(input string, startLine int) *Parser {
	return newParserWithLexer(lexer.NewLexerWithStartLine(input, startLine), "")
}

// NewParserWithFile creates a Parser whose tokens carry FilePath, EndLine, and EndCol
// starting at line 1 (used by the LSP and file-aware tools).
func NewParserWithFile(input, filePath string) *Parser {
	return newParserWithLexer(lexer.NewLexerWithFile(input, filePath, 1), filePath)
}

func newParserWithLexer(l lexer.Lexer, filePath string) *Parser {
	ast.ConnectCircularReferences()
	return &Parser{
		lexer:    l,
		filePath: filePath,
		Program: &ast.List{
			Value: []ast.Node{
				&ast.Symbol{
					Value: "do",
					Token: &tokens.Token{Literal: "do", FilePath: filePath},
					Type:  ast.ASymbolType,
				},
			},
			Type: ast.AListType, // list of symbol
		},
	}
}

// Parse consumes all tokens from the lexer and populates p.Program as a `(do ...)`
// list of top-level forms. Syntax and lexer errors are appended to p.Errors.
func (p *Parser) Parse() {
	p.NextToken()
	for p.token.Type != tokens.EOF {
		p.Program.Value = append(p.Program.Value, p.parseIndentList(0))
	}
}

func isIndent(token *tokens.Token) bool {
	return token.Type == tokens.INDENT
}

func getIndentLevel(token *tokens.Token) int {
	return len(token.Literal) / lexer.IndentWidth
}

// parseIndentList parses one indented logical line at indentLevel into an *ast.List.
// Deeper child INDENT blocks become nested *ast.List elements so every indent level
// maps mechanically to a list.
func (p *Parser) parseIndentList(indentLevel int) *ast.List {
	indentTok := *p.token
	p.NextToken()
	if p.token.Type == tokens.DOC_COMMENT {
		docTok := p.token
		p.NextToken()
		if !isIndent(p.token) && p.token.Type != tokens.EOF {
			p.Errors = append(p.Errors, &ParserError{Token: p.token, Error: "Cannot continue a doc comment line with ','."})
		}
		symTok := &tokens.Token{
			Type:     tokens.SYMBOL,
			Line:     docTok.Line,
			Col:      docTok.Col,
			EndLine:  docTok.EndLine,
			EndCol:   docTok.EndCol,
			Literal:  "doc",
			FilePath: docTok.FilePath,
		}
		return &ast.List{
			Token: *symTok,
			Value: []ast.Node{
				&ast.Symbol{Token: symTok, Value: "doc", Type: ast.ASymbolType},
				&ast.String{Token: docTok, Value: docTok.Literal, Type: ast.AStrType},
			},
			Type: ast.AListType,
		}
	}
	if p.token.Type == tokens.BACKQUOTE {
		backquoteTok := p.token
		p.NextToken()
		var body ast.Node
		switch p.token.Type {
		case tokens.LPAREN:
			body = p.parseClassicList()
			p.NextToken()
		case tokens.LBRACKET:
			body = p.parseVector()
			p.NextToken()
		case tokens.LBRACE:
			body = p.parseStruct()
			p.NextToken()
		default:
			body = p.parseIndentListBody(indentTok, indentLevel)
		}
		return &ast.List{
			Token: indentTok,
			Value: []ast.Node{
				&ast.Symbol{Token: backquoteTok, Type: ast.ASymbolType},
				body,
			},
			Type: ast.AListType,
		}
	}

	return p.parseIndentListBody(indentTok, indentLevel)
}

func (p *Parser) parseIndentListBody(indentTok tokens.Token, indentLevel int) *ast.List {
	list := ast.List{Token: indentTok, Type: ast.AListType}
	for p.token.Type != tokens.EOF {
		var node ast.Node
		if isIndent(p.token) {
			if getIndentLevel(p.token) > indentLevel {
				node = p.parseIndentList(getIndentLevel(p.token))
			} else {
				break
			}
		} else {
			node = p.parseExpr()
		}

		list.Value = append(list.Value, node)
		// when a list closes we want to remain in current indent token
		if !isIndent(p.token) {
			p.NextToken()
		}
	}
	return &list
}

// classic form
func (p *Parser) parseClassicList() *ast.List {
	lparenTok := *p.token
	p.NextToken()
	list := &ast.List{Token: lparenTok, Type: ast.AListType}

	for p.token.Type != tokens.RPAREN {
		if p.token.Type == tokens.EOF {
			p.Errors = append(p.Errors, &ParserError{Token: &lparenTok, Error: "Expected )."})
			// break may be ?
			return nil
		}
		if p.token.Type == tokens.INDENT {
			p.NextToken()
			continue
		}
		node := p.parseExpr()

		list.Value = append(list.Value, node)
		p.NextToken()
	}
	return list
}

func (p *Parser) parseVector() *ast.Vector {
	lbracketTok := p.token
	p.NextToken()
	vector := &ast.Vector{Token: lbracketTok, Type: ast.AVecType}

	for p.token.Type != tokens.RBRACKET {
		if p.token.Type == tokens.EOF {
			p.Errors = append(p.Errors, &ParserError{Token: lbracketTok, Error: "Expected ]."})
			return nil
		}
		if p.token.Type == tokens.INDENT {
			p.NextToken()
			continue
		}

		node := p.parseExpr()
		vector.Value = append(vector.Value, node)
		p.NextToken()
	}
	return vector
}

// parseExpr parses a primary expression (classic list or atom/container) followed
// by zero or more postfix dot selectors (`a.b.c` -> `(. (. a b) c)`).
func (p *Parser) parseExpr() ast.Node {
	var node ast.Node
	if p.token.Type == tokens.LPAREN {
		node = p.parseClassicList()
	} else {
		node = p.parseNode()
	}
	if node == nil {
		return nil
	}
	return p.parsePostfixDots(node)
}

// parsePostfixDots desugars chained postfix dot selectors `a.b.c` into nested
// plain Lisp lists `(. (. a b) c)`.
func (p *Parser) parsePostfixDots(node ast.Node) ast.Node {
	for p.PeekToken().Type == tokens.DOT {
		dotTok := p.NextToken()
		memberTok := p.NextToken()
		if memberTok.Type != tokens.SYMBOL {
			p.Errors = append(p.Errors, &ParserError{Token: memberTok, Error: "Expected member name after '.'."})
			return nil
		}
		node = &ast.List{
			Token: *dotTok,
			Value: []ast.Node{
				&ast.Symbol{
					Token: dotTok,
					Value: ".",
					Type:  ast.ASymbolType,
				},
				node,
				&ast.Symbol{
					Token: memberTok,
					Value: memberTok.Literal,
					Type:  ast.ASymbolType,
				},
			},
			Type: ast.AListType,
		}
	}
	return node
}

// atom
func (p *Parser) parseNode() ast.Node {
	if p.token.Type == tokens.STRING {
		return &ast.String{
			Token: p.token,
			Value: p.token.Literal,
			Type:  ast.AStrType,
		}
	} else if p.token.Type == tokens.SPREAD {
		return &ast.Spread{Token: p.token, Value: p.token.Literal}
	} else if p.token.Type == tokens.INT {
		intVal, err := strconv.ParseInt(p.token.Literal, 10, 64)
		if err != nil {
			p.Errors = append(p.Errors, &ParserError{Token: p.token, Error: "Invalid integer literal"})
			return nil
		}
		return &ast.Number{
			Token: p.token,
			Value: intVal,
			Type:  ast.AIntType,
		}
	} else if p.token.Type == tokens.FLOAT {
		floatVal, err := strconv.ParseFloat(p.token.Literal, 64)
		if err != nil {
			p.Errors = append(p.Errors, &ParserError{Token: p.token, Error: "Invalid float literal"})
			return nil
		}
		return &ast.Float{
			Token: p.token,
			Value: floatVal,
			Type:  ast.AFloatType,
		}
	} else if p.token.Type == tokens.TRUE {
		return &ast.Boolean{
			Token: p.token,
			Value: true,
			Type:  ast.ABoolType,
		}
	} else if p.token.Type == tokens.FALSE {
		return &ast.Boolean{
			Token: p.token,
			Value: false,
			Type:  ast.ABoolType,
		}
	} else if p.token.Type == tokens.SYMBOL {
		return &ast.Symbol{
			Token: p.token,
			Value: p.token.Literal,
			Type:  ast.ASymbolType,
		}
	} else if p.token.Type == tokens.KEYWORD {
		return &ast.Keyword{
			Token: p.token,
			Value: p.token.Literal,
			Type:  ast.AKeywordType,
		}
	} else if p.token.Type == tokens.PREFIX_DOT {
		dotTok := p.token
		memberTok := p.NextToken()
		if memberTok.Type != tokens.SYMBOL {
			p.Errors = append(p.Errors, &ParserError{Token: memberTok, Error: "Expected member name after '.'."})
			return nil
		}
		return &ast.List{
			Token: *dotTok,
			Value: []ast.Node{
				&ast.Symbol{
					Token: dotTok,
					Value: ".",
					Type:  ast.ASymbolType,
				},
				&ast.Symbol{
					Token: memberTok,
					Value: memberTok.Literal,
					Type:  ast.ASymbolType,
				},
			},
			Type: ast.AListType,
		}
	} else if p.token.Type == tokens.TILD {
		return &ast.Symbol{
			Token: p.token,
			Value: p.token.Literal,
			Type:  ast.ASymbolType,
		}
	} else if p.token.Type == tokens.NIL {
		return &ast.Nil{Token: p.token, Type: ast.ANilType}
	} else if p.token.Type == tokens.LBRACKET {
		return p.parseVector()
	} else if p.token.Type == tokens.LBRACE {
		return p.parseStruct()
	} else if p.token.Type == tokens.BACKQUOTE {
		node := ast.List{Token: *p.token, Type: ast.AListType}
		node.Value = append(node.Value, &ast.Symbol{
			Token: p.token,
			Type:  ast.ASymbolType})
		nextToken := p.NextToken()
		switch nextToken.Type {
		case tokens.LPAREN:
			node.Value = append(node.Value, p.parseClassicList())
		case tokens.LBRACKET:
			node.Value = append(node.Value, p.parseVector())
		case tokens.LBRACE:
			node.Value = append(node.Value, p.parseStruct())
		default:
			p.Errors = append(p.Errors, &ParserError{Token: p.token, Error: "Expected (, [, or {"})
			return nil
		}
		return &node
		// 'sym and '(+ 1 2); postfix `.` binds outside the quote so `'().show` parses as `(. (' ()) show)`.
	} else if p.token.Type == tokens.QUOTE {
		node := ast.List{Token: *p.token, Type: ast.AListType}
		node.Value = append(node.Value, &ast.Quote{Token: p.token})
		p.NextToken()
		if p.token.Type == tokens.LPAREN {
			node.Value = append(node.Value, p.parseClassicList())
		} else {
			node.Value = append(node.Value, p.parseNode())
		}
		return &node
	} else {
		p.Errors = append(p.Errors, &ParserError{Token: p.token, Error: "Unknown token."})
	}

	// return unknown node for every error?
	return nil
}

// todo:
// parse -> parse form -> parse atom
func (p *Parser) PeekToken() *tokens.Token {
	if p.peeked == nil {
		p.peeked = p.readNextToken()
	}
	return p.peeked
}

func (p *Parser) NextToken() *tokens.Token {
	if p.peeked != nil {
		p.token = p.peeked
		p.peeked = nil
		return p.token
	}
	p.token = p.readNextToken()
	return p.token
}

func (p *Parser) readNextToken() *tokens.Token {
	if p.realToken == nil {
		token := p.lexer.NextToken()
		if token == nil {
			errs := p.lexer.Errors()
			if len(errs) > 0 {
				last := errs[len(errs)-1]
				p.Errors = append(p.Errors, &ParserError{
					Token: &tokens.Token{Line: last.Line, Col: last.Col, FilePath: p.filePath},
					Error: last.Error,
				})
			} else {
				p.Errors = append(p.Errors, &ParserError{
					Token: &tokens.Token{FilePath: p.filePath},
					Error: "Lexer error",
				})
			}
			p.realToken = nil
			return &tokens.Token{Type: tokens.EOF, Literal: tokens.EOF, FilePath: p.filePath}
		}

		// insert a phony indent to make our life easier while parsing lists
		if token.Col == 1 && !isIndent(token) {
			phony := &tokens.Token{
				Type:     tokens.INDENT,
				Literal:  "",
				Line:     token.Line,
				Col:      token.Col,
				EndLine:  token.EndLine,
				EndCol:   token.EndCol,
				FilePath: token.FilePath,
			}
			p.realToken = token
			return phony
		}

		p.realToken = nil
		return token
	}
	tok := p.realToken
	p.realToken = nil
	return tok
}

func (p *Parser) parseStruct() *ast.Struct {
	lbraceTok := p.token
	p.NextToken()
	s := &ast.Struct{Token: lbraceTok, Entries: make(map[string]*ast.StructField), Type: ast.AAnyStructType}

	count := 0
	curStructField := &ast.StructField{}
	var pendingDoc *tokens.Token
	for p.token.Type != tokens.RBRACE {
		if p.token.Type == tokens.INDENT {
			p.NextToken()
			continue
		}
		if p.token.Type == tokens.DOC_COMMENT {
			if count%2 == 1 {
				p.Errors = append(p.Errors, &ParserError{Token: p.token, Error: "Doc comment is not allowed between struct key and value."})
				return nil
			}
			if pendingDoc != nil {
				p.Errors = append(p.Errors, &ParserError{Token: p.token, Error: "Duplicate doc comment before struct field."})
				return nil
			}
			pendingDoc = p.token
			p.NextToken()
			continue
		}
		count++
		if p.token.Type == tokens.EOF {
			p.Errors = append(p.Errors, &ParserError{Token: lbraceTok, Error: "Expected }."})
			return nil
		}

		if count%2 == 1 {
			if p.token.Type != tokens.KEYWORD {
				p.Errors = append(p.Errors, &ParserError{Token: p.token, Error: "Struct key must be a keyword."})
				return nil
			}
			curStructField.Key = &ast.Keyword{
				Token: p.token,
				Value: p.token.Literal,
				Type:  ast.AKeywordType,
			}
			if pendingDoc != nil {
				curStructField.Doc = pendingDoc.Literal
				curStructField.DocToken = pendingDoc
				pendingDoc = nil
			}
		} else {
			if p.token.Type == tokens.TILD {
				tildTok := p.token
				p.NextToken()
				for p.token.Type == tokens.INDENT {
					p.NextToken()
				}
				if p.token.Type == tokens.RBRACE || p.token.Type == tokens.EOF {
					p.Errors = append(p.Errors, &ParserError{Token: tildTok, Error: "Expected expression after '~'."})
					return nil
				}
				if p.token.Type == tokens.SPREAD {
					p.Errors = append(p.Errors, &ParserError{Token: p.token, Error: "Unquote-splicing '~..' is not allowed in struct field value position; use (Struct pairs) for dynamic fields."})
					return nil
				}
				curStructField.Value = &ast.Unquote{Token: tildTok, Value: p.parseExpr()}
			} else {
				curStructField.Value = p.parseExpr()
			}
			s.Entries[curStructField.Key.String()] = curStructField
			curStructField = &ast.StructField{}
		}
		p.NextToken()
	}
	if pendingDoc != nil {
		p.Errors = append(p.Errors, &ParserError{Token: pendingDoc, Error: "Dangling doc comment at end of struct."})
		return nil
	}
	if count%2 == 1 {
		p.Errors = append(p.Errors, &ParserError{Token: p.token, Error: "Expected a value."})
		return nil
	}
	return s
}
