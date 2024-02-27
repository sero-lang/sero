package ast

import "github.com/sero-lang/lm/tokens"

type List struct {
	Value []Node
}

func (l *List) TokenLiteral() string {
	return tokens.LPAREN
}

func (l *List) String() string {
	return "()"
}

func Car(list *List) Node {
	if len(list.Value) == 0 {
		return nil
	}
	return list.Value[0]
}

func Cdr(list *List) *List {
	if len(list.Value) == 0 {
		return &List{}
	}
	return &List{Value: list.Value[1:]}
}

func Cons(el Node, list *List) *List {
	return &List{Value: append([]Node{el}, list.Value...)}
}
