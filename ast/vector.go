package ast

import (
	"strings"

	"github.com/sero-lang/sero/tokens"
)

type Vector struct {
	// add token? useful for classic list?
	// TODO
	Token *tokens.Token
	Value []Node
	Type  TypeAsserter
}

func (l *Vector) TokenLiteral() string {
	return tokens.LBRACKET
}

func (l *Vector) String() string {
	output := []string{"["}
	for _, el := range l.Value {
		output = append(output, el.String())
	}
	output = append(output, "]")
	return strings.Join(output, " ")
}

func (l *Vector) GetToken() *tokens.Token {
	return l.Token
}

func (l *Vector) SetType(t TypeAsserter) {
	l.Type = t
}

func (l *Vector) GetType() TypeAsserter {
	return l.Type
}
