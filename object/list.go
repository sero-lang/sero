package object

import "github.com/sero-lang/lm/tokens"

type List struct {
	Token *tokens.Token
	Value []*Object
}

func (i *List) Type() string {
	return "LIST"
}

func (i *List) Inspect() string {
	return i.Token.Literal
}
