package object

import "github.com/sero-lang/lm/tokens"

type Symbol struct {
	Token *tokens.Token
	Value string
}

func (i *Symbol) Type() string {
	return "SYMBOL"
}

func (i *Symbol) Inspect() string {
	return i.Token.Literal
}
