package ast

import "github.com/sero-lang/lm/tokens"

type Call struct {
	Token  *tokens.Token
	Caller Node
	Params *List
}

func (c *Call) TokenLiteral() string {
	return c.Token.Literal
}

func (c *Call) String() string {
	return c.Token.Literal
}

func (c *Call) GetToken() *tokens.Token {
	return c.Token
}
