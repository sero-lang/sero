package ast

import "github.com/sero-lang/lm/tokens"

type Unquote struct {
	Token *tokens.Token
	Value Node
}

func (u *Unquote) TokenLiteral() string {
	return u.Token.Literal
}

func (u *Unquote) String() string {
	return u.Token.Literal
}

func (u *Unquote) GetToken() *tokens.Token {
	return u.Token
}
