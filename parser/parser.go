package parser

import (
	"strconv"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/lexer"
	"github.com/sero-lang/lm/tokens"
)

type ParserError struct {
	Token *tokens.Token
	Error string
}

func (p *ParserError) String() string {
	return p.Error
}

type Parser struct {
	realToken *tokens.Token
	token     *tokens.Token
	lexer     lexer.Lexer
	Program   ast.Program
	Errors    []*ParserError
}

func NewParser(input string) *Parser {
	lexer := lexer.NewLexer(input)
	return &Parser{
		lexer: lexer,
	}
}

func (p *Parser) Parse() {
	p.NextToken()
	for p.token.Type != tokens.EOF {
		node := p.parseIndentList(getIndentLevel(p.token))
		p.Program.Value = append(p.Program.Value, node)
	}
}

func isIndent(token *tokens.Token) bool {
	return token.Type == tokens.INDENT
}

func getIndentLevel(token *tokens.Token) int {
	return len(token.Literal)
}

func (p *Parser) classifyList(node ast.Node) ast.Node {
	list, ok := node.(*ast.List)
	if !ok {
		panic("Expected a list")
	}
	first := ast.Car(list)
	symbol, ok := first.(*ast.Symbol)
	if !ok {
		panic("Expected a symbol")
	}
	switch symbol.Token.Literal {
	case "let":
		return &ast.Let{
			Token: symbol.Token,
			Value: ast.Cdr(list),
		}
	case "fn":
		return &ast.Fn{
			Token: symbol.Token,
			// list here is a ast.Call
			Value: ast.Cdr(list),
		}
	default:
		return &ast.Call{
			Token: symbol.Token,
			Value: ast.Cdr(list),
		}
	}
}

func (p *Parser) parseIndentList(indentLevel int) ast.Node {
	p.NextToken()
	var list ast.List
	for p.token.Type != tokens.EOF {
		var node ast.Node
		if p.token.Type == tokens.LPAREN {
			node = p.parseClassicList()
		} else if isIndent(p.token) {
			if getIndentLevel(p.token) > indentLevel {
				node = p.parseIndentList(getIndentLevel(p.token))
			} else {
				break
			}
		} else {
			node = p.parseNode()
		}

		list.Value = append(list.Value, node)
		// when a list closes we want to remain in current indent token
		if !isIndent(p.token) {
			p.NextToken()
		}
	}
	// validate known symbols
	return p.classifyList(&list)
}

func (p *Parser) parseClassicList() ast.Node {
	p.NextToken()
	var list ast.List
	for p.token.Type != tokens.RPAREN {
		var node ast.Node
		if p.token.Type == tokens.EOF || isIndent(p.token) {
			p.Errors = append(p.Errors, &ParserError{Token: p.token, Error: "Expected )."})
			// break may be ?
			return nil
		}
		if p.token.Type == tokens.LPAREN {
			node = p.parseClassicList()
		} else {
			node = p.parseNode()
		}
		list.Value = append(list.Value, node)
		p.NextToken()
	}
	// validate known symbols
	return p.classifyList(&list)
}

func (p *Parser) parseNode() ast.Node {
	if p.token.Type == tokens.STRING {
		return &ast.String{Token: p.token, Value: p.token.Literal}
	} else if p.token.Type == tokens.INT {
		intVal, _ := strconv.ParseInt(p.token.Literal, 10, 64)
		return &ast.Number{Token: p.token, Value: intVal}
	} else if p.token.Type == tokens.TRUE {
		return &ast.Boolean{Token: p.token, Value: true}
	} else if p.token.Type == tokens.FALSE {
		return &ast.Boolean{Token: p.token, Value: false}
	} else if p.token.Type == tokens.SYMBOL {
		return &ast.Symbol{Token: p.token, Value: p.token.Literal}
	} else if p.token.Type == tokens.KEYWORD {
		return &ast.Keyword{Token: p.token, Value: p.token.Literal}
	} else {
		p.Errors = append(p.Errors, &ParserError{Token: p.token, Error: "Unknown token."})
	}

	// return unknown node for every error?
	return nil
}

func (p *Parser) NextToken() {
	if p.realToken == nil {
		token := p.lexer.NextToken()

		// insert a phony indent to make sour life easier while parsing lists
		if token.Col == 1 && !isIndent(token) {
			p.token = &tokens.Token{Type: tokens.INDENT, Literal: ""}
			p.realToken = token
			return
		}

		p.token = token
		p.realToken = nil
		return
	}
	p.token = p.realToken
	p.realToken = nil
}
