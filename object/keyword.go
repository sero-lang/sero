package object

import "github.com/sero-lang/lm/tokens"

type Keyword struct {
	Token *tokens.Token
	Value string
}

func (i *Keyword) Type() string {
	return "KEYWORD"
}

func (i *Keyword) Inspect() string {
	return i.Token.Literal
}
