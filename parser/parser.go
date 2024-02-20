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

type Parser struct {
	realToken *tokens.Token
	token     *tokens.Token
	lexer     lexer.Lexer
	AST       []ast.Node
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
		node := p.parseList()
		p.AST = append(p.AST, node)
		p.NextToken()
	}
}

// start a list if token.col == 0
// or current indent level < len(indent.idenfier)
// close a list if indent level > len(indent.idenfier)
func (p *Parser) parseList() ast.Node {
	currentToken := p.token
	list := ast.List{}

	if p.token.Type == tokens.INDENT {
		p.NextToken()
	}

	for p.token.Type != tokens.RPAREN && p.token.Type != tokens.EOF {
		var node ast.Node
		if p.token.Type == tokens.INDENT && currentToken != p.token {
			if currentToken.Col == 0 || len(p.token.Literal) > len(currentToken.Literal) {
				node = p.parseList()
			} else {
				break
			}
		} else {
			// if p.token.Col == 0 && p.token != currentToken {
			// 	break
			// }
			node = p.parseNode()
		}

		list.Value = append(list.Value, node)
		p.NextToken()
	}

	if p.token.Type == tokens.RPAREN {
		p.NextToken()
	}

	return list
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

	return nil
}

func (p *Parser) NextToken() {
	if p.realToken == nil {
		token := p.lexer.NextToken()

		if token.Col == 1 {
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
