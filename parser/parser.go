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
	Program   *ast.List
	Errors    []*ParserError
}

func NewParser(input string) *Parser {
	lexer := lexer.NewLexer(input)
	return &Parser{
		lexer: lexer,
		Program: &ast.List{
			Value: []ast.Node{
				&ast.Symbol{Value: "do", Token: &tokens.Token{Literal: "do"}},
			},
		},
	}
}

func (p *Parser) Parse() {
	p.NextToken()
	for p.token.Type != tokens.EOF {
		p.Program.Value = append(p.Program.Value, p.parseIndentList(0, false))
	}
}

func isIndent(token *tokens.Token) bool {
	return token.Type == tokens.INDENT
}

func getIndentLevel(token *tokens.Token) int {
	return len(token.Literal)
}

// indent form
func (p *Parser) parseIndentList(indentLevel int, isSyntaxQuote bool) *ast.List {
	p.NextToken()
	if p.token.Type == tokens.BACKQUOTE {
		return p.parseIndentList(indentLevel, true)
	}
	if p.token.Type == tokens.TILD {
		return p.parseIndentList(indentLevel, false)
	}

	var list ast.List
	var values []ast.Node
	unquote := false
	spread := false
	for p.token.Type != tokens.EOF {
		var node ast.Node
		if p.token.Type == tokens.LPAREN {
			node = p.parseClassicList(isSyntaxQuote && !unquote)
		} else if isIndent(p.token) {
			if getIndentLevel(p.token) > indentLevel {
				node = p.parseIndentList(getIndentLevel(p.token), isSyntaxQuote && !unquote)
			} else {
				break
			}
		} else {
			node = p.parseNode()

			// todo: check for spread operator
			// may be introduce spread index ? replace spread with spreadIndex
			if isSyntaxQuote && !unquote {
				node = &ast.List{Value: []ast.Node{&ast.Quote{Token: &tokens.Token{Type: tokens.QUOTE, Literal: tokens.QUOTE}}, node}}
			}
		}

		if p.token.Type == tokens.TILD {
			unquote = true
			p.NextToken()
			continue
		}

		values = append(values, node)
		// when a list closes we want to remain in current indent token
		if !isIndent(p.token) {
			p.NextToken()
		}
		unquote = false
	}

	if isSyntaxQuote {
		if spread {
			list.Value = append(list.Value, &ast.Symbol{Token: &tokens.Token{Type: tokens.SYMBOL, Literal: "append"}})
			for _, value := range values {
				var l ast.List
				// todo: don't wrap spread node with list
				l.Value = append(l.Value, &ast.Symbol{Token: &tokens.Token{Type: tokens.SYMBOL, Literal: "list"}})
				l.Value = append(l.Value, value)
				list.Value = append(list.Value, &l)
			}
		} else {
			list.Value = append(list.Value, &ast.Symbol{Token: &tokens.Token{Type: tokens.SYMBOL, Literal: "list"}})
			list.Value = append(list.Value, values...)
		}
	} else {
		list.Value = values
	}
	return &list
}

// classic form
func (p *Parser) parseClassicList(isSyntaxQuote bool) *ast.List {
	p.NextToken()
	list := &ast.List{}
	if isSyntaxQuote {
		list.Value = append(list.Value, &ast.Symbol{Token: &tokens.Token{Type: tokens.SYMBOL, Literal: "list"}})
	}

	unquote := false
	for p.token.Type != tokens.RPAREN {
		var node ast.Node
		if p.token.Type == tokens.EOF || isIndent(p.token) {
			p.Errors = append(p.Errors, &ParserError{Token: p.token, Error: "Expected )."})
			// break may be ?
			return nil
		}
		if p.token.Type == tokens.LPAREN {
			node = p.parseClassicList(isSyntaxQuote && !unquote)
		} else {
			node = p.parseNode()
		}

		if p.token.Type == tokens.TILD {
			unquote = true
			p.NextToken()
			continue
		}

		if isSyntaxQuote && !unquote {
			node = &ast.List{Value: []ast.Node{&ast.Quote{Token: &tokens.Token{Type: tokens.QUOTE, Literal: tokens.QUOTE}}, node}}
		}

		list.Value = append(list.Value, node)
		p.NextToken()
	}
	return list
}

// atom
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
	} else if p.token.Type == tokens.TILD {
		return &ast.Symbol{Token: p.token, Value: p.token.Literal}
	} else if p.token.Type == tokens.NIL {
		return &ast.Nil{Token: p.token}
		// 'sym and '(+ 1 2)
	} else if p.token.Type == tokens.QUOTE {
		node := ast.List{}
		node.Value = append(node.Value, &ast.Quote{Token: p.token})
		nextToken := p.NextToken()
		if nextToken.Type == tokens.LPAREN {
			node.Value = append(node.Value, p.parseClassicList(false))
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
func (p *Parser) NextToken() *tokens.Token {
	if p.realToken == nil {
		token := p.lexer.NextToken()

		// insert a phony indent to make our life easier while parsing lists
		if token.Col == 1 && !isIndent(token) {
			p.token = &tokens.Token{Type: tokens.INDENT, Literal: ""}
			p.realToken = token
			return p.token
		}

		p.token = token
		p.realToken = nil
		return p.token
	}
	p.token = p.realToken
	p.realToken = nil
	return p.token
}
