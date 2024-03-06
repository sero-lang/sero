package parser

import (
	"fmt"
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
	Program   ast.Do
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
		p.Program.Body = append(p.Program.Body, p.parseFirst(p.parseIndentList(0)))
	}
}

func isIndent(token *tokens.Token) bool {
	return token.Type == tokens.INDENT
}

func getIndentLevel(token *tokens.Token) int {
	return len(token.Literal)
}

func (p *Parser) parseRest(list *ast.List) *ast.List {
	newList := &ast.List{}
	for _, node := range list.Value {
		switch node.(type) {
		case *ast.List:
			newList.Value = append(newList.Value, p.parseFirst(node.(*ast.List)))
		default:
			newList.Value = append(newList.Value, node)

		}
	}
	return newList
}

// (+ x 1)
// parseForm ?
func (p *Parser) parseFirst(list *ast.List) ast.Node {
	first := ast.Car(list)
	rest := ast.Cdr(list)
	switch first.(type) {
	case *ast.Symbol:
		symbol := first.(*ast.Symbol)
		switch symbol.Token.Literal {
		case "let":
			variable := ast.Car(rest)
			letAst := &ast.Let{
				Token: symbol.Token,
			}
			if variable == nil {
				p.Errors = append(p.Errors, &ParserError{Error: "Expected a symbol.", Token: symbol.Token})
				return letAst
			}
			letAst.Symbol = variable

			value := ast.Car(ast.Cdr(rest))
			if value == nil {
				p.Errors = append(p.Errors, &ParserError{Error: "Expected expression.", Token: symbol.Token})
				return letAst
			}
			fnList, ok := value.(*ast.List)
			// let x 1
			if !ok {
				letAst.Value = value
				return letAst
			}
			// let x (...)
			letAst.Value = p.parseFirst(fnList)
			return letAst
		case "fn":
			return &ast.Fn{
				Token: symbol.Token,
				Args:  ast.Car(rest),
				Body:  p.parseRest(ast.Cdr(rest)),
			}
		case "if":
			parsedRest := p.parseRest(rest)
			return &ast.If{
				Token:     symbol.Token,
				Predicate: ast.Car(parsedRest),
				IfTrue:    ast.Car(ast.Cdr(parsedRest)),
				Else:      ast.Car(ast.Cdr(ast.Cdr(parsedRest))),
			}
		case "quote":
			// todo: check if len(rest.Value) == 0
			return &ast.Quote{
				Token: symbol.Token,
				Value: ast.Car(rest),
			}
		case "unquote":
			// todo: check if len(rest.Value) == 0
			return &ast.Unquote{
				Token: symbol.Token,
				Value: ast.Car(rest),
			}
		case "do":
			//
		default:
			return &ast.Call{
				Token:  symbol.Token,
				Caller: first,
				Params: p.parseRest(rest),
			}
		}
	// calls
	case *ast.List:
		caller := p.parseFirst(first.(*ast.List))
		switch caller.(type) {
		// ((fn [x] x) 1)
		case *ast.Fn:
			fnAst := caller.(*ast.Fn)
			return &ast.Call{
				Token:  fnAst.Token,
				Caller: caller, // might be a non symbol
				Params: p.parseRest(rest),
			}
		// ((partial 1) 1)
		case *ast.Call:
			return &ast.Call{
				Token:  nil,
				Caller: caller, // might be a non symbol
				Params: p.parseRest(rest),
			}
		}
	}

	panic(fmt.Sprintf("expected callable entity, got %s", first))
}

// indent form
func (p *Parser) parseIndentList(indentLevel int) *ast.List {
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
	return &list
}

// classic form
func (p *Parser) parseClassicList() *ast.List {
	p.NextToken()
	list := &ast.List{}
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
	} else if p.token.Type == tokens.NIL {
		return &ast.Nil{Token: p.token}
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

		// insert a phony indent to make sour life easier while parsing lists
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
