package object

import (
	"strconv"

	"github.com/sero-lang/lm/tokens"
)

type Int struct {
	Token *tokens.Token
	Value int64
}

func (i *Int) Type() string {
	return "INT"
}

func (i *Int) Inspect() string {
	return strconv.FormatInt(i.Value, 10)
}

func Add(a Object, b Object) Object {
	intA, ok := a.(*Int)
	if !ok {
		panic("expected int")
	}
	intB, ok := b.(*Int)
	if !ok {
		panic("expected int")
	}
	return &Int{Value: intA.Value + intB.Value}
}

func Sub(a Object, b Object) Object {
	intA, ok := a.(*Int)
	if !ok {
		panic("expected int")
	}
	intB, ok := b.(*Int)
	if !ok {
		panic("expected int")
	}
	return &Int{Value: intA.Value - intB.Value}
}
