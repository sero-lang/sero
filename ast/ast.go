package ast

import "github.com/sero-lang/lm/tokens"

type Node interface {
	TokenLiteral() string
	String() string
}

type String struct {
	Token *tokens.Token
	Value string
}

func (s String) TokenLiteral() string {
	return s.Token.Literal
}

func (s String) String() string {
	return s.Token.Literal
}

type Number struct {
	Token *tokens.Token
	Value int64
}

func (n Number) TokenLiteral() string {
	return n.Token.Literal
}

func (n Number) String() string {
	return n.Token.Literal
}

type Boolean struct {
	Token *tokens.Token
	Value bool
}

func (b Boolean) TokenLiteral() string {
	return b.Token.Literal
}

func (b Boolean) String() string {
	return b.Token.Literal
}

type Symbol struct {
	Token *tokens.Token
	Value string
}

func (s Symbol) TokenLiteral() string {
	return s.Token.Literal
}

func (s *Symbol) String() string {
	return s.Token.Literal
}

type Keyword struct {
	Token *tokens.Token
	Value string
}

func (k Keyword) TokenLiteral() string {
	return k.Token.Literal
}

func (k Keyword) String() string {
	return k.Token.Literal
}

type List struct {
	Value []Node
}

func (l List) TokenLiteral() string {
	return tokens.LPAREN
}

func (l List) String() string {
	return "()"
}

// linked list is the ast for lisp
// increase in indent level is start of a list
// decrease in indent level is end of list/s, depends upon indent diff
