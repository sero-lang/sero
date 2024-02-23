package object

import "github.com/sero-lang/lm/tokens"

type Boolean struct {
	Token *tokens.Token
	Value bool
}

func (i *Boolean) Type() string {
	return "BOOLEAN"
}

func (i *Boolean) Inspect() string {
	return i.Token.Literal
}
