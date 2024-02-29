package object

import "github.com/sero-lang/lm/tokens"

type Nil struct {
	Token *tokens.Token
}

func (n *Nil) Type() string {
	return n.Token.Type
}

func (n *Nil) Inspect() string {
	return n.Token.Literal
}
