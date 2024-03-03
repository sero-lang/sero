package object

import (
	"fmt"

	"github.com/sero-lang/lm/tokens"
)

type Boolean struct {
	Token *tokens.Token
	Value bool
}

func (i *Boolean) Type() string {
	return "BOOLEAN"
}

func (i *Boolean) Inspect() string {
	return fmt.Sprintf("%t", i.Value)
}
