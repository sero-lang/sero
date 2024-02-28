package object

import (
	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

type Fn struct {
	Token *tokens.Token
	Args  *ast.List
	Body  *ast.List
	Env   *Environment
}

func (i *Fn) Type() string {
	return "FN"
}

func (i *Fn) Inspect() string {
	return "fn"
}
