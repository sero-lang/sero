package ast

import (
	"strings"

	"github.com/sero-lang/lm/tokens"
)

type List struct {
	// add token? useful for classic list and error handling
	// TODO
	Token tokens.Token
	Value []Node
	Type  TypeAsserter
}

func (l *List) TokenLiteral() string {
	return tokens.LPAREN
}

func (l *List) String() string {
	output := []string{"("}
	for _, el := range l.Value {
		output = append(output, el.String())
	}
	output = append(output, ")")
	return strings.Join(output, " ")
}
func (l *List) GetToken() *tokens.Token {
	return &l.Token
}
func (l *List) SetType(t TypeAsserter) {
	l.Type = t
}
func (l *List) GetType() TypeAsserter {
	return l.Type
}

// first
func Car(list *List) Node {
	if len(list.Value) == 0 {
		return &Nil{Token: &tokens.Token{Type: tokens.NIL, Literal: tokens.NIL}, Type: ANilType}
	}
	return list.Value[0]
}

// second
// third

// rest
func Cdr(list *List) *List {
	if len(list.Value) == 0 {
		return &List{Type: AListType}
	}
	return &List{Value: list.Value[1:], Type: AListType}
}

func Cons(el Node, list *List) *List {
	return &List{Value: append([]Node{el}, list.Value...), Type: AListType}
}
