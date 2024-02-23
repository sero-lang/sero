package object

import (
	"fmt"

	"github.com/sero-lang/lm/tokens"
)

type String struct {
	Token *tokens.Token
	Value string
}

func (i *String) Type() string {
	return "STRING"
}

func (i *String) Inspect() string {
	return fmt.Sprintf("\"%s\"", i.Value)
}

func Concat(a Object, b Object) Object {
	strA, ok := a.(*String)
	if !ok {
		panic("expected string")
	}
	strB, ok := b.(*String)
	if !ok {
		panic("expected string")
	}
	return &String{Value: fmt.Sprintf("%s%s", strA.Value, strB.Value)}
}
