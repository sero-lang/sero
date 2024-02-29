package object

import "github.com/sero-lang/lm/tokens"

type Nil struct {
	Token *tokens.Token
}

func (n *Nil) Type() string {
	return "BOOLEAN"
}

func (n *Nil) Inspect() string {
	return "nil"
}
