package object

import "github.com/sero-lang/lm/tokens"

type List struct {
	Token *tokens.Token
	Value []Object
}

func (i *List) Type() string {
	return "LIST"
}

func (i *List) Inspect() string {
	return "()"
}

func first(list *List) Object {
	if len(list.Value) == 0 {
		return nil
	}
	return list.Value[0]
}

func second(list *List) Object {
	return first(rest(list))
}

func third(list *List) Object {
	return first(rest(rest(list)))
}

func rest(list *List) *List {
	if len(list.Value) == 0 {
		return &List{}
	}
	return &List{Value: list.Value[1:]}
}

func cons(el Object, list *List) *List {
	return &List{Value: append([]Object{el}, list.Value...)}
}
