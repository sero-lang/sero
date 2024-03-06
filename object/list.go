package object

import (
	"strings"

	"github.com/sero-lang/lm/tokens"
)

type List struct {
	Token *tokens.Token
	Value []Object
}

func (l *List) Type() string {
	return "LIST"
}

func (l *List) Inspect() string {
	output := []string{"("}
	for _, el := range l.Value {
		output = append(output, el.Inspect())
	}
	output = append(output, ")")
	return strings.Join(output, " ")
}

func First(list *List) Object {
	if len(list.Value) == 0 {
		return nil
	}
	return list.Value[0]
}

func Second(list *List) Object {
	return First(Rest(list))
}

func Third(list *List) Object {
	return First(Rest(Rest(list)))
}

func Rest(list *List) *List {
	if len(list.Value) == 0 {
		return &List{}
	}
	return &List{Value: list.Value[1:]}
}

func Cons(el Object, list *List) *List {
	return &List{Value: append([]Object{el}, list.Value...)}
}
